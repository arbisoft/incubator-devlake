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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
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
	"github.com/apache/incubator-devlake/server/api/projectguard"
	"github.com/apache/incubator-devlake/server/api/shared"
)

func mineOnly(name string) bool { return name == "Mine" }

// filtered runs a filter over a JSON document and returns the result as compact JSON.
func filtered(t *testing.T, filter projectFilter, document string) string {
	t.Helper()
	// the filter receives what a handler returns, so give it a raw message that applyProjectFilter marshals as it is
	body := json.RawMessage(document)
	if !json.Valid(body) {
		t.Fatalf("test document is not JSON: %s", document)
	}
	got, err := applyProjectFilter(body, filter, mineOnly)
	if err != nil {
		t.Fatalf("applyProjectFilter() error = %v", err)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return string(raw)
}

func TestKeepScopeBlueprints(t *testing.T) {
	testCases := []struct {
		name     string
		document string
		want     string
	}{
		{
			name:     "scope list keeps the blueprints of reached projects in every scope",
			document: `{"scopes":[{"scope":{"id":"1"},"blueprints":[{"projectName":"Mine"},{"projectName":"Theirs"}]},{"scope":{"id":"2"},"blueprints":[{"projectName":"Theirs"}]}],"count":2}`,
			want:     `{"count":2,"scopes":[{"blueprints":[{"projectName":"Mine"}],"scope":{"id":"1"}},{"blueprints":[],"scope":{"id":"2"}}]}`,
		},
		{
			name:     "a single scope keeps the blueprints of reached projects",
			document: `{"scope":{"id":"1"},"blueprints":[{"projectName":"Theirs"},{"projectName":"Mine"}]}`,
			want:     `{"blueprints":[{"projectName":"Mine"}],"scope":{"id":"1"}}`,
		},
		{
			name:     "scopes without blueprints stay as they are",
			document: `{"scopes":[{"scope":{"id":"1"}}],"count":1}`,
			want:     `{"count":1,"scopes":[{"scope":{"id":"1"}}]}`,
		},
		{
			name:     "a blueprint with no project name is dropped",
			document: `{"scope":{"id":"1"},"blueprints":[{"name":"x"},{"projectName":""}]}`,
			want:     `{"blueprints":[],"scope":{"id":"1"}}`,
		},
		{
			name:     "large ids keep their digits",
			document: `{"scope":{"id":"1","connectionId":9007199254740993},"blueprints":[]}`,
			want:     `{"blueprints":[],"scope":{"connectionId":9007199254740993,"id":"1"}}`,
		},
		{name: "an unexpected shape shows nothing", document: `["Theirs"]`, want: `null`},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := filtered(t, keepScopeBlueprints, testCase.document); got != testCase.want {
				t.Fatalf("got %s, want %s", got, testCase.want)
			}
		})
	}
}

func TestKeepScopeConfigProjects(t *testing.T) {
	testCases := []struct {
		name     string
		document string
		want     string
	}{
		{
			name:     "keeps the reached projects and recounts",
			document: `{"projects":[{"name":"Theirs","blueprintId":1},{"name":"Mine","blueprintId":2}],"count":2}`,
			want:     `{"count":1,"otherProjects":1,"projects":[{"blueprintId":2,"name":"Mine"}],"withoutProject":false}`,
		},
		{
			name:     "no reached project leaves an empty list",
			document: `{"projects":[{"name":"Theirs"}],"count":1}`,
			want:     `{"count":0,"otherProjects":1,"projects":[],"withoutProject":false}`,
		},
		{
			name:     "a blueprint with no project is not another project",
			document: `{"projects":[{"name":""},{"name":"Theirs"},{"name":"Mine"}],"count":3}`,
			want:     `{"count":1,"otherProjects":1,"projects":[{"name":"Mine"}],"withoutProject":true}`,
		},
		{name: "only a blueprint with no project", document: `{"projects":[{"name":""}],"count":1}`, want: `{"count":0,"otherProjects":0,"projects":[],"withoutProject":true}`},
		{name: "a blueprint with no project and a hidden project", document: `{"projects":[{"name":""},{"name":"Theirs"}],"count":2}`, want: `{"count":0,"otherProjects":1,"projects":[],"withoutProject":true}`},
		{name: "a missing list is an empty list", document: `{"count":3}`, want: `{"count":0,"otherProjects":0,"projects":[],"withoutProject":false}`},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := filtered(t, keepScopeConfigProjects, testCase.document); got != testCase.want {
				t.Fatalf("got %s, want %s", got, testCase.want)
			}
		})
	}
}

// TestPluginEndpointLeavesTheSyncStateOfAWildcardScope checks that the one route that reads a scope and its sync
// states filters only the scope.
func TestPluginEndpointLeavesTheSyncStateOfAWildcardScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		target string
		want   string
	}{
		{target: "org/repo/latest-sync-state", want: `[{"rawDataTable":"x"}]`},
		// a scope that is named so is a scope: its answer is filtered, and this one is not a scope's
		{target: "latest-sync-state", want: `"data":null`},
	}
	for _, tc := range cases {
		t.Run(tc.target, func(t *testing.T) {
			router := gin.New()
			router.Use(asEditor())
			states := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Body: []map[string]interface{}{{"rawDataTable": "x"}}, Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, "jenkins", map[string]map[string]plugin.ApiResourceHandler{
				"connections/:connectionId/scopes/*scopeId": {http.MethodGet: states},
			})

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/plugins/jenkins/connections/1/scopes/"+tc.target, nil))

			if got := response.Body.String(); response.Code != http.StatusOK || !strings.Contains(got, tc.want) {
				t.Fatalf("status = %d body=%s, want 200 %s", response.Code, got, tc.want)
			}
		})
	}
}

func TestKeepOtelConnectionProjects(t *testing.T) {
	testCases := []struct {
		name     string
		document string
		want     string
	}{
		{
			name:     "cuts the projects to the reached ones",
			document: `[{"connection":{"id":1},"projects":[{"name":"Mine"},{"name":"Theirs"}]}]`,
			want:     `[{"connection":{"id":1},"otherProjects":1,"projects":[{"name":"Mine"}]}]`,
		},
		{
			name:     "counts the hidden projects without naming them",
			document: `[{"connection":{"id":1},"projects":[{"name":"Theirs"},{"name":"Mine"},{"name":"Also theirs"}]}]`,
			want:     `[{"connection":{"id":1},"otherProjects":2,"projects":[{"name":"Mine"}]}]`,
		},
		{
			name:     "leaves out a connection with no reached project",
			document: `[{"connection":{"id":1},"projects":[{"name":"Theirs"}]},{"connection":{"id":2},"projects":[]},{"connection":{"id":3},"projects":[{"name":"Mine"}]}]`,
			want:     `[{"connection":{"id":3},"otherProjects":0,"projects":[{"name":"Mine"}]}]`,
		},
		{name: "an empty list stays empty", document: `[]`, want: `[]`},
		{name: "an unexpected shape shows nothing", document: `{"connections":[]}`, want: `null`},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := filtered(t, keepOtelConnectionProjects, testCase.document); got != testCase.want {
				t.Fatalf("got %s, want %s", got, testCase.want)
			}
		})
	}
}

func TestProjectFilterFor(t *testing.T) {
	testCases := []struct {
		name         string
		method       string
		fullPath     string
		resourcePath string
		want         bool
	}{
		{"scope list", http.MethodGet, "/plugins/github/connections/:connectionId/scopes", "connections/:connectionId/scopes", true},
		{"one scope", http.MethodGet, "/plugins/github/connections/:connectionId/scopes/:scopeId", "connections/:connectionId/scopes/:scopeId", true},
		{"one scope by wildcard", http.MethodGet, "/plugins/x/connections/:connectionId/scopes/*scopeId", "connections/:connectionId/scopes/*scopeId", true},
		{"scope sync state", http.MethodGet, "/plugins/github/connections/:connectionId/scopes/:scopeId/latest-sync-state", "connections/:connectionId/scopes/:scopeId/latest-sync-state", false},
		{"scope config projects", http.MethodGet, "/plugins/github/scope-config/:scopeConfigId/projects", "scope-config/:scopeConfigId/projects", true},
		{"python scope config projects", http.MethodGet, "/plugins/azuredevops/scope-config/:id/projects", "scope-config/:id/projects", true},
		{"otel connections", http.MethodGet, "/plugins/claude_otel/connections", "connections", true},
		{"otel connections of a project", http.MethodGet, "/plugins/claude_otel/projects/:projectName/connections", "projects/:projectName/connections", true},
		{"another plugin's connections", http.MethodGet, "/plugins/github/connections", "connections", false},
		{"scope list put", http.MethodPut, "/plugins/github/connections/:connectionId/scopes", "connections/:connectionId/scopes", false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := projectFilterFor(testCase.method, testCase.fullPath, testCase.resourcePath) != nil; got != testCase.want {
				t.Fatalf("projectFilterFor() has filter = %t, want %t", got, testCase.want)
			}
		})
	}
}

// failingOwners can't read the owners of a plugin's connections.
type failingOwners struct{ noOwners }

func (failingOwners) ConnectionOwners(string) (map[uint64]string, errors.Error) {
	return nil, errors.Default.New("db down")
}

// TestPluginEndpointNamesOwnerProjects checks the owner project that the connection list gives each connection.
func TestPluginEndpointNamesOwnerProjects(t *testing.T) {
	gin.SetMode(gin.TestMode)
	list := []map[string]interface{}{{"id": 1, "rateLimit": json.Number("9007199254740993")}, {"id": 2}}
	testCases := []struct {
		name    string
		role    string
		plugin  string
		body    interface{}
		failing bool
		want    int
		answer  string
	}{
		{name: "an admin sees owned and unowned", role: access.RoleCustomerAdmin, body: list, want: http.StatusOK, answer: `[{"id":1,"ownerProject":"Mine","rateLimit":9007199254740993},{"id":2,"ownerProject":""}]`},
		{name: "an editor's list is filtered, then named", role: access.RoleEditor, body: list, want: http.StatusOK, answer: `[{"id":1,"ownerProject":"Mine","rateLimit":9007199254740993}]`},
		{name: "claude_otel is unchanged", role: access.RoleCustomerAdmin, plugin: "claude_otel", body: []map[string]interface{}{{"id": 1}}, want: http.StatusOK, answer: `[{"id":1}]`},
		{name: "a body that is not a list is unchanged", role: access.RoleCustomerAdmin, body: map[string]interface{}{"id": 1}, want: http.StatusOK, answer: `{"id":1}`},
		{name: "a lookup error gives no list", role: access.RoleCustomerAdmin, body: list, failing: true, want: http.StatusInternalServerError},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var reach interface {
				CanAccessProject(*access.Principal, string) (bool, errors.Error)
				AllowedProjects(*access.Principal) ([]string, bool, errors.Error)
			} = reachOnly{"Mine": true}
			if testCase.role == access.RoleCustomerAdmin {
				reach = everyProject{}
			}
			guard, err := projectguard.New(access.Default(), reach, noOwners{})
			if testCase.failing {
				guard, err = projectguard.New(access.Default(), reach, failingOwners{})
			}
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			pluginName := testCase.plugin
			if pluginName == "" {
				pluginName = "github"
			}
			router := gin.New()
			router.Use(func(c *gin.Context) {
				access.SetPrincipal(c, &access.Principal{UserID: 3, Role: testCase.role, Email: "person@example.com"})
				c.Next()
			})
			handler := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Body: testCase.body, Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, guard, nil, nil, pluginName, map[string]map[string]plugin.ApiResourceHandler{
				"connections": {http.MethodGet: handler},
			})

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/plugins/"+pluginName+"/connections", nil))

			if response.Code != testCase.want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), testCase.want)
			}
			if testCase.answer != "" && response.Body.String() != testCase.answer {
				t.Errorf("body = %s, want %s", response.Body.String(), testCase.answer)
			}
			if testCase.failing && strings.Contains(response.Body.String(), `"rateLimit"`) {
				t.Errorf("a failed lookup sent the list: %s", response.Body.String())
			}
		})
	}
}

func TestKeepOwnedDuplicates(t *testing.T) {
	allows := func(id uint64) bool { return id == 1 }
	testCases := []struct {
		name        string
		query       string
		connections []int
		dropped     bool
		wantKept    []int
		wantOthers  int
		wantHidden  bool // the name and URL are removed
	}{
		{name: "an allowed connection", query: "connectionId=1", connections: []int{1}, wantKept: []int{1}},
		{name: "allowed and hidden", query: "connectionId=1", connections: []int{1, 2, 3}, wantKept: []int{1}, wantOthers: 2},
		{name: "only hidden ones, before adding", query: "connectionId=1", connections: []int{2, 3}, wantKept: []int{}, wantOthers: 2, wantHidden: true},
		{name: "no connection asked", connections: []int{1, 2}, wantKept: []int{1}, wantOthers: 1},
		{name: "only hidden ones, none asked", connections: []int{2, 3}, dropped: true},
		{name: "no connection in the group", query: "connectionId=1", dropped: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			connections := []map[string]interface{}{}
			for _, id := range testCase.connections {
				connections = append(connections, map[string]interface{}{"connectionId": id, "connectionName": fmt.Sprintf("name-%d", id)})
			}
			query, err := url.ParseQuery(testCase.query)
			if err != nil {
				t.Fatal(err)
			}

			got, err := applyConnectionFilter(map[string]interface{}{"duplicates": []interface{}{map[string]interface{}{
				"fullName": "o/r", "htmlUrl": "https://x/o/r", "githubId": 9, "connections": connections,
			}}}, query, keepOwnedDuplicates, allows)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var answer struct {
				Duplicates []struct {
					FullName         string `json:"fullName"`
					HTMLURL          string `json:"htmlUrl"`
					OtherConnections int    `json:"otherConnections"`
					Connections      []struct {
						ConnectionID int `json:"connectionId"`
					} `json:"connections"`
				} `json:"duplicates"`
			}
			if err := json.Unmarshal(raw, &answer); err != nil {
				t.Fatal(err)
			}

			if testCase.dropped {
				if len(answer.Duplicates) != 0 {
					t.Fatalf("got %s, want the group dropped", raw)
				}
				return
			}
			if len(answer.Duplicates) != 1 {
				t.Fatalf("got %s, want one group", raw)
			}
			group := answer.Duplicates[0]
			kept := []int{}
			for _, connection := range group.Connections {
				kept = append(kept, connection.ConnectionID)
			}
			if !reflect.DeepEqual(kept, testCase.wantKept) || group.OtherConnections != testCase.wantOthers {
				t.Errorf("got %s, want connections %v and %d others", raw, testCase.wantKept, testCase.wantOthers)
			}
			if testCase.wantHidden {
				if group.FullName != "" || group.HTMLURL != "" || strings.Contains(string(raw), "o/r") || strings.Contains(string(raw), "name-") {
					t.Errorf("got %s, want no name, URL or connection name", raw)
				}
			} else if group.FullName != "o/r" || group.HTMLURL != "https://x/o/r" {
				t.Errorf("got %s, want the name and URL", raw)
			}
		})
	}
}

// TestPluginEndpointHidesTheOwnersFields checks that only the owner project, admins and API keys read the proxy of a
// connection and the record of a webhook's API key.
func TestPluginEndpointHidesTheOwnersFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	connection := func() map[string]interface{} {
		return map[string]interface{}{"id": 1, "name": "c", "proxy": "http://user:secret@proxy:8080", "apiKey": map[string]interface{}{"creatorEmail": "admin@example.com"}}
	}
	testCases := []struct {
		name   string
		role   string
		apiKey bool
		owned  bool
		hidden bool
	}{
		{name: "an editor of a project that shares it", role: access.RoleEditor, hidden: true},
		{name: "a viewer of a project that shares it", role: access.RoleViewer, hidden: true},
		{name: "an editor of the owner", role: access.RoleEditor, owned: true},
		{name: "an admin", role: access.RoleCustomerAdmin},
		{name: "an API key", role: access.RoleViewer, apiKey: true},
	}
	for _, testCase := range testCases {
		for resource, target := range map[string]string{"connections": "connections", "connections/:connectionId": "connections/1"} {
			t.Run(testCase.name+" "+target, func(t *testing.T) {
				var reach interface {
					CanAccessProject(*access.Principal, string) (bool, errors.Error)
					AllowedProjects(*access.Principal) ([]string, bool, errors.Error)
				} = reachOnly{"Mine": true}
				if testCase.role == access.RoleCustomerAdmin {
					reach = everyProject{}
				}
				guard, err := projectguard.New(access.Default(), reach, sharedConnection{})
				if testCase.owned {
					guard, err = projectguard.New(access.Default(), reach, noOwners{})
				}
				if err != nil {
					t.Fatalf("New() error = %v", err)
				}
				router := gin.New()
				router.Use(func(c *gin.Context) {
					if testCase.apiKey {
						c.Request = shared.SetRestAuthUser(c.Request, &common.User{Name: "key"})
					} else {
						access.SetPrincipal(c, &access.Principal{UserID: 3, Role: testCase.role, Email: "person@example.com"})
					}
					c.Next()
				})
				handler := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
					if resource == "connections" {
						return &plugin.ApiResourceOutput{Body: []map[string]interface{}{connection()}}, nil
					}
					return &plugin.ApiResourceOutput{Body: connection()}, nil
				}
				basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
				registerPluginEndpoints(router, basicRes, guard, nil, nil, "webhook", map[string]map[string]plugin.ApiResourceHandler{
					resource: {http.MethodGet: handler},
				})

				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/plugins/webhook/"+target, nil))

				body := response.Body.String()
				if response.Code != http.StatusOK || !strings.Contains(body, `"name":"c"`) {
					t.Fatalf("status = %d body=%s, want the connection", response.Code, body)
				}
				for _, secret := range []string{"secret", "admin@example.com", `"apiKey"`} {
					if strings.Contains(body, secret) == testCase.hidden {
						t.Errorf("body = %s, want %s hidden = %v", body, secret, testCase.hidden)
					}
				}
			})
		}
	}
}
