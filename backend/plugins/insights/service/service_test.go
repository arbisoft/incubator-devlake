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
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeScope struct{ allowed []string }

func (f fakeScope) Allowed(_ context.Context, _ *common.User) ([]string, errors.Error) {
	return append([]string{}, f.allowed...), nil
}

type fakeRunner struct {
	spec  Spec
	calls int
	bound [][]string
}

func (f *fakeRunner) Spec() Spec        { return f.spec }
func (f *fakeRunner) Columns() []string { return []string{"n"} }
func (f *fakeRunner) Empty() Response   { return Result[stubRow]{Rows: []stubRow{}} }
func (f *fakeRunner) Run(_ context.Context, _ *gorm.DB, _ string, _ int, args BoundArgs) (Response, errors.Error) {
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
		_, err := svc.RunQuery(ctx, nil, req)
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
		require.Zero(t, runner.calls)
	})

	t.Run("selected project outside allowed is not bound", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha", "Beta"})
		_, err := svc.RunQuery(ctx, nil, request("Alpha", "Zeta"))
		require.NoError(t, err)
		require.Equal(t, [][]string{{"Alpha"}}, runner.bound)
	})

	t.Run("empty allowed list returns the empty response", func(t *testing.T) {
		svc, runner := newService(t, []string{})
		resp, err := svc.RunQuery(ctx, nil, request())
		require.NoError(t, err)
		require.Equal(t, Result[stubRow]{Rows: []stubRow{}}, resp)
		require.Zero(t, runner.calls)
	})

	t.Run("bad param with an empty allowed list is a 400", func(t *testing.T) {
		svc, runner := newService(t, []string{})
		req := request()
		req.Params = map[string]string{"from": "garbage"}
		_, err := svc.RunQuery(ctx, nil, req)
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
		require.Zero(t, runner.calls)
	})

	t.Run("identical second call is served from the cache", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha"})
		first, err := svc.RunQuery(ctx, nil, request())
		require.NoError(t, err)
		require.False(t, first.ResultMeta().Cached)
		second, err := svc.RunQuery(ctx, nil, request())
		require.NoError(t, err)
		require.Equal(t, 1, runner.calls)
		require.True(t, second.ResultMeta().Cached)
		require.Zero(t, second.ResultMeta().TookMs)
		require.True(t, second.ResultMeta().Truncated)
	})

	t.Run("different project set runs again", func(t *testing.T) {
		svc, runner := newService(t, []string{"Alpha", "Beta"})
		_, err := svc.RunQuery(ctx, nil, request("Alpha"))
		require.NoError(t, err)
		_, err = svc.RunQuery(ctx, nil, request("Beta"))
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
