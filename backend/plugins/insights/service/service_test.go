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
	"strings"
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
	mu        sync.Mutex
	lines     []string
	warnLines []string
	errLines  []string
}

func (r *recordingLogger) Info(format string, a ...interface{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, fmt.Sprintf(format, a...))
}

func (r *recordingLogger) Warn(_ error, format string, a ...interface{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.warnLines = append(r.warnLines, fmt.Sprintf(format, a...))
}

func (r *recordingLogger) Error(_ error, format string, a ...interface{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errLines = append(r.errLines, fmt.Sprintf(format, a...))
}

func (r *recordingLogger) errored() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.errLines...)
}

func (r *recordingLogger) warned() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.warnLines...)
}

func (r *recordingLogger) recorded() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.lines...)
}

type fakeRunner struct {
	spec     Spec
	calls    int
	bound    [][]string
	patterns []string
	err      errors.Error // when set, Run fails with it
	onRun    func()       // runs inside Run, before it returns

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
		arg, ok := raw.(sql.NamedArg)
		if !ok {
			continue
		}
		switch arg.Name {
		case projectsParam:
			projects, _ := arg.Value.([]string)
			f.bound = append(f.bound, projects)
		case prodPatternParam:
			pattern, _ := arg.Value.(string)
			f.patterns = append(f.patterns, pattern)
		}
	}
	return Result[stubRow]{Rows: []stubRow{{N: 1}}, Meta: models.Meta{Truncated: true}}, nil
}

type fakeSettings struct {
	stored   StoredSettings
	getCalls int
	putCalls int
	putName  string
	putValue ProjectSettings
	putBy    string
}

func (f *fakeSettings) Get(_ string) (StoredSettings, errors.Error) {
	f.getCalls++
	return f.stored, nil
}
func (f *fakeSettings) Put(project string, settings ProjectSettings, updatedBy string) errors.Error {
	f.putCalls++
	f.putName, f.putValue, f.putBy = project, settings, updatedBy
	return nil
}

type fakeHealthStore struct {
	rows       []models.HealthSetting
	applied    [][]models.HealthSetting
	appliedBy  []string
	deleted    [][2]string
	applyError errors.Error
	listError  errors.Error
	panics     bool
}

func (f *fakeHealthStore) List() ([]models.HealthSetting, errors.Error) {
	if f.panics {
		panic("settings exploded")
	}
	if f.listError != nil {
		return nil, f.listError
	}
	return append([]models.HealthSetting{}, f.rows...), nil
}

func (f *fakeHealthStore) Apply(overrides []models.HealthSetting, updatedBy string) errors.Error {
	if f.applyError != nil {
		return f.applyError
	}
	f.applied = append(f.applied, overrides)
	f.appliedBy = append(f.appliedBy, updatedBy)
	return nil
}

func (f *fakeHealthStore) Delete(kind, key string) errors.Error {
	f.deleted = append(f.deleted, [2]string{kind, key})
	return nil
}

func newService(t *testing.T, allowed []string) (*Insights, *fakeRunner) {
	svc, runner, _ := newServiceWithClock(t, allowed, time.Now)
	return svc, runner
}

func newServiceWithClock(t *testing.T, allowed []string, now func() time.Time) (*Insights, *fakeRunner, *recordingLogger) {
	runner := &fakeRunner{spec: Spec{
		ID:       "test.fake",
		SQL:      "SELECT 1 AS n WHERE 1 IN @projects AND @from IS NOT NULL",
		Params:   []Param{TimeParam("from")},
		CacheTTL: time.Minute,
		MaxRows:  10,
	}}
	svc, logger := newServiceWithRunner(t, allowed, now, runner, &fakeSettings{})
	return svc, runner, logger
}

func newServiceWithRunner(t *testing.T, allowed []string, now func() time.Time, runner *fakeRunner, settings *fakeSettings, edit ...func(*Deps)) (*Insights, *recordingLogger) {
	logger := &recordingLogger{}
	registry, err := NewRegistry(runner)
	require.NoError(t, err)
	deps := Deps{
		Scope:    fakeScope{allowed: allowed},
		Reader:   &gorm.DB{},
		Registry: registry,
		Cache:    NewCache(time.Now, 10),
		Now:      now,
		Settings: settings,
		Logger:   logger,

		HealthSettings: &fakeHealthStore{},
		Metrics:        DefaultMetrics(),
		Facts:          DefaultFacts(),
		MetricRunner:   &fakeMetricRunner{},
		StoredValues:   &fakeStoredValues{},
		Gate:           NewHealthGate(1),
		QueryGate:      NewQueryGate(4),
		PipelineState:  &fakePipeline{},
	}
	for _, e := range edit {
		e(&deps)
	}
	svc, err := NewInsights(deps)
	require.NoError(t, err)
	return svc, logger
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

	t.Run("an internal query is a 400 and does not run", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha"})
		runner.spec.Internal = true
		req := request()
		req.Query = "nope"
		_, unknown := svc.RunQuery(ctx, Caller{}, req)
		require.Error(t, unknown)
		_, err := svc.RunQuery(ctx, Caller{}, request())
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
		require.Equal(t, strings.Replace(unknown.Error(), "nope", "test.fake", 1), err.Error())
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

func serverRunner(sqlText string) *fakeRunner {
	return &fakeRunner{spec: Spec{ID: "test.server", SQL: sqlText, CacheTTL: time.Minute, MaxRows: 10}}
}

func serverRequest(projects ...string) models.QueryRequest {
	return models.QueryRequest{Query: "test.server", Projects: projects}
}

func TestRunQueryServerValues(t *testing.T) {
	ctx := context.Background()
	nowSQL := "SELECT 1 AS n WHERE 1 IN @projects AND @now IS NOT NULL"
	settingsSQL := "SELECT 1 AS n WHERE 1 IN @projects AND 'x' REGEXP @prod_pattern"
	at := func(minute int) func() time.Time {
		return func() time.Time { return time.Date(2026, 11, 2, 10, minute, 0, 0, time.UTC) }
	}

	t.Run("calls in one 15 minute slot share a cached result", func(t *testing.T) {
		clock := time.Date(2026, 11, 2, 10, 1, 0, 0, time.UTC)
		runner := serverRunner(nowSQL)
		svc, _ := newServiceWithRunner(t, []string{"Alpha"}, func() time.Time { return clock }, runner, &fakeSettings{})
		_, err := svc.RunQuery(ctx, Caller{}, serverRequest("Alpha"))
		require.NoError(t, err)
		clock = time.Date(2026, 11, 2, 10, 14, 0, 0, time.UTC)
		_, err = svc.RunQuery(ctx, Caller{}, serverRequest("Alpha"))
		require.NoError(t, err)
		require.Equal(t, 1, runner.calls)
		clock = time.Date(2026, 11, 2, 10, 16, 0, 0, time.UTC)
		_, err = svc.RunQuery(ctx, Caller{}, serverRequest("Alpha"))
		require.NoError(t, err)
		require.Equal(t, 2, runner.calls)
	})

	t.Run("a settings query with two projects is a 400", func(t *testing.T) {
		runner := serverRunner(settingsSQL)
		svc, _ := newServiceWithRunner(t, []string{"Alpha", "Beta"}, at(0), runner, &fakeSettings{})
		_, err := svc.RunQuery(ctx, Caller{}, serverRequest("Alpha", "Beta"))
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
		require.Contains(t, err.Error(), "this query takes exactly one project")
		require.Zero(t, runner.calls)
	})

	t.Run("a settings query with no project is a 400", func(t *testing.T) {
		runner := serverRunner(settingsSQL)
		svc, _ := newServiceWithRunner(t, []string{"Alpha"}, at(0), runner, &fakeSettings{})
		_, err := svc.RunQuery(ctx, Caller{}, serverRequest())
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
	})

	t.Run("a settings query binds the stored pattern and a changed setting misses the cache", func(t *testing.T) {
		runner := serverRunner(settingsSQL)
		store := &fakeSettings{stored: StoredSettings{Settings: ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod"}}}}
		svc, _ := newServiceWithRunner(t, []string{"Alpha"}, at(0), runner, store)
		_, err := svc.RunQuery(ctx, Caller{}, serverRequest("Alpha"))
		require.NoError(t, err)
		_, err = svc.RunQuery(ctx, Caller{}, serverRequest("Alpha"))
		require.NoError(t, err)
		require.Equal(t, 1, runner.calls)
		store.stored.Settings.ProductionEnvironments = []string{"prod", "live"}
		_, err = svc.RunQuery(ctx, Caller{}, serverRequest("Alpha"))
		require.NoError(t, err)
		require.Equal(t, 2, runner.calls)
		require.Equal(t, []string{ProductionPattern([]string{"prod"}), ProductionPattern([]string{"prod", "live"})}, runner.patterns)
	})

	t.Run("an out-of-scope project gives empty rows and never reads settings", func(t *testing.T) {
		runner := serverRunner(settingsSQL)
		store := &fakeSettings{}
		svc, _ := newServiceWithRunner(t, []string{"Alpha"}, at(0), runner, store)
		resp, err := svc.RunQuery(ctx, Caller{}, serverRequest("Zeta"))
		require.NoError(t, err)
		require.Equal(t, Result[stubRow]{Rows: []stubRow{}}, resp)
		require.Zero(t, store.getCalls)
		require.Zero(t, runner.calls)
	})
}

func TestNewInsightsRequiresDeps(t *testing.T) {
	svc, _ := newService(t, nil)
	full := Deps{Scope: svc.scope, Reader: svc.reader, Registry: svc.registry, Cache: svc.cache, Now: svc.now, Settings: svc.settings, Logger: svc.logger, HealthSettings: svc.healthSettings, Metrics: svc.metrics,
		Facts: DefaultFacts(), MetricRunner: &fakeMetricRunner{}, StoredValues: &fakeStoredValues{}, Gate: NewHealthGate(1), QueryGate: NewQueryGate(1), PipelineState: &fakePipeline{}}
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
		{"health settings", func(d *Deps) { d.HealthSettings = nil }},
		{"metrics", func(d *Deps) { d.Metrics = nil }},
		{"facts", func(d *Deps) { d.Facts = nil }},
		{"metric runner", func(d *Deps) { d.MetricRunner = nil }},
		{"stored values", func(d *Deps) { d.StoredValues = nil }},
		{"gate", func(d *Deps) { d.Gate = nil }},
		{"query gate", func(d *Deps) { d.QueryGate = nil }},
		{"pipeline state", func(d *Deps) { d.PipelineState = nil }},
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

	t.Run("a panicking run logs its duration once and the panic still comes back as an error", func(t *testing.T) {
		clk := &clock{now: start}
		svc, runner, logger := newServiceWithClock(t, []string{"Alpha"}, clk.Now)
		runner.panics = true
		_, err := svc.RunQuery(ctx, Caller{}, request())
		require.Error(t, err)
		require.Contains(t, err.Error(), "panicked")
		require.Equal(t, []string{"insights query test.fake projects=1 took=0ms outcome=panic"}, logger.recorded())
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

func newHealthService(t *testing.T, store *fakeHealthStore) *Insights {
	svc, _ := newService(t, nil)
	svc.healthSettings = store
	return svc
}

func axisEntry(t *testing.T, resp models.HealthSettingsResponse, axis models.Axis) models.HealthAxisSetting {
	for _, a := range resp.Axes {
		if a.Key == axis {
			return a
		}
	}
	require.FailNow(t, "axis missing", string(axis))
	return models.HealthAxisSetting{}
}

func TestGetHealthSettingsMergesStoredOverrides(t *testing.T) {
	store := &fakeHealthStore{rows: []models.HealthSetting{
		hrow(models.HealthKindAxisWeight, "flow", "1.2"),
		hrow(models.HealthKindMetricAnchors, "lead_time_h_p50", "[1,2,3,4]"),
		hrow(models.HealthKindGateThreshold, "team_size", "4"),
	}}
	svc := newHealthService(t, store)
	resp, err := svc.GetHealthSettings(context.Background(), Caller{})
	require.NoError(t, err)

	require.Len(t, resp.Axes, len(models.Axes()))
	require.Equal(t, models.HealthAxisSetting{Key: models.AxisFlow, Weight: 1.2, DefaultWeight: 1, Overridden: true}, axisEntry(t, resp, models.AxisFlow))
	require.False(t, axisEntry(t, resp, models.AxisThroughput).Overridden)

	require.Len(t, resp.Metrics, len(DefaultMetrics()))
	var lead models.HealthMetricSetting
	for _, m := range resp.Metrics {
		if m.Key == models.MetricLeadTimeHP50 {
			lead = m
		}
	}
	require.Equal(t, [4]float64{1, 2, 3, 4}, lead.Anchors)
	require.Equal(t, [4]float64{24, 168, 720, 4320}, lead.Defaults.Anchors)
	require.Equal(t, models.HealthMetricOverridden{Anchors: true}, lead.Overridden)
	require.True(t, lead.Enabled)
	require.Equal(t, models.AxisThroughput, lead.Axis)
	require.Equal(t, -1, lead.Direction)
	require.NotEmpty(t, lead.Label)

	require.Len(t, resp.GateThresholds, 4)
	require.Equal(t, models.HealthGateThreshold{Key: "team_size", Value: 4, Default: 6, Min: 1, Max: 50, Overridden: true}, resp.GateThresholds[0])
	require.False(t, resp.GateThresholds[1].Overridden)
}

func TestPutHealthSettings(t *testing.T) {
	admin := func(email string) Caller {
		return Caller{Admin: true, User: &common.User{Email: email}}
	}
	cases := []struct {
		name       string
		caller     Caller
		req        models.HealthSettingsRequest
		wantStatus int
		wantRows   int
		wantBy     string
	}{
		{
			name:       "not an admin",
			caller:     Caller{User: &common.User{Email: "dev@example.test"}},
			req:        models.HealthSettingsRequest{AxisWeights: map[models.Axis]*float64{"flow": fp(1.2)}},
			wantStatus: 403,
		},
		{
			name:     "an admin applies the rows",
			caller:   admin("  Boss@Example.test "),
			req:      models.HealthSettingsRequest{AxisWeights: map[models.Axis]*float64{"flow": fp(1.2)}, GateThresholds: map[string]*float64{"team_size": fp(4)}},
			wantRows: 2,
			wantBy:   "boss@example.test",
		},
		{
			name:     "no email falls back to customer-admin",
			caller:   Caller{Admin: true},
			req:      models.HealthSettingsRequest{AxisWeights: map[models.Axis]*float64{"flow": fp(1.2)}},
			wantRows: 1,
			wantBy:   "customer-admin",
		},
		{
			name:   "a metric patch writes only the fields it carries",
			caller: admin("boss@example.test"),
			req: models.HealthSettingsRequest{Metrics: map[models.MetricKey]models.HealthMetricPatch{
				"lead_time_h_p50": {Weight: fp(1), Anchors: &[]*float64{fp(1), fp(2), fp(3), fp(4)}},
			}},
			wantRows: 2,
			wantBy:   "boss@example.test",
		},
		{
			name:       "part of the request is invalid",
			caller:     admin("boss@example.test"),
			req:        models.HealthSettingsRequest{AxisWeights: map[models.Axis]*float64{"flow": fp(1.2)}, GateThresholds: map[string]*float64{"team_size": fp(99)}},
			wantStatus: 400,
		},
		{
			name:       "an unknown axis",
			caller:     admin("boss@example.test"),
			req:        models.HealthSettingsRequest{AxisWeights: map[models.Axis]*float64{"bogus": fp(1)}},
			wantStatus: 400,
		},
		{
			name:       "an unknown metric",
			caller:     admin("boss@example.test"),
			req:        models.HealthSettingsRequest{Metrics: map[models.MetricKey]models.HealthMetricPatch{"bogus": {Weight: fp(1)}}},
			wantStatus: 400,
		},
		{
			name:       "an unknown threshold",
			caller:     admin("boss@example.test"),
			req:        models.HealthSettingsRequest{GateThresholds: map[string]*float64{"bogus": fp(1)}},
			wantStatus: 400,
		},
		{
			name:       "anchors of the wrong length",
			caller:     admin("boss@example.test"),
			req:        models.HealthSettingsRequest{Metrics: map[models.MetricKey]models.HealthMetricPatch{"lead_time_h_p50": {Anchors: &[]*float64{fp(1), fp(2), fp(3)}}}},
			wantStatus: 400,
		},
		{
			name:       "a fractional min n",
			caller:     admin("boss@example.test"),
			req:        models.HealthSettingsRequest{Metrics: map[models.MetricKey]models.HealthMetricPatch{"lead_time_h_p50": {MinN: fp(2.5)}}},
			wantStatus: 400,
		},
		{
			name:       "anchors out of order",
			caller:     admin("boss@example.test"),
			req:        models.HealthSettingsRequest{Metrics: map[models.MetricKey]models.HealthMetricPatch{"lead_time_h_p50": {Anchors: &[]*float64{fp(4), fp(3), fp(2), fp(1)}}}},
			wantStatus: 400,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeHealthStore{}
			svc := newHealthService(t, store)
			resp, err := svc.PutHealthSettings(context.Background(), tc.caller, tc.req)
			if tc.wantStatus != 0 {
				require.Error(t, err)
				require.Equal(t, tc.wantStatus, err.GetType().GetHttpCode())
				require.Empty(t, store.applied)
				return
			}
			require.NoError(t, err)
			require.Len(t, store.applied, 1)
			require.Len(t, store.applied[0], tc.wantRows)
			require.Equal(t, []string{tc.wantBy}, store.appliedBy)
			require.Len(t, resp.Axes, len(models.Axes()))
		})
	}
}

func TestPutHealthSettingsReturnsTheMergedSettings(t *testing.T) {
	store := &fakeHealthStore{rows: []models.HealthSetting{hrow(models.HealthKindGateThreshold, "team_size", "4")}}
	svc := newHealthService(t, store)
	resp, err := svc.PutHealthSettings(context.Background(), Caller{Admin: true}, models.HealthSettingsRequest{AxisWeights: map[models.Axis]*float64{"flow": fp(1.2)}})
	require.NoError(t, err)
	require.Equal(t, 1.2, axisEntry(t, resp, models.AxisFlow).Weight)
	require.Equal(t, 4.0, resp.GateThresholds[0].Value)
	require.True(t, resp.GateThresholds[0].Overridden)
}

func TestPutHealthSettingsChecksTheMergeWithStoredRows(t *testing.T) {
	store := &fakeHealthStore{rows: []models.HealthSetting{
		hrow(models.HealthKindAxisWeight, "throughput", "0"),
		hrow(models.HealthKindAxisWeight, "stability", "0"),
		hrow(models.HealthKindAxisWeight, "quality", "0"),
	}}
	svc := newHealthService(t, store)
	_, err := svc.PutHealthSettings(context.Background(), Caller{Admin: true}, models.HealthSettingsRequest{AxisWeights: map[models.Axis]*float64{"flow": fp(0)}})
	require.Error(t, err)
	require.Equal(t, 400, err.GetType().GetHttpCode())
	require.Empty(t, store.applied)
}

func TestResetHealthSetting(t *testing.T) {
	zeroed := func(axes ...string) []models.HealthSetting {
		var rows []models.HealthSetting
		for _, axis := range axes {
			rows = append(rows, hrow(models.HealthKindAxisWeight, axis, "0"))
		}
		return rows
	}
	cases := []struct {
		name       string
		caller     Caller
		rows       []models.HealthSetting
		kind, key  string
		wantStatus int
		wantDelete bool
	}{
		{name: "not an admin", caller: Caller{}, kind: models.HealthKindAxisWeight, key: "flow", wantStatus: 403},
		{name: "an unknown kind", caller: Caller{Admin: true}, kind: "bogus", key: "flow", wantStatus: 400},
		{name: "an unknown axis", caller: Caller{Admin: true}, kind: models.HealthKindAxisWeight, key: "bogus", wantStatus: 400},
		{name: "an unknown metric", caller: Caller{Admin: true}, kind: models.HealthKindMetricWeight, key: "bogus", wantStatus: 400},
		{name: "an unknown threshold", caller: Caller{Admin: true}, kind: models.HealthKindGateThreshold, key: "bogus", wantStatus: 400},
		{
			name: "removes an override", caller: Caller{Admin: true},
			rows: []models.HealthSetting{hrow(models.HealthKindAxisWeight, "flow", "1.2")},
			kind: models.HealthKindAxisWeight, key: "flow", wantDelete: true,
		},
		{name: "an override that does not exist is not an error", caller: Caller{Admin: true}, kind: models.HealthKindAxisWeight, key: "flow", wantDelete: true},
		{
			name: "refused when fewer than 5 axes would stay enabled", caller: Caller{Admin: true},
			rows: zeroed("throughput", "stability", "quality", "ci_health", "flow"),
			kind: models.HealthKindAxisWeight, key: "flow", wantStatus: 400,
		},
		{
			name: "allowed when 5 axes would stay enabled", caller: Caller{Admin: true},
			rows: zeroed("throughput", "stability", "quality", "ci_health"),
			kind: models.HealthKindAxisWeight, key: "ci_health", wantDelete: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeHealthStore{rows: tc.rows}
			svc := newHealthService(t, store)
			resp, err := svc.ResetHealthSetting(context.Background(), tc.caller, tc.kind, tc.key)
			if tc.wantStatus != 0 {
				require.Error(t, err)
				require.Equal(t, tc.wantStatus, err.GetType().GetHttpCode())
				require.Empty(t, store.deleted)
				return
			}
			require.NoError(t, err)
			require.Equal(t, [][2]string{{tc.kind, tc.key}}, store.deleted)
			require.False(t, axisEntry(t, resp, models.Axis(tc.key)).Overridden)
		})
	}
}

type sharedOutcome struct {
	val int
	err errors.Error
}

// heldRun is a shared fn that hands out its context and returns when released.
type heldRun struct {
	ctxs    chan context.Context
	release chan struct{}
}

func newHeldRun() heldRun {
	return heldRun{ctxs: make(chan context.Context, 2), release: make(chan struct{})}
}

func (h heldRun) fn(ctx context.Context) (int, errors.Error) {
	h.ctxs <- ctx
	<-h.release
	return 7, nil
}

func startShared(ctx context.Context, g *runGroup, detached bool, fn func(context.Context) (int, errors.Error)) chan sharedOutcome {
	out := make(chan sharedOutcome, 1)
	go func() {
		val, err := sharedRun(ctx, g, "k", "test run", detached, fn)
		out <- sharedOutcome{val, err}
	}()
	return out
}

func waitForWaiters(t *testing.T, g *runGroup, n int) {
	require.Eventually(t, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.runs["k"] != nil && g.runs["k"].waiters == n
	}, time.Second, time.Millisecond)
}

func TestSharedRunCancelsWhenEveryCallerHasLeft(t *testing.T) {
	g, h := &runGroup{}, newHeldRun()
	ctx, cancel := context.WithCancel(context.Background())
	first, second := startShared(ctx, g, false, h.fn), startShared(ctx, g, false, h.fn)
	runCtx := <-h.ctxs
	waitForWaiters(t, g, 2)
	cancel()
	require.Error(t, (<-first).err)
	require.Error(t, (<-second).err)
	require.ErrorIs(t, runCtx.Err(), context.Canceled)
	close(h.release)
}

func TestSharedRunKeepsRunningWhileACallerWaits(t *testing.T) {
	g, h := &runGroup{}, newHeldRun()
	ctx, cancel := context.WithCancel(context.Background())
	leaving, staying := startShared(ctx, g, false, h.fn), startShared(context.Background(), g, false, h.fn)
	runCtx := <-h.ctxs
	waitForWaiters(t, g, 2)
	cancel()
	require.Error(t, (<-leaving).err)
	require.NoError(t, runCtx.Err())
	close(h.release)
	got := <-staying
	require.Nil(t, got.err)
	require.Equal(t, 7, got.val)
}

func TestSharedRunStartsAFreshRunAfterACancelledOne(t *testing.T) {
	g, h := &runGroup{}, newHeldRun()
	ctx, cancel := context.WithCancel(context.Background())
	first := startShared(ctx, g, false, h.fn)
	<-h.ctxs
	cancel()
	require.Error(t, (<-first).err)

	second := startShared(context.Background(), g, false, h.fn)
	select {
	case runCtx := <-h.ctxs:
		require.NoError(t, runCtx.Err())
	case <-time.After(time.Second):
		require.FailNow(t, "the new caller joined the cancelled run")
	}
	close(h.release)
	require.Equal(t, 7, (<-second).val)
}

func TestSharedRunKeepsADetachedRunForAReturningCaller(t *testing.T) {
	g, h := &runGroup{}, newHeldRun()
	ctx, cancel := context.WithCancel(context.Background())
	first := startShared(ctx, g, true, h.fn)
	<-h.ctxs
	cancel()
	require.Error(t, (<-first).err)

	second := startShared(context.Background(), g, true, h.fn)
	waitForWaiters(t, g, 1)
	close(h.release)
	got := <-second
	require.Nil(t, got.err)
	require.Equal(t, 7, got.val)
	require.Empty(t, h.ctxs, "the run started twice")
}

func TestRunQueryPresentWindowSharesASlot(t *testing.T) {
	ctx := context.Background()
	clock := time.Date(2026, 11, 2, 10, 1, 0, 0, time.UTC)
	runner := &fakeRunner{spec: Spec{
		ID: "test.server", SQL: "SELECT 1 AS n WHERE 1 IN @projects AND 2 >= @from AND 3 < @to",
		CacheTTL: time.Minute, MaxRows: 10, PresentWindow: 24 * time.Hour,
	}}
	svc, _ := newServiceWithRunner(t, []string{"Alpha"}, func() time.Time { return clock }, runner, &fakeSettings{})
	_, err := svc.RunQuery(ctx, Caller{}, serverRequest("Alpha"))
	require.NoError(t, err)
	clock = time.Date(2026, 11, 2, 10, 14, 0, 0, time.UTC)
	_, err = svc.RunQuery(ctx, Caller{}, serverRequest("Alpha"))
	require.NoError(t, err)
	require.Equal(t, 1, runner.calls)
	clock = time.Date(2026, 11, 2, 10, 16, 0, 0, time.UTC)
	_, err = svc.RunQuery(ctx, Caller{}, serverRequest("Alpha"))
	require.NoError(t, err)
	require.Equal(t, 2, runner.calls)
}

func TestRunQueryFullQueryGateReturnsUnavailableWithoutReadingTheDatabase(t *testing.T) {
	gate := NewHealthGate(1)
	runner := serverRunner("SELECT 1 AS n WHERE 1 IN @projects")
	svc, _ := newServiceWithRunner(t, []string{"Alpha"}, time.Now, runner, &fakeSettings{}, func(d *Deps) { d.QueryGate = gate; d.QueryGateWait = 50 * time.Millisecond })
	require.NoError(t, gate.Acquire(context.Background()))
	t.Cleanup(gate.Release)
	_, err := svc.RunQuery(context.Background(), Caller{}, serverRequest("Alpha"))
	require.Error(t, err)
	require.Equal(t, 503, err.GetType().GetHttpCode())
	require.Zero(t, runner.calls)
}

func TestRunQueryReleasesTheQueryGateSlot(t *testing.T) {
	runner := serverRunner("SELECT 1 AS n WHERE 1 IN @projects AND @now IS NOT NULL")
	svc, _ := newServiceWithRunner(t, []string{"Alpha", "Beta"}, time.Now, runner, &fakeSettings{}, func(d *Deps) { d.QueryGate = NewQueryGate(1); d.QueryGateWait = 50 * time.Millisecond })
	for _, project := range []string{"Alpha", "Beta"} {
		_, err := svc.RunQuery(context.Background(), Caller{}, serverRequest(project))
		require.NoError(t, err)
	}
	require.Equal(t, 2, runner.calls)
}
