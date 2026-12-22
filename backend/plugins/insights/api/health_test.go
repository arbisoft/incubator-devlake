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

package api

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

type healthCall struct {
	ctx           context.Context
	caller        service.Caller
	project, axis string
	asOf          string
}

// fakeScoreService answers like the real service for the cases the handlers pass through.
type fakeScoreService struct {
	health models.HealthResponse
	trend  models.TrendResponse
	last   healthCall
	calls  int
}

func (f *fakeScoreService) check(project, axis, asOf string) errors.Error {
	if project != "alpha" {
		return errors.NotFound.New("project not found")
	}
	if axis != "" && axis != "flow" {
		return errors.BadInput.New("unknown axis")
	}
	if asOf == "2999-01-01" {
		return errors.BadInput.New("asOf is in the future")
	}
	return nil
}

func (f *fakeScoreService) Health(ctx context.Context, caller service.Caller, project, asOf, axis string) (models.HealthResponse, errors.Error) {
	f.calls++
	f.last = healthCall{ctx: ctx, caller: caller, project: project, axis: axis, asOf: asOf}
	if err := f.check(project, axis, asOf); err != nil {
		return models.HealthResponse{}, err
	}
	return f.health, nil
}

func (f *fakeScoreService) Trend(ctx context.Context, caller service.Caller, project, axis, asOf string) (models.TrendResponse, errors.Error) {
	f.calls++
	f.last = healthCall{ctx: ctx, caller: caller, project: project, axis: axis, asOf: asOf}
	if err := f.check(project, axis, asOf); err != nil {
		return models.TrendResponse{}, err
	}
	return f.trend, nil
}

func (f *fakeScoreService) ForgetProject(string) {}

func useScoreFake(t *testing.T, f *fakeScoreService) {
	previous := scoreSvc
	scoreSvc = f
	t.Cleanup(func() { scoreSvc = previous })
}

func TestHealthHandlers(t *testing.T) {
	user := &common.User{Email: "dev@example.test"}
	cases := []struct {
		name       string
		call       func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error)
		params     map[string]string
		query      url.Values
		wantStatus int
		wantBody   interface{}
	}{
		{"health ok", GetHealth, map[string]string{"project": "alpha"}, nil, 200, models.HealthResponse{Project: "alpha"}},
		{"health with asOf", GetHealth, map[string]string{"project": "alpha"}, url.Values{"asOf": {"2026-12-05"}}, 200, models.HealthResponse{Project: "alpha"}},
		{"health for one axis", GetHealth, map[string]string{"project": "alpha"}, url.Values{"axis": {"flow"}}, 200, models.HealthResponse{Project: "alpha"}},
		{"health unknown axis", GetHealth, map[string]string{"project": "alpha"}, url.Values{"axis": {"bogus"}}, 400, nil},
		{"health out of scope", GetHealth, map[string]string{"project": "beta"}, nil, 404, nil},
		{"health future asOf", GetHealth, map[string]string{"project": "alpha"}, url.Values{"asOf": {"2999-01-01"}}, 400, nil},
		{"trend ok", GetAxisTrend, map[string]string{"project": "alpha", "axis": "flow"}, nil, 200, models.TrendResponse{Project: "alpha"}},
		{"trend out of scope", GetAxisTrend, map[string]string{"project": "beta", "axis": "flow"}, nil, 404, nil},
		{"trend unknown axis", GetAxisTrend, map[string]string{"project": "alpha", "axis": "bogus"}, nil, 400, nil},
		{"trend future asOf", GetAxisTrend, map[string]string{"project": "alpha", "axis": "flow"}, url.Values{"asOf": {"2999-01-01"}}, 400, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeScoreService{health: models.HealthResponse{Project: "alpha"}, trend: models.TrendResponse{Project: "alpha"}}
			useScoreFake(t, fake)
			req, _ := http.NewRequestWithContext(context.WithValue(context.Background(), ctxKey{}, "marker"), http.MethodGet, "/", nil)
			out, err := tc.call(&plugin.ApiResourceInput{Request: req, Params: tc.params, Query: tc.query, User: user, IsCustomerAdmin: true})
			if tc.wantStatus != 200 {
				require.Nil(t, out)
				require.Error(t, err)
				require.Equal(t, tc.wantStatus, err.GetType().GetHttpCode())
				return
			}
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, out.Status)
			require.Equal(t, tc.wantBody, out.Body)
			require.Equal(t, tc.params["project"], fake.last.project)
			wantAxis := tc.params["axis"]
			if wantAxis == "" {
				wantAxis = tc.query.Get("axis")
			}
			require.Equal(t, wantAxis, fake.last.axis)
			require.Equal(t, tc.query.Get("asOf"), fake.last.asOf)
			require.Same(t, user, fake.last.caller.User)
			require.True(t, fake.last.caller.Admin)
			require.Equal(t, "marker", fake.last.ctx.Value(ctxKey{}))
		})
	}
}
