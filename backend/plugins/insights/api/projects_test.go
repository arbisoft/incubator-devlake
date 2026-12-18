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
	"net/url"
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

type fakeService struct {
	projects  []models.ProjectSummary
	err       errors.Error
	gotCaller service.Caller
	calls     int
	gotCtx    context.Context

	queryResp   service.Response
	gotReq      models.QueryRequest
	queryCaller service.Caller
	queryCall   int

	settingsResp   models.ProjectSettingsResponse
	gotProject     string
	gotSettings    service.ProjectSettings
	settingsCaller service.Caller
	settingsCalls  int
}

func (f *fakeService) GetProjectSettings(ctx context.Context, caller service.Caller, project string) (models.ProjectSettingsResponse, errors.Error) {
	f.settingsCalls++
	f.gotCtx = ctx
	f.settingsCaller = caller
	f.gotProject = project
	return f.settingsResp, f.err
}

func (f *fakeService) PutProjectSettings(ctx context.Context, caller service.Caller, project string, in service.ProjectSettings) (models.ProjectSettingsResponse, errors.Error) {
	f.settingsCalls++
	f.gotCtx = ctx
	f.settingsCaller = caller
	f.gotProject = project
	f.gotSettings = in
	return f.settingsResp, f.err
}

func (f *fakeService) RunQuery(ctx context.Context, caller service.Caller, req models.QueryRequest) (service.Response, errors.Error) {
	f.queryCall++
	f.gotCtx = ctx
	f.queryCaller = caller
	f.gotReq = req
	return f.queryResp, f.err
}

func (f *fakeService) ListProjects(ctx context.Context, caller service.Caller) ([]models.ProjectSummary, errors.Error) {
	f.calls++
	f.gotCtx = ctx
	f.gotCaller = caller
	return f.projects, f.err
}

func useFake(t *testing.T, f *fakeService) {
	previous := svc
	svc = f
	t.Cleanup(func() { svc = previous })
}

func TestListProjects(t *testing.T) {
	user := &common.User{Name: "Dev", Email: "dev@example.test"}

	t.Run("passes the caller through and returns the list", func(t *testing.T) {
		fake := &fakeService{projects: []models.ProjectSummary{{Name: "Alpha"}, {Name: "Beta"}}}
		useFake(t, fake)
		out, err := ListProjects(&plugin.ApiResourceInput{User: user, IsCustomerAdmin: true})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, out.Status)
		require.Equal(t, fake.projects, out.Body)
		require.Same(t, user, fake.gotCaller.User)
		require.True(t, fake.gotCaller.Admin)
		require.Equal(t, 1, fake.calls)
	})

	t.Run("returns the service error as is", func(t *testing.T) {
		boom := errors.Default.New("boom")
		useFake(t, &fakeService{err: boom})
		out, err := ListProjects(&plugin.ApiResourceInput{User: user})
		require.Nil(t, out)
		require.Equal(t, boom, err)
	})
}

type ctxKey struct{}

func TestHandlersUseTheRequestContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, "marker"))
	cases := []struct {
		name string
		call func(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error)
	}{
		{"projects", ListProjects},
		{"query", RunQuery},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeService{}
			useFake(t, fake)
			_, err := tc.call(&plugin.ApiResourceInput{Request: req, Query: url.Values{"query": {"landing.tokens_by_model"}}})
			require.NoError(t, err)
			require.Equal(t, "marker", fake.gotCtx.Value(ctxKey{}))
		})
	}
}
