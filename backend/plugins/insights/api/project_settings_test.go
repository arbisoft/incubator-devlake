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

func TestPutProjectSettingsRejectsBadBodies(t *testing.T) {
	cases := []struct {
		name string
		body map[string]interface{}
	}{
		{"no body", nil},
		{"missing timezone", map[string]interface{}{"productionEnvironments": []interface{}{"prod"}}},
		{"missing environments", map[string]interface{}{"timezone": "UTC"}},
		{"wrong timezone type", map[string]interface{}{"timezone": []interface{}{"UTC"}, "productionEnvironments": []interface{}{"prod"}}},
		{"wrong environments type", map[string]interface{}{"timezone": "UTC", "productionEnvironments": "prod"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeService{}
			useFake(t, fake)
			out, err := PutProjectSettings(&plugin.ApiResourceInput{Params: map[string]string{"project": "Alpha"}, Body: tc.body})
			require.Nil(t, out)
			require.Error(t, err)
			require.Equal(t, 400, err.GetType().GetHttpCode())
			require.Zero(t, fake.settingsCalls)
		})
	}
}

func TestProjectSettingsHandlersPassContextAndCaller(t *testing.T) {
	user := &common.User{Email: "dev@example.test"}
	req := httptest.NewRequest(http.MethodPut, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, "marker"))
	want := models.ProjectSettingsResponse{Project: "Alpha", Timezone: "UTC", ProductionEnvironments: []string{"prod"}}
	input := &plugin.ApiResourceInput{
		Request:         req,
		Params:          map[string]string{"project": "Alpha"},
		Body:            map[string]interface{}{"timezone": "UTC", "productionEnvironments": []interface{}{"prod"}},
		User:            user,
		IsCustomerAdmin: true,
	}
	cases := []struct {
		name string
		call func(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error)
	}{
		{"get", GetProjectSettings},
		{"put", PutProjectSettings},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeService{settingsResp: want}
			useFake(t, fake)
			out, err := tc.call(input)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, out.Status)
			require.Equal(t, want, out.Body)
			require.Equal(t, "marker", fake.gotCtx.Value(ctxKey{}))
			require.Same(t, user, fake.settingsCaller.User)
			require.True(t, fake.settingsCaller.Admin)
			require.Equal(t, "Alpha", fake.gotProject)
		})
	}

	fake := &fakeService{}
	useFake(t, fake)
	_, err := PutProjectSettings(input)
	require.NoError(t, err)
	require.Equal(t, service.ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod"}}, fake.gotSettings)
}

func TestProjectSettingsHandlersReturnServiceErrors(t *testing.T) {
	boom := errors.NotFound.New("project not found")
	useFake(t, &fakeService{err: boom})
	input := &plugin.ApiResourceInput{
		Params: map[string]string{"project": "Alpha"},
		Body:   map[string]interface{}{"timezone": "UTC", "productionEnvironments": []interface{}{"prod"}},
	}
	for name, call := range map[string]func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error){"get": GetProjectSettings, "put": PutProjectSettings} {
		out, err := call(input)
		require.Nil(t, out, name)
		require.Equal(t, boom, err, name)
	}
}
