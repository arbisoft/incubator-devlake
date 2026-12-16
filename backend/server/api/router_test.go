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
	"bytes"
	"encoding/json"
	goerrors "errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/apache/incubator-devlake/core/config"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	contextimpl "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/impls/logruslog"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/connectionowner"
	"github.com/apache/incubator-devlake/server/api/projectguard"
	"github.com/apache/incubator-devlake/server/api/shared"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	rpccode "google.golang.org/genproto/googleapis/rpc/code"
	rpcstatus "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/protobuf/proto"
)

// TestMain gives every test in this package a deterministic, single access.Init call.
// access.Init is guarded by a package-level sync.Once, so whichever test called it first
// would otherwise decide access.Default()'s configuration for the rest of the binary,
// with later tests' t.Setenv restoring the environment variable but not that already-set
// state. Doing it once, here, makes the ordering explicit instead of convention-dependent.
func TestMain(m *testing.M) {
	access.Init(contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil))
	// a PUT of scopes needs the scope type of the plugin
	if err := plugin.RegisterPlugin("github", fakeSource{}); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// reachOnly lets Editors and Viewers reach only the projects in it.
type reachOnly map[string]bool

func (r reachOnly) CanAccessProject(_ *access.Principal, name string) (bool, errors.Error) {
	return r[name], nil
}

func (r reachOnly) AllowedProjects(*access.Principal) ([]string, bool, errors.Error) {
	names := make([]string, 0, len(r))
	for name := range r {
		names = append(names, name)
	}
	return names, false, nil
}

// noOwners finds no project for any blueprint, pipeline or task. Every connection is owned by "Mine".
type noOwners struct{}

func (noOwners) StoredProjectName(name string) (string, errors.Error) { return name, nil }
func (noOwners) BlueprintProject(uint64) (string, errors.Error)       { return "", nil }
func (noOwners) PipelineProject(uint64) (string, errors.Error)        { return "", nil }
func (noOwners) TaskProject(uint64) (string, errors.Error)            { return "", nil }
func (noOwners) BlueprintConnections(uint64) ([]projectguard.Connection, errors.Error) {
	return nil, nil
}
func (noOwners) BlueprintScopes(uint64) ([]projectguard.BlueprintScope, errors.Error) {
	return nil, nil
}
func (noOwners) BlueprintPlans(uint64) (*projectguard.BlueprintPlans, errors.Error) { return nil, nil }
func (noOwners) ConnectionProjects(string, uint64) ([]string, errors.Error)         { return nil, nil }
func (noOwners) UsedConnections(string, []string) ([]uint64, errors.Error)          { return nil, nil }
func (noOwners) PlanProjects(string, uint64) ([]string, errors.Error)               { return nil, nil }
func (noOwners) ScopeProjects(string, uint64, []string) ([]string, errors.Error)    { return nil, nil }
func (noOwners) ConnectionOwner(string, uint64) (string, errors.Error)              { return "Mine", nil }
func (noOwners) OwnedConnections(string, []string) ([]uint64, errors.Error)         { return []uint64{1}, nil }
func (noOwners) ConnectionOwners(string) (map[uint64]string, errors.Error) {
	return map[uint64]string{1: "Mine"}, nil
}

// testRoles builds the guard over the package's access service. Editors and Viewers reach only the project "Mine".
func testRoles(t *testing.T) *projectguard.Guard {
	t.Helper()
	guard, err := projectguard.New(access.Default(), reachOnly{"Mine": true}, noOwners{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return guard
}

// asEditor signs the request in as an Editor, who may call every plugin route except the ones that delete.
func asEditor() gin.HandlerFunc {
	return func(c *gin.Context) {
		access.SetPrincipal(c, &access.Principal{UserID: 2, Role: access.RoleEditor, Email: "editor@example.com"})
		c.Next()
	}
}

// TestPluginEndpointPassesProtobufRequestBodyThrough guards the OTLP ingest contract: a
// protobuf body must reach the plugin handler unread instead of failing JSON binding.
func TestPluginEndpointPassesProtobufRequestBodyThrough(t *testing.T) {
	gin.SetMode(gin.TestMode)
	payload := []byte{0x0a, 0x02, 0x08, 0x01}
	var received []byte
	handler := func(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
		if input.Request == nil {
			return nil, errors.BadInput.New("request body was not passed through")
		}
		body, err := io.ReadAll(input.Request.Body)
		if err != nil {
			return nil, errors.Convert(err)
		}
		received = body
		return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
	}
	// no session: the OTLP ingest path is public, so the role check must not stand in front of it
	router := gin.New()
	basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
	registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, "claude_otel", map[string]map[string]plugin.ApiResourceHandler{
		"otlp/v1/metrics": {http.MethodPost: handler},
	})

	request := httptest.NewRequest(http.MethodPost, "/plugins/claude_otel/otlp/v1/metrics", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/x-protobuf")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK || !bytes.Equal(received, payload) {
		t.Fatalf("status=%d body=%s received=%x, want 200 and %x", response.Code, response.Body.String(), received, payload)
	}
}

func TestOtlpMigrationUnavailableUsesProtobufStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)

	outputOtlpMigrationUnavailable(context, "database migration is in progress")

	status := &rpcstatus.Status{}
	if err := proto.Unmarshal(response.Body.Bytes(), status); err != nil {
		t.Fatalf("proto.Unmarshal() error = %v", err)
	}
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Content-Type") != "application/x-protobuf" || status.Code != int32(rpccode.Code_UNAVAILABLE) {
		t.Fatalf("response=%d/%q/%#v, want 503 protobuf UNAVAILABLE", response.Code, response.Header().Get("Content-Type"), status)
	}
}

// TestPluginEndpointComputesIsCustomerAdminFromAccessPrincipal guards handlePluginCall's
// role check (router.go), the part of the customer-administrator boundary that the
// handler-level tests in each plugin cannot see: only this wiring decides which
// principal reaches input.IsCustomerAdmin in the first place.
func TestPluginEndpointComputesIsCustomerAdminFromAccessPrincipal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// TestMain, above, initializes access.Default() once for the whole package; this
	// guard fails loudly if that premise is ever broken, instead of silently asserting
	// nothing below.
	if access.Default() == nil {
		t.Fatal("access.Default() = nil; want TestMain to have initialized it")
	}
	basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)

	testCases := []struct {
		name      string
		principal *access.Principal
		want      bool
	}{
		{name: "no principal is not customer admin", principal: nil, want: false},
		{name: "editor is not customer admin", principal: &access.Principal{Role: access.RoleEditor}, want: false},
		{name: "viewer is not customer admin", principal: &access.Principal{Role: access.RoleViewer}, want: false},
		{name: "customer admin is customer admin", principal: &access.Principal{Role: access.RoleCustomerAdmin}, want: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var handlerCalled bool
			var gotIsCustomerAdmin bool
			handler := func(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				handlerCalled = true
				gotIsCustomerAdmin = input.IsCustomerAdmin
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}

			router := gin.New()
			if testCase.principal != nil {
				principal := testCase.principal
				router.Use(func(c *gin.Context) {
					access.SetPrincipal(c, principal)
					c.Next()
				})
			}
			registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, "claude_otel", map[string]map[string]plugin.ApiResourceHandler{
				"probe": {http.MethodGet: handler},
			})

			request := httptest.NewRequest(http.MethodGet, "/plugins/claude_otel/probe", nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if !handlerCalled {
				t.Fatalf("handler was not reached, status=%d body=%s", response.Code, response.Body.String())
			}
			if gotIsCustomerAdmin != testCase.want {
				t.Fatalf("IsCustomerAdmin = %t, want %t", gotIsCustomerAdmin, testCase.want)
			}
		})
	}
}

// TestPluginEndpointErrorBodyIsClientSafe guards the error contract every plugin
// endpoint shares: the status comes from the error's classification, the message is
// the top-level one without the errors package's " (409)" suffix, and neither the
// wrap chain nor the helpers' err.Error() rendering reaches the client.
func TestPluginEndpointErrorBodyIsClientSafe(t *testing.T) {
	gin.SetMode(gin.TestMode)
	validationErr := validator.New().Struct(struct {
		Endpoint string `validate:"required"`
	}{})
	conflict := errors.Conflict.New("Cannot delete the connection because it is referenced by blueprints")
	testCases := []struct {
		name        string
		handler     plugin.ApiResourceHandler
		body        string
		wantStatus  int
		wantMessage string
		wantData    bool
	}{
		{
			name: "helper-built conflict body keeps its data",
			handler: func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Body: &shared.ApiBody{
					Message: conflict.Error(),
					Data:    []string{"blueprint-1"},
				}, Status: http.StatusConflict}, conflict
			},
			wantStatus:  http.StatusConflict,
			wantMessage: "Cannot delete the connection because it is referenced by blueprints",
			wantData:    true,
		},
		{
			name: "wrap chain is not exposed",
			handler: func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return nil, errors.Default.Wrap(errors.NotFound.New("record not found"), "connection not found")
			},
			wantStatus:  http.StatusNotFound,
			wantMessage: "connection not found",
		},
		{
			name: "untyped validation error is a bad request",
			handler: func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return nil, errors.Convert(validationErr)
			},
			wantStatus:  http.StatusBadRequest,
			wantMessage: "Endpoint is required",
		},
		{
			name: "internal error text is not exposed",
			handler: func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return nil, errors.Convert(goerrors.New("Error 1146: Table 'lake.x' doesn't exist"))
			},
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "an unexpected error occurred",
		},
		{
			name: "malformed JSON body is a bad request",
			handler: func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return nil, nil
			},
			body:        "{",
			wantStatus:  http.StatusBadRequest,
			wantMessage: shared.BadRequestBody,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			router := gin.New()
			router.Use(asEditor())
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, "github", map[string]map[string]plugin.ApiResourceHandler{
				"probe": {http.MethodPost: testCase.handler},
			})
			request := httptest.NewRequest(http.MethodPost, "/plugins/github/probe", strings.NewReader(testCase.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("body %q is not JSON: %v", response.Body.String(), err)
			}
			if response.Code != testCase.wantStatus || body["message"] != testCase.wantMessage || body["causes"] != nil ||
				(body["data"] != nil) != testCase.wantData {
				t.Fatalf("status=%d body=%s, want %d with message %q, no causes, data=%t",
					response.Code, response.Body.String(), testCase.wantStatus, testCase.wantMessage, testCase.wantData)
			}
		})
	}
}

// TestPluginEndpointRoleGate guards the one place that keeps the ~30 plugins' routes read-only for Viewers and
// delete-free for Editors.
func TestPluginEndpointRoleGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testCases := []struct {
		name      string
		role      string
		viaAPIKey bool
		method    string
		want      int
	}{
		{name: "viewer reads", role: access.RoleViewer, method: http.MethodGet, want: http.StatusOK},
		{name: "viewer cannot create", role: access.RoleViewer, method: http.MethodPost, want: http.StatusForbidden},
		{name: "viewer cannot edit", role: access.RoleViewer, method: http.MethodPatch, want: http.StatusForbidden},
		{name: "viewer cannot replace", role: access.RoleViewer, method: http.MethodPut, want: http.StatusForbidden},
		{name: "viewer cannot delete", role: access.RoleViewer, method: http.MethodDelete, want: http.StatusForbidden},
		{name: "editor reads", role: access.RoleEditor, method: http.MethodGet, want: http.StatusOK},
		{name: "editor creates", role: access.RoleEditor, method: http.MethodPost, want: http.StatusOK},
		{name: "editor edits", role: access.RoleEditor, method: http.MethodPatch, want: http.StatusOK},
		{name: "editor replaces", role: access.RoleEditor, method: http.MethodPut, want: http.StatusOK},
		{name: "editor cannot delete", role: access.RoleEditor, method: http.MethodDelete, want: http.StatusForbidden},
		{name: "admin deletes", role: access.RoleCustomerAdmin, method: http.MethodDelete, want: http.StatusOK},
		{name: "api key deletes as today", viaAPIKey: true, method: http.MethodDelete, want: http.StatusOK},
		{name: "api key creates as today", viaAPIKey: true, method: http.MethodPost, want: http.StatusOK},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			router := gin.New()
			if testCase.viaAPIKey {
				router.Use(func(c *gin.Context) {
					c.Request = shared.SetRestAuthUser(c.Request, &common.User{Name: "key"})
					c.Next()
				})
			} else if testCase.role != "" {
				role := testCase.role
				router.Use(func(c *gin.Context) {
					access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role, Email: "person@example.com"})
					c.Next()
				})
			}
			ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, "github", map[string]map[string]plugin.ApiResourceHandler{
				"connections/:connectionId": {testCase.method: ok},
			})

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(testCase.method, "/plugins/github/connections/1", nil))

			if response.Code != testCase.want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), testCase.want)
			}
		})
	}
}

func TestPluginEndpointWithoutASessionIsRefusedOnWrites(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
	registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, "github", map[string]map[string]plugin.ApiResourceHandler{
		"connections": {http.MethodPost: func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
			t.Error("handler reached without a session")
			return nil, nil
		}},
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/plugins/github/connections", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.Code)
	}
}

func TestPluginEndpointProjectChecks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testCases := []struct {
		name   string
		role   string
		plugin string
		path   string
		method string
		target string
		body   string
		want   int
	}{
		{name: "editor posts to their project", role: access.RoleEditor, plugin: "webhook", path: "projects/:projectName/deployments", method: http.MethodPost, target: "/plugins/webhook/projects/Mine/deployments", want: http.StatusForbidden},
		{name: "editor posts to another project", role: access.RoleEditor, plugin: "webhook", path: "projects/:projectName/deployments", method: http.MethodPost, target: "/plugins/webhook/projects/Theirs/deployments", want: http.StatusForbidden},
		{name: "viewer reads another project", role: access.RoleViewer, plugin: "claude_otel", path: "projects/:projectName/connections", method: http.MethodGet, target: "/plugins/claude_otel/projects/Theirs/connections", want: http.StatusForbidden},
		{name: "viewer reads their project", role: access.RoleViewer, plugin: "claude_otel", path: "projects/:projectName/connections", method: http.MethodGet, target: "/plugins/claude_otel/projects/Mine/connections", want: http.StatusOK},
		{name: "admin posts to any project", role: access.RoleCustomerAdmin, plugin: "webhook", path: "projects/:projectName/deployments", method: http.MethodPost, target: "/plugins/webhook/projects/Theirs/deployments", want: http.StatusOK},
		{name: "editor writes the project mapping", role: access.RoleEditor, plugin: "org", path: "project_mapping.csv", method: http.MethodPut, target: "/plugins/org/project_mapping.csv", want: http.StatusForbidden},
		{name: "viewer reads the project mapping", role: access.RoleViewer, plugin: "org", path: "project_mapping.csv", method: http.MethodGet, target: "/plugins/org/project_mapping.csv", want: http.StatusForbidden},
		{name: "editor writes the users", role: access.RoleEditor, plugin: "org", path: "users.csv", method: http.MethodPut, target: "/plugins/org/users.csv", want: http.StatusForbidden},
		{name: "editor replaces the teams", role: access.RoleEditor, plugin: "org", path: "teams.csv", method: http.MethodPut, target: "/plugins/org/teams.csv", want: http.StatusForbidden},
		{name: "admin replaces the teams", role: access.RoleCustomerAdmin, plugin: "org", path: "teams.csv", method: http.MethodPut, target: "/plugins/org/teams.csv", want: http.StatusOK},
		{name: "viewer lists the users", role: access.RoleViewer, plugin: "org", path: "users.csv", method: http.MethodGet, target: "/plugins/org/users.csv", want: http.StatusForbidden},
		{name: "viewer lists the teams", role: access.RoleViewer, plugin: "org", path: "teams.csv", method: http.MethodGet, target: "/plugins/org/teams.csv", want: http.StatusForbidden},
		{name: "viewer lists the account mapping", role: access.RoleViewer, plugin: "org", path: "user_account_mapping.csv", method: http.MethodGet, target: "/plugins/org/user_account_mapping.csv", want: http.StatusForbidden},
		{name: "viewer lists the OTel replays", role: access.RoleViewer, plugin: "claude_otel", path: "replays", method: http.MethodGet, target: "/plugins/claude_otel/replays", want: http.StatusForbidden},
		{name: "admin lists the OTel replays", role: access.RoleCustomerAdmin, plugin: "claude_otel", path: "replays", method: http.MethodGet, target: "/plugins/claude_otel/replays", want: http.StatusOK},
		{name: "editor pushes a deployment by connection id", role: access.RoleEditor, plugin: "webhook", path: "connections/:connectionId/deployments", method: http.MethodPost, target: "/plugins/webhook/connections/1/deployments", want: http.StatusForbidden},
		{name: "editor pushes a deployment by the short path", role: access.RoleEditor, plugin: "webhook", path: ":connectionId/deployments", method: http.MethodPost, target: "/plugins/webhook/1/deployments", want: http.StatusForbidden},
		{name: "editor pushes a deployment by name", role: access.RoleEditor, plugin: "webhook", path: "connections/by-name/:connectionName/deployments", method: http.MethodPost, target: "/plugins/webhook/connections/by-name/ci/deployments", want: http.StatusForbidden},
		{name: "editor closes an issue by connection id", role: access.RoleEditor, plugin: "webhook", path: "connections/:connectionId/issue/:issueKey/close", method: http.MethodPost, target: "/plugins/webhook/connections/1/issue/A-1/close", want: http.StatusForbidden},
		{name: "admin pushes a deployment by connection id", role: access.RoleCustomerAdmin, plugin: "webhook", path: "connections/:connectionId/deployments", method: http.MethodPost, target: "/plugins/webhook/connections/1/deployments", want: http.StatusOK},
		{name: "admin writes the project mapping", role: access.RoleCustomerAdmin, plugin: "org", path: "project_mapping.csv", method: http.MethodPut, target: "/plugins/org/project_mapping.csv", want: http.StatusOK},
		{name: "editor relinks an OTel connection", role: access.RoleEditor, plugin: "claude_otel", path: "connections/:connectionId/projects", method: http.MethodPut, target: "/plugins/claude_otel/connections/1/projects", want: http.StatusForbidden},
		{name: "editor lists every OTel project", role: access.RoleEditor, plugin: "claude_otel", path: "projects", method: http.MethodGet, target: "/plugins/claude_otel/projects", want: http.StatusForbidden},
		{name: "editor creates an OTel connection for their project", role: access.RoleEditor, plugin: "claude_otel", path: "connections", method: http.MethodPost, target: "/plugins/claude_otel/connections", body: `{"teamName":"t","projectNames":["Mine"]}`, want: http.StatusOK},
		{name: "editor creates an OTel connection for another project", role: access.RoleEditor, plugin: "claude_otel", path: "connections", method: http.MethodPost, target: "/plugins/claude_otel/connections", body: `{"teamName":"t","projectNames":["Mine","Theirs"]}`, want: http.StatusForbidden},
		{name: "editor revokes an OTel connection", role: access.RoleEditor, plugin: "claude_otel", path: "connections/:connectionId/revoke", method: http.MethodPost, target: "/plugins/claude_otel/connections/1/revoke", want: http.StatusForbidden},
		{name: "editor removes an OTel connection", role: access.RoleEditor, plugin: "claude_otel", path: "connections/:connectionId/hide", method: http.MethodPost, target: "/plugins/claude_otel/connections/1/hide", want: http.StatusForbidden},
		{name: "editor rotates an OTel credential", role: access.RoleEditor, plugin: "claude_otel", path: "connections/:connectionId/rotate", method: http.MethodPost, target: "/plugins/claude_otel/connections/1/rotate", want: http.StatusForbidden},
		{name: "editor finalizes an OTel rotation", role: access.RoleEditor, plugin: "claude_otel", path: "connections/:connectionId/finalize-rotation", method: http.MethodPost, target: "/plugins/claude_otel/connections/1/finalize-rotation", want: http.StatusForbidden},
		{name: "editor applies an OTel credential", role: access.RoleEditor, plugin: "claude_otel", path: "connections/:connectionId/apply", method: http.MethodPost, target: "/plugins/claude_otel/connections/1/apply", want: http.StatusForbidden},
		{name: "editor rebinds an OTel organization", role: access.RoleEditor, plugin: "claude_otel", path: "connections/:connectionId/organization", method: http.MethodPatch, target: "/plugins/claude_otel/connections/1/organization", want: http.StatusForbidden},
		{name: "editor requests an OTel replay", role: access.RoleEditor, plugin: "claude_otel", path: "replays", method: http.MethodPost, target: "/plugins/claude_otel/replays", want: http.StatusForbidden},
		{name: "editor cancels an OTel replay", role: access.RoleEditor, plugin: "claude_otel", path: "replays/:replayId/cancel", method: http.MethodPost, target: "/plugins/claude_otel/replays/1/cancel", want: http.StatusForbidden},
		{name: "admin rotates an OTel credential", role: access.RoleCustomerAdmin, plugin: "claude_otel", path: "connections/:connectionId/rotate", method: http.MethodPost, target: "/plugins/claude_otel/connections/1/rotate", want: http.StatusOK},
		{name: "admin revokes an OTel connection", role: access.RoleCustomerAdmin, plugin: "claude_otel", path: "connections/:connectionId/revoke", method: http.MethodPost, target: "/plugins/claude_otel/connections/1/revoke", want: http.StatusOK},
		{name: "admin removes an OTel connection", role: access.RoleCustomerAdmin, plugin: "claude_otel", path: "connections/:connectionId/hide", method: http.MethodPost, target: "/plugins/claude_otel/connections/1/hide", want: http.StatusOK},
		{name: "editor imports a board's issues", role: access.RoleEditor, plugin: "customize", path: "csvfiles/issues.csv", method: http.MethodPost, target: "/plugins/customize/csvfiles/issues.csv", want: http.StatusForbidden},
		{name: "editor imports sprints", role: access.RoleEditor, plugin: "customize", path: "csvfiles/sprints.csv", method: http.MethodPost, target: "/plugins/customize/csvfiles/sprints.csv", want: http.StatusForbidden},
		{name: "editor adds a field to a domain table", role: access.RoleEditor, plugin: "customize", path: ":table/fields", method: http.MethodPost, target: "/plugins/customize/issues/fields", body: `[]`, want: http.StatusForbidden},
		{name: "editor lists a table's fields", role: access.RoleEditor, plugin: "customize", path: ":table/fields", method: http.MethodGet, target: "/plugins/customize/issues/fields", want: http.StatusOK},
		{name: "admin imports a board's issues", role: access.RoleCustomerAdmin, plugin: "customize", path: "csvfiles/issues.csv", method: http.MethodPost, target: "/plugins/customize/csvfiles/issues.csv", want: http.StatusOK},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			router := gin.New()
			role := testCase.role
			router.Use(func(c *gin.Context) {
				access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role, Email: "person@example.com"})
				c.Next()
			})
			ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, testCase.plugin, map[string]map[string]plugin.ApiResourceHandler{
				testCase.path: {testCase.method: ok},
			})

			request := httptest.NewRequest(testCase.method, testCase.target, strings.NewReader(testCase.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != testCase.want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), testCase.want)
			}
		})
	}
}

// ownedBy puts blueprint, pipeline and task 1 in the project "Mine" and every other id in "Theirs".
type ownedBy struct{ noOwners }

func (ownedBy) project(id uint64) string {
	if id == 1 {
		return "Mine"
	}
	return "Theirs"
}
func (o ownedBy) BlueprintProject(id uint64) (string, errors.Error) { return o.project(id), nil }
func (o ownedBy) PipelineProject(id uint64) (string, errors.Error)  { return o.project(id), nil }
func (o ownedBy) TaskProject(id uint64) (string, errors.Error)      { return o.project(id), nil }

// TestCoreRoutesCarryTheirGuards checks that each core route refuses who it must before its handler runs. Only
// refusals are checked: a request the guards let through would reach the real handler and its database.
func TestCoreRoutesCarryTheirGuards(t *testing.T) {
	gin.SetMode(gin.TestMode)
	guard, err := projectguard.New(access.Default(), reachOnly{"Mine": true}, ownedBy{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	cases := []struct {
		role, method, target, body string
	}{
		// an Editor and a Viewer reach nothing of another project
		{access.RoleEditor, http.MethodGet, "/projects/Theirs", ""},
		{access.RoleEditor, http.MethodGet, "/projects/Theirs/check", ""},
		{access.RoleViewer, http.MethodGet, "/blueprints/2", ""},
		{access.RoleEditor, http.MethodGet, "/blueprints/2/pipelines", ""},
		{access.RoleEditor, http.MethodPatch, "/blueprints/2", `{}`},
		{access.RoleEditor, http.MethodPost, "/blueprints/2/trigger", ""},
		{access.RoleEditor, http.MethodPost, "/blueprints", `{"projectName":"Theirs"}`},
		{access.RoleViewer, http.MethodGet, "/pipelines/2", ""},
		{access.RoleEditor, http.MethodGet, "/pipelines/2/tasks", ""},
		{access.RoleEditor, http.MethodGet, "/pipelines/2/subtasks", ""},
		{access.RoleEditor, http.MethodGet, "/pipelines/2/logging.tar.gz", ""},
		{access.RoleEditor, http.MethodPost, "/pipelines/2/rerun", ""},
		{access.RoleEditor, http.MethodDelete, "/pipelines/2", ""},
		{access.RoleEditor, http.MethodPost, "/tasks/2/rerun", ""},
		// a Viewer changes nothing of its own project
		{access.RoleViewer, http.MethodPatch, "/blueprints/1", `{}`},
		{access.RoleViewer, http.MethodPost, "/blueprints/1/trigger", ""},
		{access.RoleViewer, http.MethodPost, "/blueprints", `{"projectName":"Mine"}`},
		{access.RoleViewer, http.MethodPost, "/pipelines/1/rerun", ""},
		{access.RoleViewer, http.MethodDelete, "/pipelines/1", ""},
		{access.RoleViewer, http.MethodPost, "/tasks/1/rerun", ""},
		// some routes are for admins and API keys only, whoever's project they touch
		{access.RoleEditor, http.MethodPost, "/pipelines", `{}`},
		{access.RoleEditor, http.MethodDelete, "/blueprints/1", ""},
		{access.RoleEditor, http.MethodPost, "/projects", `{}`},
		{access.RoleEditor, http.MethodPatch, "/projects/Mine", `{}`},
		{access.RoleEditor, http.MethodDelete, "/projects/Mine", ""},
		{access.RoleEditor, http.MethodPost, "/push/repos", `[]`},
		{access.RoleEditor, http.MethodPut, "/store/onboard", `{}`},
	}
	for _, tc := range cases {
		t.Run(tc.role+" "+tc.method+" "+tc.target, func(t *testing.T) {
			router := gin.New()
			role := tc.role
			// a route that lost its guard reaches its handler, which has no database here: recover, so it fails as
			// one case instead of stopping the test
			router.Use(gin.Recovery(), func(c *gin.Context) {
				access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role, Email: "person@example.com"})
				c.Next()
			})
			registerCoreRoutes(router, guard)
			request := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()

			router.ServeHTTP(response, request)

			if response.Code != http.StatusForbidden {
				t.Errorf("status = %d %s, want 403", response.Code, response.Body.String())
			}
		})
	}
}

// TestPluginEndpointStoredCredentialReads checks that the GET routes which call the source with a connection's
// stored token are closed to Viewers, while plain reads stay open.
func TestPluginEndpointStoredCredentialReads(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testCases := []struct {
		name   string
		plugin string
		path   string
		target string
	}{
		{name: "proxy rest", plugin: "github", path: "connections/:connectionId/proxy/rest/*path", target: "/plugins/github/connections/1/proxy/rest/user/repos"},
		{name: "proxy", plugin: "zentao", path: "connections/:connectionId/proxy/*path", target: "/plugins/zentao/connections/1/proxy/products"},
		{name: "remote scopes", plugin: "github", path: "connections/:connectionId/remote-scopes", target: "/plugins/github/connections/1/remote-scopes"},
		{name: "search remote scopes", plugin: "github", path: "connections/:connectionId/search-remote-scopes", target: "/plugins/github/connections/1/search-remote-scopes"},
		{name: "dev panel commits", plugin: "jira", path: "connections/:connectionId/dev-panel-commits", target: "/plugins/jira/connections/1/dev-panel-commits"},
		{name: "application types", plugin: "jira", path: "connections/:connectionId/application-types", target: "/plugins/jira/connections/1/application-types"},
	}
	for _, testCase := range testCases {
		for _, role := range []struct {
			name string
			role string
			want int
		}{
			{name: "viewer", role: access.RoleViewer, want: http.StatusForbidden},
			{name: "editor", role: access.RoleEditor, want: http.StatusOK},
			{name: "admin", role: access.RoleCustomerAdmin, want: http.StatusOK},
		} {
			t.Run(testCase.name+" "+role.name, func(t *testing.T) {
				router := gin.New()
				router.Use(func(c *gin.Context) {
					access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role.role, Email: "person@example.com"})
					c.Next()
				})
				ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
					return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
				}
				basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
				registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, testCase.plugin, map[string]map[string]plugin.ApiResourceHandler{
					testCase.path: {http.MethodGet: ok},
				})

				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, testCase.target, nil))

				if response.Code != role.want {
					t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), role.want)
				}
			})
		}
	}
}

// everyProject lets every Editor and Viewer reach every project, as an admin does.
type everyProject struct{ reachOnly }

func (everyProject) AllowedProjects(*access.Principal) ([]string, bool, errors.Error) {
	return nil, true, nil
}

// TestPluginEndpointFiltersProjectNames checks that a list answer naming projects shows a caller only their own,
// and shows everything to a caller who reaches every project.
func TestPluginEndpointFiltersProjectNames(t *testing.T) {
	gin.SetMode(gin.TestMode)
	scopeConfigProjects := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
		return &plugin.ApiResourceOutput{Body: map[string]interface{}{
			"projects": []map[string]interface{}{{"name": "Mine"}, {"name": "Theirs"}},
			"count":    2,
		}, Status: http.StatusOK}, nil
	}
	testCases := []struct {
		name      string
		role      string
		reachAll  bool
		wantNames []string
		wantCount float64
	}{
		{name: "viewer sees their own project", role: access.RoleViewer, wantNames: []string{"Mine"}, wantCount: 1},
		{name: "editor sees their own project", role: access.RoleEditor, wantNames: []string{"Mine"}, wantCount: 1},
		{name: "admin sees every project", role: access.RoleCustomerAdmin, reachAll: true, wantNames: []string{"Mine", "Theirs"}, wantCount: 2},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var gate pluginGate = testRoles(t)
			if testCase.reachAll {
				guard, err := projectguard.New(access.Default(), everyProject{reachOnly{"Mine": true}}, noOwners{})
				if err != nil {
					t.Fatalf("New() error = %v", err)
				}
				gate = guard
			}
			router := gin.New()
			role := testCase.role
			router.Use(func(c *gin.Context) {
				access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role, Email: "person@example.com"})
				c.Next()
			})
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, gate, nil, nil, "github", map[string]map[string]plugin.ApiResourceHandler{
				"scope-config/:scopeConfigId/projects": {http.MethodGet: scopeConfigProjects},
			})

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/plugins/github/scope-config/1/projects", nil))

			var body struct {
				Projects []struct {
					Name string `json:"name"`
				} `json:"projects"`
				Count float64 `json:"count"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusOK {
				t.Fatalf("status = %d body=%s err=%v, want 200 JSON", response.Code, response.Body.String(), err)
			}
			var names []string
			for _, project := range body.Projects {
				names = append(names, project.Name)
			}
			if strings.Join(names, ",") != strings.Join(testCase.wantNames, ",") || body.Count != testCase.wantCount {
				t.Fatalf("projects = %v count = %v, want %v and %v", names, body.Count, testCase.wantNames, testCase.wantCount)
			}
		})
	}
}

// connectionUsedBy reports that every connection is used by the projects in it.
type connectionUsedBy struct {
	noOwners
	projects []string
}

func (o connectionUsedBy) ConnectionProjects(string, uint64) ([]string, errors.Error) {
	return o.projects, nil
}

// TestPluginEndpointKeepsASharedConnectionOnItsHost checks the wiring of the host check on the routes that merge the
// request body over a stored connection: the stored host comes from the plugin's own GET route.
func TestPluginEndpointKeepsASharedConnectionOnItsHost(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testCases := []struct {
		name     string
		method   string
		target   string
		path     string
		body     string
		usedBy   []string
		role     string
		wantCode int
	}{
		{name: "test with a new endpoint on a shared connection", method: http.MethodPost, path: "connections/:connectionId/test", target: "/plugins/github/connections/1/test", body: `{"endpoint":"https://attacker.example"}`, usedBy: []string{"Theirs"}, role: access.RoleEditor, wantCode: http.StatusForbidden},
		{name: "patch with a new endpoint on a shared connection", method: http.MethodPatch, path: "connections/:connectionId", target: "/plugins/github/connections/1", body: `{"endpoint":"https://attacker.example"}`, usedBy: []string{"Theirs"}, role: access.RoleEditor, wantCode: http.StatusForbidden},
		{name: "test with the stored endpoint", method: http.MethodPost, path: "connections/:connectionId/test", target: "/plugins/github/connections/1/test", body: `{"endpoint":"https://api.github.com/"}`, usedBy: []string{"Theirs"}, role: access.RoleEditor, wantCode: http.StatusOK},
		{name: "test with a new endpoint on their own connection", method: http.MethodPost, path: "connections/:connectionId/test", target: "/plugins/github/connections/1/test", body: `{"endpoint":"https://ghe.example.com"}`, usedBy: []string{"Mine"}, role: access.RoleEditor, wantCode: http.StatusOK},
		{name: "put scopes with a new endpoint on a shared connection", method: http.MethodPut, path: "connections/:connectionId/scopes", target: "/plugins/github/connections/1/scopes", body: `{"endpoint":"https://attacker.example","data":[]}`, usedBy: []string{"Theirs"}, role: access.RoleEditor, wantCode: http.StatusForbidden},
		{name: "put scopes alone on a shared connection", method: http.MethodPut, path: "connections/:connectionId/scopes", target: "/plugins/github/connections/1/scopes", body: `{"data":[]}`, usedBy: []string{"Theirs"}, role: access.RoleEditor, wantCode: http.StatusOK},
		{name: "admin tests a new endpoint on a shared connection", method: http.MethodPost, path: "connections/:connectionId/test", target: "/plugins/github/connections/1/test", body: `{"endpoint":"https://ghe.example.com"}`, usedBy: []string{"Theirs"}, role: access.RoleCustomerAdmin, wantCode: http.StatusOK},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			guard, err := projectguard.New(access.Default(), reachOnly{"Mine": true}, connectionUsedBy{projects: testCase.usedBy})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			router := gin.New()
			role := testCase.role
			router.Use(func(c *gin.Context) {
				access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role, Email: "person@example.com"})
				c.Next()
			})
			ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			stored := func(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				if input.Params["connectionId"] != "1" {
					return nil, errors.NotFound.New("connection not found")
				}
				return &plugin.ApiResourceOutput{Body: map[string]interface{}{"endpoint": "https://api.github.com", "token": "secret"}}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, guard, nil, nil, "github", map[string]map[string]plugin.ApiResourceHandler{
				"connections/:connectionId": {http.MethodGet: stored, http.MethodPatch: ok},
				testCase.path:               {testCase.method: ok},
			})

			request := httptest.NewRequest(testCase.method, testCase.target, strings.NewReader(testCase.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != testCase.wantCode {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), testCase.wantCode)
			}
		})
	}
}

// ownedByProject1 gives connection 1 to "Mine" and every other one to "Theirs".
type ownedByProject1 struct{ noOwners }

func (ownedByProject1) ConnectionOwner(_ string, id uint64) (string, errors.Error) {
	if id == 1 {
		return "Mine", nil
	}
	return "Theirs", nil
}

// TestPluginEndpointConnectionOwnership checks the wiring of the owner checks on the plugin routes.
func TestPluginEndpointConnectionOwnership(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const one, scopes = "connections/:connectionId", "connections/:connectionId/scopes"
	testCases := []struct {
		name   string
		role   string
		plugin string
		method string
		path   string
		target string
		body   string
		want   int
		answer string
	}{
		{name: "list is cut to owned connections", role: access.RoleEditor, method: http.MethodGet, path: "connections", target: "/plugins/github/connections", want: http.StatusOK, answer: `[{"id":1,"ownerProject":"Mine"}]`},
		{name: "an admin lists all", role: access.RoleCustomerAdmin, method: http.MethodGet, path: "connections", target: "/plugins/github/connections", want: http.StatusOK, answer: `[{"id":1,"ownerProject":"Mine"},{"id":2,"ownerProject":""}]`},
		{name: "claude_otel list keeps its own filter", role: access.RoleCustomerAdmin, plugin: "claude_otel", method: http.MethodGet, path: "connections", target: "/plugins/claude_otel/connections", want: http.StatusOK, answer: `[{"id":1},{"id":2}]`},
		{name: "get an owned one", role: access.RoleViewer, method: http.MethodGet, path: one, target: "/plugins/github/connections/1", want: http.StatusOK},
		{name: "get another's", role: access.RoleEditor, method: http.MethodGet, path: one, target: "/plugins/github/connections/2", want: http.StatusNotFound},
		{name: "patch another's", role: access.RoleEditor, method: http.MethodPatch, path: one, target: "/plugins/github/connections/2", want: http.StatusNotFound},
		{name: "test another's", role: access.RoleEditor, method: http.MethodPost, path: "connections/:connectionId/test", target: "/plugins/github/connections/2/test", want: http.StatusNotFound},
		{name: "put scopes on another's", role: access.RoleEditor, method: http.MethodPut, path: scopes, target: "/plugins/github/connections/2/scopes", body: `{"data":[]}`, want: http.StatusNotFound},
		{name: "remote scopes of another's", role: access.RoleEditor, method: http.MethodGet, path: "connections/:connectionId/remote-scopes", target: "/plugins/github/connections/2/remote-scopes", want: http.StatusNotFound},
		{name: "proxy of another's", role: access.RoleEditor, method: http.MethodGet, path: "connections/:connectionId/proxy/rest/*path", target: "/plugins/github/connections/2/proxy/rest/user", want: http.StatusNotFound},
		{name: "delete stays admin only", role: access.RoleEditor, method: http.MethodDelete, path: one, target: "/plugins/github/connections/1", want: http.StatusForbidden},
		{name: "create without a project", role: access.RoleEditor, method: http.MethodPost, path: "connections", target: "/plugins/github/connections", body: `{}`, want: http.StatusBadRequest},
		{name: "create for their project", role: access.RoleEditor, method: http.MethodPost, path: "connections", target: "/plugins/github/connections", body: `{"projectName":"Mine"}`, want: http.StatusOK},
		{name: "a webhook by name is admin only", role: access.RoleEditor, plugin: "webhook", method: http.MethodGet, path: "connections/by-name/:connectionName", target: "/plugins/webhook/connections/by-name/ci", want: http.StatusForbidden},
		{name: "a claude_otel connection is left alone", role: access.RoleViewer, plugin: "claude_otel", method: http.MethodGet, path: one, target: "/plugins/claude_otel/connections/2", want: http.StatusOK},
		{name: "scope duplicates show owned connections", role: access.RoleEditor, method: http.MethodGet, path: "scope-duplicates", target: "/plugins/github/scope-duplicates", want: http.StatusOK, answer: `{"duplicates":[{"connections":[{"connectionId":1}],"otherConnections":1}]}`},
		{name: "scope duplicates of another's", role: access.RoleEditor, method: http.MethodGet, path: "scope-duplicates", target: "/plugins/github/scope-duplicates?connectionId=2", want: http.StatusNotFound},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			guard, err := projectguard.New(access.Default(), reachOnly{"Mine": true}, ownedByProject1{})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			var gate pluginGate = guard
			if testCase.role == access.RoleCustomerAdmin {
				gate, err = projectguard.New(access.Default(), everyProject{}, ownedByProject1{})
				if err != nil {
					t.Fatalf("New() error = %v", err)
				}
			}
			pluginName := testCase.plugin
			if pluginName == "" {
				pluginName = "github"
			}
			router := gin.New()
			role := testCase.role
			router.Use(func(c *gin.Context) {
				access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role, Email: "person@example.com"})
				c.Next()
			})
			handler := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				body := []map[string]interface{}{{"id": 1}, {"id": 2}}
				switch testCase.path {
				case "scope-duplicates":
					return &plugin.ApiResourceOutput{Body: map[string]interface{}{"duplicates": []interface{}{
						map[string]interface{}{"connections": []interface{}{map[string]interface{}{"connectionId": 1}, map[string]interface{}{"connectionId": 2}}},
						map[string]interface{}{"connections": []interface{}{map[string]interface{}{"connectionId": 2}}},
					}}}, nil
				}
				return &plugin.ApiResourceOutput{Body: body, Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, gate, nil, nil, pluginName, map[string]map[string]plugin.ApiResourceHandler{
				testCase.path: {testCase.method: handler},
			})

			request := httptest.NewRequest(testCase.method, testCase.target, strings.NewReader(testCase.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != testCase.want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), testCase.want)
			}
			if testCase.answer != "" && response.Body.String() != testCase.answer {
				t.Errorf("body = %s, want %s", response.Body.String(), testCase.answer)
			}
		})
	}
}

// TestPluginEndpointWebhookRenameByName checks that only admins and API keys edit a webhook by name: the route
// carries no connection id, so the owner check can't run on it.
func TestPluginEndpointWebhookRenameByName(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testCases := []struct {
		name      string
		role      string
		viaAPIKey bool
		want      int
		wantCode  string
	}{
		{name: "editor", role: access.RoleEditor, want: http.StatusForbidden, wantCode: access.ErrCodeRoleForbidden},
		{name: "viewer", role: access.RoleViewer, want: http.StatusForbidden, wantCode: access.ErrCodeRoleForbidden},
		{name: "admin", role: access.RoleCustomerAdmin, want: http.StatusOK},
		{name: "api key", viaAPIKey: true, want: http.StatusOK},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				if testCase.viaAPIKey {
					c.Request = shared.SetRestAuthUser(c.Request, &common.User{Name: "key"})
				} else {
					access.SetPrincipal(c, &access.Principal{UserID: 3, Role: testCase.role, Email: "person@example.com"})
				}
				c.Next()
			})
			ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, testRoles(t), nil, nil, "webhook", map[string]map[string]plugin.ApiResourceHandler{
				"connections/by-name/:connectionName": {http.MethodPatch: ok},
			})

			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/plugins/webhook/connections/by-name/ci", nil))

			var body struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(response.Body.Bytes(), &body)
			if response.Code != testCase.want || (testCase.wantCode != "" && body.Code != testCase.wantCode) {
				t.Fatalf("status = %d body=%s, want %d %s", response.Code, response.Body.String(), testCase.want, testCase.wantCode)
			}
		})
	}
}

type ownerStore struct{}

func (ownerStore) GetConnectionOwner(string, uint64) (string, errors.Error) { return "Mine", nil }
func (ownerStore) SetConnectionOwner(string, uint64, string) errors.Error   { return nil }

func TestConnectionOwnerRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testCases := []struct {
		name      string
		role      string
		viaAPIKey bool
		method    string
		want      int
	}{
		{name: "admin GET", role: access.RoleCustomerAdmin, method: http.MethodGet, want: http.StatusOK},
		{name: "api key GET", viaAPIKey: true, method: http.MethodGet, want: http.StatusOK},
		{name: "editor GET", role: access.RoleEditor, method: http.MethodGet, want: http.StatusForbidden},
		{name: "admin PUT", role: access.RoleCustomerAdmin, method: http.MethodPut, want: http.StatusOK},
		{name: "api key PUT", viaAPIKey: true, method: http.MethodPut, want: http.StatusForbidden},
		{name: "editor PUT", role: access.RoleEditor, method: http.MethodPut, want: http.StatusForbidden},
		{name: "viewer PUT", role: access.RoleViewer, method: http.MethodPut, want: http.StatusForbidden},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			handlers, err := connectionowner.NewHandlers(ownerStore{}, func(string, uint64) (bool, errors.Error) { return true, nil })
			if err != nil {
				t.Fatalf("NewHandlers() error = %v", err)
			}
			router := gin.New()
			router.Use(func(c *gin.Context) {
				if testCase.viaAPIKey {
					c.Request = shared.SetRestAuthUser(c.Request, &common.User{Name: "key"})
				} else {
					access.SetPrincipal(c, &access.Principal{UserID: 3, Role: testCase.role, Email: "person@example.com"})
				}
				c.Next()
			})
			registerConnectionOwnerRoutes(router, testRoles(t), handlers)

			var body io.Reader
			if testCase.method == http.MethodPut {
				body = strings.NewReader(`{"projectName":"Mine"}`)
			}
			request := httptest.NewRequest(testCase.method, "/connection-owners/github/1", body)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != testCase.want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), testCase.want)
			}
		})
	}
}

func TestConnectionRemover(t *testing.T) {
	var got map[string]string
	failure := errors.Default.New("boom")
	remove := connectionRemover(map[string]map[string]map[string]plugin.ApiResourceHandler{
		"github": {connectionResource: {http.MethodDelete: func(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
			got = input.Params
			return nil, failure
		}}},
		"org": {},
	})

	if err := remove("github", 7); err != failure {
		t.Fatalf("error = %v, want the handler's", err)
	}
	if got["connectionId"] != "7" || got["plugin"] != "github" {
		t.Errorf("params = %v", got)
	}
	if err := remove("org", 7); err == nil {
		t.Error("want an error for a plugin without the route")
	}
}

func TestAdmitsConnectionUsers(t *testing.T) {
	admitted := []string{
		"GET connections/:connectionId",
		"GET connections/:connectionId/remote-scopes",
		"GET connections/:connectionId/search-remote-scopes",
		"GET connections/:connectionId/application-types",
		"GET connections/:connectionId/dev-panel-commits",
		"GET connections/:connectionId/scopes",
		"PUT connections/:connectionId/scopes",
		"GET connections/:connectionId/scopes/:scopeId",
		"PATCH connections/:connectionId/scopes/:scopeId",
		"GET connections/:connectionId/scopes/*scopeId",
		"PATCH connections/:connectionId/scopes/*scopeId",
		"GET connections/:connectionId/scopes/:boardId",
		"PATCH connections/:connectionId/scopes/:boardId",
		"GET connections/:connectionId/scopes/:scopeId/latest-sync-state",
		"GET connections/:connectionId/scope-configs",
		"POST connections/:connectionId/scope-configs",
		"GET connections/:connectionId/scope-configs/:scopeConfigId",
		"PATCH connections/:connectionId/scope-configs/:scopeConfigId",
		"GET connections/:connectionId/scope-configs/*scopeConfigId",
		"PATCH connections/:connectionId/scope-configs/*scopeConfigId",
		"GET connections/:connectionId/scope-configs/:id",
		"PATCH connections/:connectionId/scope-configs/:id",
		"GET connections/:connectionId/proxy/rest/*path",
		"GET connections/:connectionId/proxy/*path",
	}
	refused := []string{
		"PATCH connections/:connectionId",
		"DELETE connections/:connectionId",
		"POST connections/:connectionId/test",
		"GET connections/:connectionId/test",
		"GET connections/:connectionId/setup",
		"POST connections/:connectionId/scopes/:scopeId/webhook",
		"DELETE connections/:connectionId/scopes/:scopeId",
		"DELETE connections/:connectionId/scope-configs/:scopeConfigId",
		"POST connections/:connectionId/deployments",
		"POST connections/:connectionId/proxy/rest/*path",
	}
	for _, list := range []struct {
		routes []string
		want   bool
	}{{admitted, true}, {refused, false}} {
		for _, route := range list.routes {
			method, path, _ := strings.Cut(route, " ")
			if got := admitsConnectionUsers(method, path); got != list.want {
				t.Errorf("admitsConnectionUsers(%q) = %v, want %v", route, got, list.want)
			}
		}
	}
}

// sharedConnection is owned by "Theirs" and used by "Mine".
type sharedConnection struct{ noOwners }

func (sharedConnection) ConnectionOwner(string, uint64) (string, errors.Error) { return "Theirs", nil }
func (sharedConnection) ConnectionProjects(string, uint64) ([]string, errors.Error) {
	return []string{"Mine"}, nil
}
func (sharedConnection) OwnedConnections(string, []string) ([]uint64, errors.Error) { return nil, nil }
func (sharedConnection) UsedConnections(string, []string) ([]uint64, errors.Error) {
	return []uint64{1}, nil
}
func (sharedConnection) ConnectionOwners(string) (map[uint64]string, errors.Error) {
	return map[uint64]string{1: "Theirs"}, nil
}

func TestPluginEndpointSharedConnection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const one, list = "connections/:connectionId", "connections"
	const scopes, configs = "connections/:connectionId/scopes", "connections/:connectionId/scope-configs"
	const config1 = "connections/:connectionId/scope-configs/:scopeConfigId"
	testCases := []struct {
		name     string
		role     string
		method   string
		path     string
		target   string
		body     string
		usedBy   []string // the projects that use scope config 7
		noConfig bool
		want     int
		answer   string
	}{
		{name: "list", role: access.RoleEditor, method: http.MethodGet, path: list, target: "connections", want: http.StatusOK, answer: `[{"id":1,"ownerProject":"","shared":true}]`},
		{name: "a viewer reads it", role: access.RoleViewer, method: http.MethodGet, path: one, target: "connections/1", want: http.StatusOK},
		{name: "remote scopes", role: access.RoleEditor, method: http.MethodGet, path: "connections/:connectionId/remote-scopes", target: "connections/1/remote-scopes", want: http.StatusOK},
		{name: "a viewer's remote scopes", role: access.RoleViewer, method: http.MethodGet, path: "connections/:connectionId/remote-scopes", target: "connections/1/remote-scopes", want: http.StatusForbidden},
		{name: "put scopes", role: access.RoleEditor, method: http.MethodPut, path: scopes, target: "connections/1/scopes", body: `{"data":[]}`, want: http.StatusOK},
		{name: "put scopes with a new endpoint", role: access.RoleEditor, method: http.MethodPut, path: scopes, target: "connections/1/scopes", body: `{"endpoint":"https://attacker.example","data":[]}`, want: http.StatusForbidden},
		{name: "patch it", role: access.RoleEditor, method: http.MethodPatch, path: one, target: "connections/1", want: http.StatusNotFound},
		{name: "test it", role: access.RoleEditor, method: http.MethodPost, path: "connections/:connectionId/test", target: "connections/1/test", want: http.StatusNotFound},
		{name: "delete it", role: access.RoleEditor, method: http.MethodDelete, path: one, target: "connections/1", want: http.StatusForbidden},
		{name: "create a scope config", role: access.RoleEditor, method: http.MethodPost, path: configs, target: "connections/1/scope-configs", want: http.StatusOK},
		{name: "a viewer creates a scope config", role: access.RoleViewer, method: http.MethodPost, path: configs, target: "connections/1/scope-configs", want: http.StatusForbidden},
		{name: "edit a config only their project uses", role: access.RoleEditor, method: http.MethodPatch, path: config1, target: "connections/1/scope-configs/7", usedBy: []string{"Mine"}, want: http.StatusOK},
		{name: "edit a config another project uses", role: access.RoleEditor, method: http.MethodPatch, path: config1, target: "connections/1/scope-configs/7", usedBy: []string{"Mine", "Theirs"}, want: http.StatusForbidden},
		{name: "edit a config that is not found", role: access.RoleEditor, method: http.MethodPatch, path: config1, target: "connections/1/scope-configs/7", noConfig: true, want: http.StatusNotFound},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			guard, err := projectguard.New(access.Default(), reachOnly{"Mine": true}, sharedConnection{})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			router := gin.New()
			role := testCase.role
			router.Use(func(c *gin.Context) {
				access.SetPrincipal(c, &access.Principal{UserID: 3, Role: role, Email: "person@example.com"})
				c.Next()
			})
			ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			stored := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Body: map[string]interface{}{"endpoint": "https://api.github.com"}}, nil
			}
			resources := map[string]map[string]plugin.ApiResourceHandler{one: {http.MethodGet: stored}}
			if testCase.path == config1 {
				resources[config1] = map[string]plugin.ApiResourceHandler{http.MethodGet: func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
					if testCase.noConfig {
						return nil, errors.NotFound.New("scope config not found")
					}
					return &plugin.ApiResourceOutput{}, nil
				}}
				resources["scope-config/:scopeConfigId/projects"] = map[string]plugin.ApiResourceHandler{http.MethodGet: projectsHandler(testCase.usedBy...)}
			}
			if resources[testCase.path] == nil {
				resources[testCase.path] = map[string]plugin.ApiResourceHandler{}
			}
			switch {
			case testCase.path == list:
				resources[list][http.MethodGet] = func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
					return &plugin.ApiResourceOutput{Body: []map[string]interface{}{{"id": 1}, {"id": 2}}}, nil
				}
			case testCase.path != one || testCase.method != http.MethodGet:
				resources[testCase.path][testCase.method] = ok
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, guard, nil, nil, "github", resources)

			request := httptest.NewRequest(testCase.method, "/plugins/github/"+testCase.target, strings.NewReader(testCase.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != testCase.want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), testCase.want)
			}
			if testCase.answer != "" && response.Body.String() != testCase.answer {
				t.Errorf("body = %s, want %s", response.Body.String(), testCase.answer)
			}
		})
	}
}

// ownsNothing is a project that owns no connection yet.
type ownsNothing struct{ noOwners }

func (ownsNothing) OwnedConnections(string, []string) ([]uint64, errors.Error) { return nil, nil }

func TestPluginEndpointCreateConnection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	firstOne, err := projectguard.New(access.Default(), reachOnly{"Mine": true}, ownsNothing{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	testCases := []struct {
		name   string
		plugin string
		gate   pluginGate
		body   string
		want   int
	}{
		{name: "a reserved webhook name", plugin: "webhook", gate: firstOne, body: `{"name":"x_deployments","projectName":"Mine"}`, want: http.StatusBadRequest},
		{name: "that name in another plugin", plugin: "github", gate: firstOne, body: `{"name":"x_deployments","projectName":"Mine"}`, want: http.StatusOK},
		{name: "the first webhook of a project", plugin: "webhook", gate: firstOne, body: `{"name":"x","projectName":"Mine"}`, want: http.StatusOK},
		{name: "a second webhook", plugin: "webhook", gate: testRoles(t), body: `{"name":"x","projectName":"Mine"}`, want: http.StatusForbidden},
		{name: "a second connection of another plugin", plugin: "github", gate: testRoles(t), body: `{"name":"x","projectName":"Mine"}`, want: http.StatusOK},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			router := gin.New()
			router.Use(asEditor())
			ok := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
				return &plugin.ApiResourceOutput{Status: http.StatusOK}, nil
			}
			basicRes := contextimpl.NewDefaultBasicRes(config.GetConfig(), logruslog.Global, nil)
			registerPluginEndpoints(router, basicRes, testCase.gate, nil, nil, testCase.plugin, map[string]map[string]plugin.ApiResourceHandler{
				"connections": {http.MethodPost: ok},
			})

			request := httptest.NewRequest(http.MethodPost, "/plugins/"+testCase.plugin+"/connections", strings.NewReader(testCase.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != testCase.want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), testCase.want)
			}
		})
	}
}
