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
	"reflect"
	"strings"
	"testing"

	"github.com/apache/incubator-devlake/core/config"
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	contextimpl "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/impls/logruslog"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/projectguard"
	"github.com/apache/incubator-devlake/server/api/shared"
	remotemodels "github.com/apache/incubator-devlake/server/services/remote/models"
	"github.com/gin-gonic/gin"
)

// fakeScope is a data scope whose id is its Key.
type fakeScope struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

func (s fakeScope) ScopeId() string          { return s.Key }
func (s fakeScope) ScopeName() string        { return s.Name }
func (fakeScope) TableName() string          { return "_tool_fake_scopes" }
func (fakeScope) ScopeFullName() string      { return "" }
func (fakeScope) ScopeParams() interface{}   { return nil }
func (fakeScope) ScopeConnectionId() uint64  { return 0 }
func (fakeScope) ScopeScopeConfigId() uint64 { return 0 }

func newFakeScope() plugin.ToolLayerScope { return &fakeScope{} }

func TestScopeIDsFor(t *testing.T) {
	got, err := scopeIDsFor(newFakeScope, []map[string]interface{}{
		{"key": "a", "name": "A"},
		{"Key": "b"},
		{"name": "no key"},
	})
	if err != nil || !reflect.DeepEqual(got, []string{"a", "b", ""}) {
		t.Fatalf("scopeIDsFor() = %q, %v, want a, b and an empty id", got, err)
	}
	if got, err := scopeIDsFor(newFakeScope, nil); err != nil || len(got) != 0 {
		t.Fatalf("scopeIDsFor(nil) = %q, %v, want none", got, err)
	}
	if _, err := scopeIDsFor(newFakeScope, []map[string]interface{}{{"key": []string{"x"}}}); err == nil {
		t.Fatal("scopeIDsFor() with a list as the key: error = nil, want a decode error")
	}
}

// fakeSource is a data source whose scope is a fakeScope.
type fakeSource struct{}

func (fakeSource) Description() string          { return "" }
func (fakeSource) RootPkgPath() string          { return "" }
func (fakeSource) Name() string                 { return "fake_source" }
func (fakeSource) Connection() dal.Tabler       { return nil }
func (fakeSource) ScopeConfig() dal.Tabler      { return nil }
func (fakeSource) Scope() plugin.ToolLayerScope { return newFakeScope() }

// TestPluginEndpointRefusesScopesItCannotRead checks a PUT to a plugin that is not a data source: its scopes can't be
// checked, so an Editor is refused and an admin is not.
func TestPluginEndpointRefusesScopesItCannotRead(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for role, want := range map[string]int{access.RoleEditor: http.StatusBadRequest, access.RoleCustomerAdmin: http.StatusOK} {
		t.Run(role, func(t *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role, Email: "person@example.com"})
				c.Next()
			})
			ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, "no_source", map[string]map[string]plugin.ApiResourceHandler{
				"connections/:connectionId/scopes": {http.MethodPut: ok},
			})

			request := httptest.NewRequest(http.MethodPut, "/plugins/no_source/connections/1/scopes", strings.NewReader(`{"data":[{"key":"a"}]}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), want)
			}
		})
	}
}

// fakeRemotePlugin is a data source whose scope is built at run time, as a python plugin's is.
type fakeRemotePlugin struct{ scope models.DynamicTabler }

func (fakeRemotePlugin) Description() string     { return "" }
func (fakeRemotePlugin) RootPkgPath() string     { return "" }
func (fakeRemotePlugin) Name() string            { return "fake_remote" }
func (fakeRemotePlugin) Connection() dal.Tabler  { return nil }
func (fakeRemotePlugin) ScopeConfig() dal.Tabler { return nil }
func (p fakeRemotePlugin) Scope() plugin.ToolLayerScope {
	return remotemodels.NewDynamicScopeModel(p.scope)
}

// TestPluginEndpointChecksTheScopesOfAPythonPlugin checks the scope check on a PUT to a python plugin.
func TestPluginEndpointChecksTheScopesOfAPythonPlugin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tabler, loadErr := remotemodels.LoadTableModel("_tool_fake_remote_scopes", map[string]interface{}{
		"properties": map[string]interface{}{"url": map[string]interface{}{"type": "string"}},
	}, remotemodels.ScopeModel{})
	if loadErr != nil {
		t.Fatalf("LoadTableModel() error = %v", loadErr)
	}
	if err := plugin.RegisterPlugin("fake_remote", fakeRemotePlugin{scope: tabler}); err != nil {
		t.Fatalf("RegisterPlugin() error = %v", err)
	}
	cases := []struct {
		id   string
		want int
	}{
		{id: "own", want: http.StatusOK},
		{id: "shared", want: http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			guard, err := projectguard.New(access.Default(), reachOnly{"Mine": true}, scopesUsedBy{})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			router := gin.New()
			router.Use(asEditor())
			ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, guard, nil, nil, "fake_remote", map[string]map[string]plugin.ApiResourceHandler{
				"connections/:connectionId/scopes": {http.MethodPut: ok},
			})

			request := httptest.NewRequest(http.MethodPut, "/plugins/fake_remote/connections/1/scopes",
				strings.NewReader(`{"data":[{"id":"`+tc.id+`","name":"n","url":"https://x"}]}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != tc.want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), tc.want)
			}
		})
	}
}

func TestScopeParamOf(t *testing.T) {
	cases := []struct {
		resourcePath string
		want         string
		ok           bool
	}{
		{"connections/:connectionId/scopes/:scopeId", "scopeId", true},
		{"connections/:connectionId/scopes/*scopeId", "scopeId", true},
		{"connections/:connectionId/scopes/:boardId", "boardId", true},
		{"connections/:connectionId/scopes/:scopeId/latest-sync-state", "", false},
		{"connections/:connectionId/scopes", "", false},
		{"connections/:connectionId", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.resourcePath, func(t *testing.T) {
			if got, ok := scopeParamOf(tc.resourcePath); got != tc.want || ok != tc.ok {
				t.Fatalf("scopeParamOf() = %q, %v, want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// scopesUsedBy reports that scope "shared" is used by Mine and Theirs, and scope "own" by Mine.
type scopesUsedBy struct{ noOwners }

func (scopesUsedBy) ScopeProjects(_ string, _ uint64, ids []string) ([]string, errors.Error) {
	var names []string
	for _, id := range ids {
		switch id {
		case "shared":
			names = append(names, "Mine", "Theirs")
		case "own":
			names = append(names, "Mine")
		}
	}
	return names, nil
}

// getScope answers like a GET scope route: it finds "0123" as "123", as the database would, and "0shared" as "shared".
func getScope(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	switch id := strings.TrimPrefix(input.Params["scopeId"], "0"); id {
	case "fresh":
		return nil, errors.NotFound.New("scope not found")
	case "broken":
		return nil, errors.Default.New("db")
	default:
		return &plugin.ApiResourceOutput{Body: &struct{ Scope fakeScope }{Scope: fakeScope{Key: id}}}, nil
	}
}

// TestPluginEndpointFindsAWildcardScope checks the spellings of a scope id that has slashes in it.
func TestPluginEndpointFindsAWildcardScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, target := range []string{"org/shared", "/org/shared", "%2Forg%2Fshared"} {
		t.Run(target, func(t *testing.T) {
			guard, err := projectguard.New(access.Default(), reachOnly{"Mine": true}, scopesUsedBy{})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			router := gin.New()
			router.Use(asEditor())
			ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			// the stored scope's id is "shared" once the folder and the leading slashes are gone
			get := func(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				// like the jenkins handler, which trims every leading slash
				if strings.TrimLeft(input.Params["scopeId"], "/") != "org/shared" {
					return nil, errors.NotFound.New("scope not found")
				}
				return &plugin.ApiResourceOutput{Body: map[string]interface{}{"id": "shared"}}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, guard, nil, nil, "jenkins", map[string]map[string]plugin.ApiResourceHandler{
				"connections/:connectionId/scopes/*scopeId": {http.MethodGet: get, http.MethodPatch: ok},
			})

			request := httptest.NewRequest(http.MethodPatch, "/plugins/jenkins/connections/1/scopes/"+target, strings.NewReader(`{}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d body=%s, want 403", response.Code, response.Body.String())
			}
		})
	}
}

func TestScopeIDOf(t *testing.T) {
	cases := []struct {
		name string
		body interface{}
		want string
		ok   bool
	}{
		{name: "a scope detail", body: &struct{ Scope fakeScope }{Scope: fakeScope{Key: "123"}}, want: "123", ok: true},
		{name: "a python scope", body: map[string]interface{}{"id": "p1"}, want: "p1", ok: true},
		{name: "a map without an id", body: map[string]interface{}{"name": "x"}},
		{name: "sync states", body: []interface{}{}},
		{name: "no body"},
		{name: "a struct without a scope", body: &struct{ Name string }{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := scopeIDOf(tc.body); got != tc.want || ok != tc.ok {
				t.Fatalf("scopeIDOf() = %q, %v, want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// TestPluginEndpointChecksTheProjectsOfAPatchedScope checks the wiring of the scope check on the PATCH route.
func TestPluginEndpointChecksTheProjectsOfAPatchedScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name   string
		role   string
		target string
		want   int
	}{
		{name: "editor patches a scope only their project uses", role: access.RoleEditor, target: "/plugins/github/connections/1/scopes/own", want: http.StatusOK},
		{name: "editor patches a new scope", role: access.RoleEditor, target: "/plugins/github/connections/1/scopes/fresh", want: http.StatusOK},
		{name: "editor patches a shared scope", role: access.RoleEditor, target: "/plugins/github/connections/1/scopes/shared", want: http.StatusForbidden},
		{name: "admin patches a shared scope", role: access.RoleCustomerAdmin, target: "/plugins/github/connections/1/scopes/shared", want: http.StatusOK},
		{name: "editor patches a shared scope by another spelling of its id", role: access.RoleEditor, target: "/plugins/github/connections/1/scopes/0shared", want: http.StatusForbidden},
		{name: "the scope cannot be read", role: access.RoleEditor, target: "/plugins/github/connections/1/scopes/broken", want: http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			guard, err := projectguard.New(access.Default(), reachOnly{"Mine": true}, scopesUsedBy{})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			router := gin.New()
			role := tc.role
			router.Use(func(c *gin.Context) {
				access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role, Email: "person@example.com"})
				c.Next()
			})
			ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, guard, nil, nil, "github", map[string]map[string]plugin.ApiResourceHandler{
				"connections/:connectionId/scopes/:scopeId": {http.MethodGet: getScope, http.MethodPatch: ok},
			})

			request := httptest.NewRequest(http.MethodPatch, tc.target, strings.NewReader(`{}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != tc.want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), tc.want)
			}
		})
	}
}

// TestWebhookPushByAPIKeyStaysOpen checks that CI keeps pushing to a webhook by connection id with its API key.
func TestWebhookPushByAPIKeyStaysOpen(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = shared.SetRestAuthUser(c.Request, &common.User{Name: "key"})
		c.Next()
	})
	ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
		return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
	}
	basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
	registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, "webhook", map[string]map[string]plugin.ApiResourceHandler{
		"connections/:connectionId/deployments": {http.MethodPost: ok},
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/plugins/webhook/connections/1/deployments", strings.NewReader(`{}`)))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s, want 200", response.Code, response.Body.String())
	}
}

// TestPluginEndpointReadsAPythonScopeAsItsPatchDoes checks a scope id that starts with a slash. The python handlers strip
// one leading slash, so the guard must look up the same id as the PATCH handler writes.
func TestPluginEndpointReadsAPythonScopeAsItsPatchDoes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	guard, err := projectguard.New(access.Default(), reachOnly{"Mine": true}, scopesUsedBy{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	router := gin.New()
	router.Use(asEditor())
	get := func(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
		if strings.TrimPrefix(input.Params["scopeId"], "/") != "/odd" {
			return nil, errors.NotFound.New("scope not found")
		}
		return &plugin.ApiResourceOutput{Body: map[string]interface{}{"id": "shared"}}, nil
	}
	patched := false
	patch := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
		patched = true
		return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
	}
	basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
	registerPluginEndpoints(router, basicRes, guard, nil, nil, "azuredevops", map[string]map[string]plugin.ApiResourceHandler{
		"connections/:connectionId/scopes/*scopeId": {http.MethodGet: get, http.MethodPatch: patch},
	})

	request := httptest.NewRequest(http.MethodPatch, "/plugins/azuredevops/connections/1/scopes//odd", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden || patched {
		t.Fatalf("status = %d patched=%v body=%s, want 403 and no patch", response.Code, patched, response.Body.String())
	}
}
