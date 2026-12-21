/*
Licensed to the Apache Software Foundation (ASF) under one or more
contributor license agreements.  See the NOTICE file distributed with
this work for additional information regarding copyright ownership.
The ASF licenses this file to You under the Apache License, Version 2.0
(the "License"); you may not use this file except in compliance with
the License.  You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package service

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeScope struct{ allowed []string }

func (f fakeScope) Allowed(_ context.Context, _ Caller) ([]string, errors.Error) {
	return append([]string{}, f.allowed...), nil
}

// recordingLogger keeps the Info lines; any other Logger method panics on the nil embed.
type recordingLogger struct {
	log.Logger
	mu    sync.Mutex
	lines []string
}

func (r *recordingLogger) Info(format string, a ...interface{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, fmt.Sprintf(format, a...))
}

func (r *recordingLogger) recorded() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.lines...)
}

type fakeRunner struct {
	spec  Spec
	calls int
	bound [][]string
	err   errors.Error // when set, Run fails with it
	onRun func()       // runs inside Run, before it returns

	release chan struct{} // when set, Run blocks until it is closed
	started atomic.Int32
	panics  bool
}

func (f *fakeRunner) Spec() Spec        { return f.spec }
func (f *fakeRunner) Columns() []string { return []string{"n"} }
func (f *fakeRunner) Empty() Response   { return Result[stubRow]{Rows: []stubRow{}} }
func (f *fakeRunner) Run(_ context.Context, _ *gorm.DB, _ string, _ int, args BoundArgs) (Response, errors.Error) {
	f.started.Add(1)
	if f.release != nil {
		<-f.release
	}
	if f.panics {
		panic("runner exploded")
	}
	f.calls++
	if f.onRun != nil {
		f.onRun()
	}
	if f.err != nil {
		return nil, f.err
	}
	for _, raw := range args.Named() {
		if arg, ok := raw.(sql.NamedArg); ok && arg.Name == projectsParam {
			projects, _ := arg.Value.([]string)
			f.bound = append(f.bound, projects)
		}
	}
	return Result[stubRow]{Rows: []stubRow{{N: 1}}, Meta: models.Meta{Truncated: true}}, nil
}

type fakeSettings struct {
	stored   StoredSettings
	putCalls int
	putName  string
	putValue ProjectSettings
	putBy    string
}

func (f *fakeSettings) Get(_ string) (StoredSettings, errors.Error) { return f.stored, nil }
func (f *fakeSettings) Put(project string, settings ProjectSettings, updatedBy string) errors.Error {
	f.putCalls++
	f.putName, f.putValue, f.putBy = project, settings, updatedBy
	return nil
}

func newService(t *testing.T, allowed []string) (*Insights, *fakeRunner) {
	svc, runner, _ := newServiceWithClock(t, allowed, time.Now)
	return svc, runner
}

func newServiceWithClock(t *testing.T, allowed []string, now func() time.Time) (*Insights, *fakeRunner, *recordingLogger) {
	logger := &recordingLogger{}
	runner := &fakeRunner{spec: Spec{
		ID:       "test.fake",
		SQL:      "SELECT 1 AS n WHERE 1 IN @projects AND @from IS NOT NULL",
		Params:   []Param{TimeParam("from")},
		CacheTTL: time.Minute,
		MaxRows:  10,
	}}
	registry, err := NewRegistry(runner)
	require.NoError(t, err)
	svc, err := NewInsights(Deps{
		Scope:    fakeScope{allowed: allowed},
		Reader:   &gorm.DB{},
		Registry: registry,
		Cache:    NewCache(time.Now, 10),
		Now:      now,
		Settings: &fakeSettings{},
		Logger:   logger,
	})
	require.NoError(t, err)
	return svc, runner, logger
}

func request(projects ...string) models.QueryRequest {
	return models.QueryRequest{Query: "test.fake", Projects: projects, Params: map[string]string{"from": "2026-11-02"}}
}

func TestRunQuery(t *testing.T) {
	ctx := context.Background()

	t.Run("unknown query is a 400 and does not run", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha"})
		req := request()
		req.Query = "nope"
		_, err := svc.RunQuery(ctx, Caller{}, req)
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
		require.Zero(t, runner.calls)
	})

	t.Run("selected project outside allowed is not bound", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha", "Beta"})
		_, err := svc.RunQuery(ctx, Caller{}, request("Alpha", "Zeta"))
		require.NoError(t, err)
		require.Equal(t, [][]string{{"Alpha"}}, runner.bound)
	})

	t.Run("empty allowed list returns the empty response", func(t *testing.T) {
		svc, runner := newService(t, []string{})
		resp, err := svc.RunQuery(ctx, Caller{}, request())
		require.NoError(t, err)
		require.Equal(t, Result[stubRow]{Rows: []stubRow{}}, resp)
		require.Zero(t, runner.calls)
	})

	t.Run("bad param with an empty allowed list is a 400", func(t *testing.T) {
		svc, runner := newService(t, []string{})
		req := request()
		req.Params = map[string]string{"from": "garbage"}
		_, err := svc.RunQuery(ctx, Caller{}, req)
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
		require.Zero(t, runner.calls)
	})

	t.Run("identical second call is served from the cache", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha"})
		first, err := svc.RunQuery(ctx, Caller{}, request())
		require.NoError(t, err)
		require.False(t, first.ResultMeta().Cached)
		second, err := svc.RunQuery(ctx, Caller{}, request())
		require.NoError(t, err)
		require.Equal(t, 1, runner.calls)
		require.True(t, second.ResultMeta().Cached)
		require.Zero(t, second.ResultMeta().TookMs)
		require.True(t, second.ResultMeta().Truncated)
	})

	t.Run("different project set runs again", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha", "Beta"})
		_, err := svc.RunQuery(ctx, Caller{}, request("Alpha"))
		require.NoError(t, err)
		_, err = svc.RunQuery(ctx, Caller{}, request("Beta"))
		require.NoError(t, err)
		require.Equal(t, 2, runner.calls)
	})
}

func TestNewInsightsRequiresDeps(t *testing.T) {
	svc, _ := newService(t, nil)
	full := Deps{Scope: svc.scope, Reader: svc.reader, Registry: svc.registry, Cache: svc.cache, Now: svc.now, Settings: svc.settings, Logger: svc.logger}
	cases := []struct {
		name   string
		mutate func(d *Deps)
	}{
		{"scope", func(d *Deps) { d.Scope = nil }},
		{"reader", func(d *Deps) { d.Reader = nil }},
		{"registry", func(d *Deps) { d.Registry = nil }},
		{"cache", func(d *Deps) { d.Cache = nil }},
		{"clock", func(d *Deps) { d.Now = nil }},
		{"settings", func(d *Deps) { d.Settings = nil }},
		{"logger", func(d *Deps) { d.Logger = nil }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps := full
			tc.mutate(&deps)
			built, err := NewInsights(deps)
			require.Error(t, err)
			require.Nil(t, built)
		})
	}
}

func TestRunQuerySharesInFlightRuns(t *testing.T) {
	t.Run("a panic comes back as an error to every waiting caller", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha"})
		runner.panics = true
		runner.release = make(chan struct{})
		errs := make([]errors.Error, 2)
		var wg sync.WaitGroup
		call := func(i int) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = svc.RunQuery(context.Background(), Caller{}, request())
			}()
		}
		call(0)
		require.Eventually(t, func() bool { return runner.started.Load() == 1 }, 5*time.Second, time.Millisecond)
		call(1)
		close(runner.release)
		wg.Wait()
		for _, err := range errs {
			require.Error(t, err)
			require.Contains(t, err.Error(), "panicked")
		}
		first := runner.started.Load()
		require.Contains(t, []int32{1, 2}, first)

		_, err := svc.RunQuery(context.Background(), Caller{}, request())
		require.Error(t, err)
		require.Contains(t, err.Error(), "panicked")
		require.EqualValues(t, first+1, runner.started.Load())
	})

	t.Run("identical concurrent requests run once", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha"})
		runner.release = make(chan struct{})
		const callers = 5
		resps := make([]Response, callers)
		errs := make([]errors.Error, callers)
		var wg sync.WaitGroup
		for i := 0; i < callers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				resps[i], errs[i] = svc.RunQuery(context.Background(), Caller{}, request())
			}(i)
		}
		require.Eventually(t, func() bool { return runner.started.Load() == 1 }, 5*time.Second, time.Millisecond)
		close(runner.release)
		wg.Wait()
		for i := 0; i < callers; i++ {
			require.NoError(t, errs[i])
			require.Equal(t, resps[0].(Result[stubRow]).Rows, resps[i].(Result[stubRow]).Rows)
		}
		require.EqualValues(t, 1, runner.started.Load())
	})

	t.Run("a caller that leaves does not cancel the others", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha"})
		runner.release = make(chan struct{})
		var wg sync.WaitGroup
		var resp Response
		var respErr errors.Error
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, respErr = svc.RunQuery(context.Background(), Caller{}, request())
		}()
		require.Eventually(t, func() bool { return runner.started.Load() == 1 }, 5*time.Second, time.Millisecond)
		cancelled, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := svc.RunQuery(cancelled, Caller{}, request())
		require.Error(t, err)
		close(runner.release)
		wg.Wait()
		require.NoError(t, respErr)
		require.Equal(t, []stubRow{{N: 1}}, resp.(Result[stubRow]).Rows)
		require.EqualValues(t, 1, runner.started.Load())
	})
}

func TestProjectSettings(t *testing.T) {
	ctx := context.Background()
	dev := Caller{User: &common.User{Email: " Dev@Example.test "}}
	good := ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"Prod"}}

	t.Run("project outside the caller's scope is a 404 on get and put", func(t *testing.T) {
		svc, _ := newService(t, []string{"Alpha"})
		settings := svc.settings.(*fakeSettings)
		_, err := svc.GetProjectSettings(ctx, dev, "Zeta")
		require.Error(t, err)
		require.Equal(t, 404, err.GetType().GetHttpCode())
		_, err = svc.PutProjectSettings(ctx, dev, "Zeta", good)
		require.Error(t, err)
		require.Equal(t, 404, err.GetType().GetHttpCode())
		require.Zero(t, settings.putCalls)
	})

	t.Run("an admin can put for any project the scope lists", func(t *testing.T) {
		svc, _ := newService(t, []string{"Alpha", "Beta"})
		settings := svc.settings.(*fakeSettings)
		admin := Caller{User: &common.User{Email: "boss@example.test"}, Admin: true}
		resp, err := svc.PutProjectSettings(ctx, admin, "Beta", good)
		require.NoError(t, err)
		require.Equal(t, "Beta", settings.putName)
		require.Equal(t, "boss@example.test", settings.putBy)
		require.Equal(t, ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod"}}, settings.putValue)
		require.Equal(t, "Beta", resp.Project)
	})

	t.Run("put stores the lower-cased trimmed email", func(t *testing.T) {
		svc, _ := newService(t, []string{"Alpha"})
		_, err := svc.PutProjectSettings(ctx, dev, "Alpha", good)
		require.NoError(t, err)
		require.Equal(t, "dev@example.test", svc.settings.(*fakeSettings).putBy)
	})

	t.Run("put without an email is forbidden", func(t *testing.T) {
		for name, caller := range map[string]Caller{
			"no user":     {},
			"blank email": {User: &common.User{Email: "  "}},
		} {
			svc, _ := newService(t, []string{"Alpha"})
			_, err := svc.PutProjectSettings(ctx, caller, "Alpha", good)
			require.Error(t, err, name)
			require.Equal(t, 403, err.GetType().GetHttpCode(), name)
			require.Zero(t, svc.settings.(*fakeSettings).putCalls, name)
			_, err = svc.PutProjectSettings(ctx, caller, "Zeta", good)
			require.Error(t, err, name)
			require.Equal(t, 403, err.GetType().GetHttpCode(), name)
		}
	})

	t.Run("put with invalid settings is a 400 and stores nothing", func(t *testing.T) {
		svc, _ := newService(t, []string{"Alpha"})
		_, err := svc.PutProjectSettings(ctx, dev, "Alpha", ProjectSettings{Timezone: "Mars/Base", ProductionEnvironments: []string{"prod"}})
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
		require.Zero(t, svc.settings.(*fakeSettings).putCalls)
	})

	t.Run("get with no row returns the defaults", func(t *testing.T) {
		svc, _ := newService(t, []string{"Alpha"})
		svc.settings.(*fakeSettings).stored = StoredSettings{
			Settings:  ProjectSettings{Timezone: DefaultTimezone, ProductionEnvironments: []string{"prod"}},
			IsDefault: true,
		}
		resp, err := svc.GetProjectSettings(ctx, dev, "Alpha")
		require.NoError(t, err)
		require.Equal(t, models.ProjectSettingsResponse{
			Project: "Alpha", Timezone: "Asia/Karachi", ProductionEnvironments: []string{"prod"}, IsDefault: true,
		}, resp)
	})

	t.Run("get returns the stored row with its author and time", func(t *testing.T) {
		svc, _ := newService(t, []string{"Alpha"})
		at := time.Date(2026, 12, 10, 1, 2, 3, 0, time.UTC)
		svc.settings.(*fakeSettings).stored = StoredSettings{
			Settings:  ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"live"}},
			UpdatedBy: "dev@example.test", UpdatedAt: &at,
		}
		resp, err := svc.GetProjectSettings(ctx, dev, "Alpha")
		require.NoError(t, err)
		require.Equal(t, models.ProjectSettingsResponse{
			Project: "Alpha", Timezone: "UTC", ProductionEnvironments: []string{"live"}, UpdatedBy: "dev@example.test", UpdatedAt: &at,
		}, resp)
	})
}

func TestRunQueryLogsDuration(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	t.Run("a run logs one info line and a cache hit logs none", func(t *testing.T) {
		clk := &clock{now: start}
		svc, runner, logger := newServiceWithClock(t, []string{"Alpha", "Beta"}, clk.Now)
		runner.onRun = func() { clk.advance(250 * time.Millisecond) }
		_, err := svc.RunQuery(ctx, Caller{}, request())
		require.NoError(t, err)
		require.Equal(t, []string{"insights query test.fake projects=2 took=250ms outcome=ok"}, logger.recorded())
		_, err = svc.RunQuery(ctx, Caller{}, request())
		require.NoError(t, err)
		require.Len(t, logger.recorded(), 1)
	})

	t.Run("outcome follows the error kind", func(t *testing.T) {
		cases := []struct {
			name string
			err  errors.Error
			want string
		}{
			{"timeout", mapReadError(context.DeadlineExceeded), "outcome=timeout"},
			{"error", errors.Default.New("syntax error"), "outcome=error"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				clk := &clock{now: start}
				svc, runner, logger := newServiceWithClock(t, []string{"Alpha"}, clk.Now)
				runner.err = tc.err
				runner.onRun = func() { clk.advance(40 * time.Millisecond) }
				_, err := svc.RunQuery(ctx, Caller{}, request())
				require.Error(t, err)
				require.Equal(t, []string{"insights query test.fake projects=1 took=40ms " + tc.want}, logger.recorded())
			})
		}
	})

	t.Run("joined waiters do not log again", func(t *testing.T) {
		svc, runner, logger := newServiceWithClock(t, []string{"Alpha"}, time.Now)
		runner.release = make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < 3; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _ = svc.RunQuery(ctx, Caller{}, request())
			}()
		}
		require.Eventually(t, func() bool { return runner.started.Load() == 1 }, 5*time.Second, time.Millisecond)
		close(runner.release)
		wg.Wait()
		require.Len(t, logger.recorded(), 1)
	})
}
