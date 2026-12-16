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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeScope struct{ allowed []string }

func (f fakeScope) Allowed(_ context.Context, _ Caller) ([]string, errors.Error) {
	return append([]string{}, f.allowed...), nil
}

type fakeRunner struct {
	spec  Spec
	calls int
	bound [][]string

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
	for _, raw := range args.Named() {
		if arg, ok := raw.(sql.NamedArg); ok && arg.Name == projectsParam {
			projects, _ := arg.Value.([]string)
			f.bound = append(f.bound, projects)
		}
	}
	return Result[stubRow]{Rows: []stubRow{{N: 1}}, Meta: models.Meta{Truncated: true}}, nil
}

func newService(t *testing.T, allowed []string) (*Insights, *fakeRunner) {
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
		Now:      time.Now,
	})
	require.NoError(t, err)
	return svc, runner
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
	full := Deps{Scope: svc.scope, Reader: svc.reader, Registry: svc.registry, Cache: svc.cache, Now: svc.now}
	cases := []struct {
		name   string
		mutate func(d *Deps)
	}{
		{"scope", func(d *Deps) { d.Scope = nil }},
		{"reader", func(d *Deps) { d.Reader = nil }},
		{"registry", func(d *Deps) { d.Registry = nil }},
		{"cache", func(d *Deps) { d.Cache = nil }},
		{"clock", func(d *Deps) { d.Now = nil }},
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
