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
	"net/http/httptest"
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

// fakeHealthService refuses non-admins the way the real service does.
type fakeHealthService struct {
	resp      models.HealthSettingsResponse
	calls     int
	gotCtx    context.Context
	gotCaller service.Caller
	gotReq    models.HealthSettingsRequest
	gotKind   string
	gotKey    string
}

func (f *fakeHealthService) record(ctx context.Context, caller service.Caller) errors.Error {
	f.calls++
	f.gotCtx = ctx
	f.gotCaller = caller
	return nil
}

func (f *fakeHealthService) GetHealthSettings(ctx context.Context, caller service.Caller) (models.HealthSettingsResponse, errors.Error) {
	return f.resp, f.record(ctx, caller)
}

func (f *fakeHealthService) PutHealthSettings(ctx context.Context, caller service.Caller, req models.HealthSettingsRequest) (models.HealthSettingsResponse, errors.Error) {
	f.gotReq = req
	if err := f.record(ctx, caller); err != nil {
		return models.HealthSettingsResponse{}, err
	}
	if !caller.Admin {
		return models.HealthSettingsResponse{}, errors.Forbidden.New("only a customer admin can change scoring settings")
	}
	return f.resp, nil
}

func (f *fakeHealthService) ResetHealthSetting(ctx context.Context, caller service.Caller, kind, key string) (models.HealthSettingsResponse, errors.Error) {
	f.gotKind, f.gotKey = kind, key
	if err := f.record(ctx, caller); err != nil {
		return models.HealthSettingsResponse{}, err
	}
	if !caller.Admin {
		return models.HealthSettingsResponse{}, errors.Forbidden.New("only a customer admin can change scoring settings")
	}
	return f.resp, nil
}

func fp(v float64) *float64 { return &v }

func useHealthFake(t *testing.T, f *fakeHealthService) {
	previous := healthSvc
	healthSvc = f
	t.Cleanup(func() { healthSvc = previous })
}

func TestPutHealthSettingsRejectsBadBodies(t *testing.T) {
	cases := []struct {
		name string
		body map[string]interface{}
	}{
		{"axis weights not an object", map[string]interface{}{"axisWeights": "flow"}},
		{"axis weight not a number", map[string]interface{}{"axisWeights": map[string]interface{}{"flow": "heavy"}}},
		{"metrics not an object", map[string]interface{}{"metrics": []interface{}{"lead_time_h_p50"}}},
		{"metric weight not a number", map[string]interface{}{"metrics": map[string]interface{}{"lead_time_h_p50": map[string]interface{}{"weight": "heavy"}}}},
		{"metric enabled not a bool", map[string]interface{}{"metrics": map[string]interface{}{"lead_time_h_p50": map[string]interface{}{"enabled": []interface{}{true}}}}},
		{"metric anchors not an array", map[string]interface{}{"metrics": map[string]interface{}{"lead_time_h_p50": map[string]interface{}{"anchors": "1,2,3,4"}}}},
		{"threshold not a number", map[string]interface{}{"gateThresholds": map[string]interface{}{"team_size": "four"}}},
		{"unknown top-level field", map[string]interface{}{"axisWeight": map[string]interface{}{"flow": 1.0}}},
		{"unknown field in a metric patch", map[string]interface{}{"metrics": map[string]interface{}{"lead_time_h_p50": map[string]interface{}{"wieght": 1.0}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeHealthService{}
			useHealthFake(t, fake)
			out, err := PutHealthSettings(&plugin.ApiResourceInput{Body: tc.body, IsCustomerAdmin: true})
			require.Nil(t, out)
			require.Error(t, err)
			require.Equal(t, 400, err.GetType().GetHttpCode())
			require.Zero(t, fake.calls)
		})
	}
}

func TestPutHealthSettingsNonAdminGets403BeforeTheBodyIsRead(t *testing.T) {
	fake := &fakeHealthService{}
	useHealthFake(t, fake)
	out, err := PutHealthSettings(&plugin.ApiResourceInput{Body: map[string]interface{}{"axisWeights": "flow"}})
	require.Nil(t, out)
	require.Error(t, err)
	require.Equal(t, 403, err.GetType().GetHttpCode())
	require.Contains(t, err.Error(), plugin.CustomerAdminRequiredMessage)
	require.Zero(t, fake.calls)
}

func TestPutHealthSettingsPassesTheDecodedBody(t *testing.T) {
	fake := &fakeHealthService{}
	useHealthFake(t, fake)
	body := map[string]interface{}{
		"axisWeights": map[string]interface{}{"flow": 1.2},
		"metrics": map[string]interface{}{
			"lead_time_h_p50": map[string]interface{}{"weight": 1.0, "enabled": true, "anchors": []interface{}{1.0, 2.0, 3.0, 4.0}, "minN": 5.0},
			"rework_rate":     map[string]interface{}{"enabled": false},
		},
		"gateThresholds": map[string]interface{}{"team_size": 4.0},
	}
	_, err := PutHealthSettings(&plugin.ApiResourceInput{Body: body, IsCustomerAdmin: true})
	require.NoError(t, err)
	yes, no, five, anchors, weight := true, false, 5.0, []*float64{fp(1), fp(2), fp(3), fp(4)}, 1.0
	require.Equal(t, models.HealthSettingsRequest{
		AxisWeights: map[models.Axis]*float64{"flow": fp(1.2)},
		Metrics: map[models.MetricKey]models.HealthMetricPatch{
			"lead_time_h_p50": {Weight: &weight, Enabled: &yes, Anchors: &anchors, MinN: &five},
			"rework_rate":     {Enabled: &no},
		},
		GateThresholds: map[string]*float64{"team_size": fp(4)},
	}, fake.gotReq)
}

func TestPutHealthSettingsAcceptsAnEmptyBody(t *testing.T) {
	fake := &fakeHealthService{}
	useHealthFake(t, fake)
	_, err := PutHealthSettings(&plugin.ApiResourceInput{IsCustomerAdmin: true})
	require.NoError(t, err)
	require.Equal(t, 1, fake.calls)
	require.Equal(t, models.HealthSettingsRequest{}, fake.gotReq)
}

func TestHealthSettingsHandlersPassContextAndCaller(t *testing.T) {
	user := &common.User{Email: "boss@example.test"}
	req := httptest.NewRequest(http.MethodPut, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, "marker"))
	want := models.HealthSettingsResponse{Axes: []models.HealthAxisSetting{{Key: models.AxisFlow, Weight: 1}}}
	input := &plugin.ApiResourceInput{
		Request:         req,
		Params:          map[string]string{"kind": "axis_weight", "key": "flow"},
		Body:            map[string]interface{}{"axisWeights": map[string]interface{}{"flow": 1.0}},
		User:            user,
		IsCustomerAdmin: true,
	}
	cases := []struct {
		name string
		call func(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error)
	}{
		{"get", GetHealthSettings},
		{"put", PutHealthSettings},
		{"delete", DeleteHealthSetting},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeHealthService{resp: want}
			useHealthFake(t, fake)
			out, err := tc.call(input)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, out.Status)
			require.Equal(t, want, out.Body)
			require.Equal(t, "marker", fake.gotCtx.Value(ctxKey{}))
			require.Same(t, user, fake.gotCaller.User)
			require.True(t, fake.gotCaller.Admin)
		})
	}

	fake := &fakeHealthService{}
	useHealthFake(t, fake)
	_, err := DeleteHealthSetting(input)
	require.NoError(t, err)
	require.Equal(t, "axis_weight", fake.gotKind)
	require.Equal(t, "flow", fake.gotKey)
}

func TestHealthSettingsWritesNeedAnAdmin(t *testing.T) {
	input := &plugin.ApiResourceInput{
		Params: map[string]string{"kind": "axis_weight", "key": "flow"},
		Body:   map[string]interface{}{"axisWeights": map[string]interface{}{"flow": 1.0}},
		User:   &common.User{Email: "dev@example.test"},
	}
	for name, call := range map[string]func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error){"put": PutHealthSettings, "delete": DeleteHealthSetting} {
		useHealthFake(t, &fakeHealthService{})
		out, err := call(input)
		require.Nil(t, out, name)
		require.Error(t, err, name)
		require.Equal(t, 403, err.GetType().GetHttpCode(), name)
	}
}

func TestGetHealthSettingsAllowsAnyCaller(t *testing.T) {
	useHealthFake(t, &fakeHealthService{})
	out, err := GetHealthSettings(&plugin.ApiResourceInput{User: &common.User{Email: "dev@example.test"}})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, out.Status)
}
