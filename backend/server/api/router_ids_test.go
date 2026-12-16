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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/config"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	contextimpl "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/impls/logruslog"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/shared"
)

func TestPluginEndpointRefusesAnIDThatIsNotANumber(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const one, config1 = "connections/:connectionId", "connections/:connectionId/scope-configs/:scopeConfigId"
	const wild = "connections/:connectionId/scope-configs/*scopeConfigId"
	testCases := []struct {
		name   string
		role   string // "" is an API key
		method string
		path   string
		target string
		want   int
	}{
		{name: "admin patches", role: access.RoleCustomerAdmin, method: http.MethodPatch, path: one, target: "connections/5", want: http.StatusOK},
		{name: "admin patches digits then letters", role: access.RoleCustomerAdmin, method: http.MethodPatch, path: one, target: "connections/5abc", want: http.StatusBadRequest},
		{name: "admin deletes digits then letters", role: access.RoleCustomerAdmin, method: http.MethodDelete, path: one, target: "connections/5abc", want: http.StatusBadRequest},
		{name: "an API key with a bad id", method: http.MethodPatch, path: one, target: "connections/5abc", want: http.StatusBadRequest},
		{name: "an encoded slash", role: access.RoleCustomerAdmin, method: http.MethodPatch, path: one, target: "connections/%2F5", want: http.StatusBadRequest},
		{name: "an editor still gets not found", role: access.RoleEditor, method: http.MethodPatch, path: one, target: "connections/5abc", want: http.StatusNotFound},
		{name: "a bad scope config id", role: access.RoleEditor, method: http.MethodPatch, path: config1, target: "connections/1/scope-configs/7abc", want: http.StatusBadRequest},
		{name: "a scope config", role: access.RoleEditor, method: http.MethodPatch, path: config1, target: "connections/1/scope-configs/7", want: http.StatusOK},
		{name: "a wildcard scope config", role: access.RoleEditor, method: http.MethodPatch, path: wild, target: "connections/1/scope-configs/7", want: http.StatusOK},
		{name: "a bad wildcard scope config", role: access.RoleEditor, method: http.MethodPatch, path: wild, target: "connections/1/scope-configs/7abc", want: http.StatusBadRequest},
		{name: "a bad python scope config id in the projects route", role: access.RoleCustomerAdmin, method: http.MethodGet, path: "scope-config/:id/projects", target: "scope-config/7abc/projects", want: http.StatusBadRequest},
		{name: "a bad python scope config id", role: access.RoleEditor, method: http.MethodPatch, path: "connections/:connectionId/scope-configs/:id", target: "connections/1/scope-configs/7abc", want: http.StatusBadRequest},
		{name: "a python scope config", role: access.RoleEditor, method: http.MethodPatch, path: "connections/:connectionId/scope-configs/:id", target: "connections/1/scope-configs/7", want: http.StatusOK},
		{name: "a scope id is free text", role: access.RoleEditor, method: http.MethodGet, path: "connections/:connectionId/scopes/:scopeId", target: "connections/1/scopes/org", want: http.StatusOK},
		{name: "a webhook by name", role: access.RoleCustomerAdmin, method: http.MethodPatch, path: "connections/by-name/:connectionName", target: "connections/by-name/ci", want: http.StatusOK},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			router := gin.New()
			router.UseRawPath = true
			role := testCase.role
			router.Use(func(c *gin.Context) {
				if role == "" {
					c.Request = shared.SetRestAuthUser(c.Request, &common.User{Name: "key"})
				} else {
					access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role, Email: "person@example.com"})
				}
				c.Next()
			})
			called := false
			handler := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				called = true
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, "github", map[string]map[string]plugin.ApiResourceHandler{
				testCase.path: {testCase.method: handler},
			})

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(testCase.method, "/plugins/github/"+testCase.target, strings.NewReader("")))

			if response.Code != testCase.want || called != (testCase.want == http.StatusOK) {
				t.Fatalf("status = %d called=%v body=%s, want %d", response.Code, called, response.Body.String(), testCase.want)
			}
		})
	}
}
