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

package projectguard

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/shared"
)

type fakePrincipals struct {
	principal *access.Principal
	err       errors.Error
}

func (f fakePrincipals) CurrentPrincipal(*gin.Context) (*access.Principal, errors.Error) {
	return f.principal, f.err
}

// fakeProjects reaches the projects named in reach, for every principal.
type fakeProjects struct {
	reach   map[string]bool
	all     bool
	err     errors.Error
	checked []string
}

func (f *fakeProjects) CanAccessProject(_ *access.Principal, name string) (bool, errors.Error) {
	f.checked = append(f.checked, name)
	return f.reach[name], f.err
}

func (f *fakeProjects) AllowedProjects(*access.Principal) ([]string, bool, errors.Error) {
	var names []string
	for name := range f.reach {
		names = append(names, name)
	}
	return names, f.all, f.err
}

// fakeOwners maps ids to project names; the same maps serve blueprints, pipelines and tasks.
type fakeOwners struct {
	// storedNames are the stored names of projects that the database also finds by another spelling. Any other name is
	// stored as it is asked for.
	storedNames map[string]string
	projects    map[uint64]string
	connections []Connection
	scopes      []BlueprintScope
	plans       *BlueprintPlans
	// connectionProjects are the projects that use every connection.
	connectionProjects []string
	// planProjects are the projects whose hand-written plans use every connection.
	planProjects []string
	// scopeProjects are the projects that use each data scope, by scope id.
	scopeProjects map[string][]string
	// owner owns every connection that ownerOf does not list.
	owner   string
	ownerOf map[Connection]string
	// owned are the connections of each project.
	owned map[string][]uint64
	// used are the connections the blueprints of each project use.
	used map[string][]uint64
	err  errors.Error
}

func (f fakeOwners) StoredProjectName(name string) (string, errors.Error) {
	if stored, ok := f.storedNames[name]; ok {
		return stored, f.err
	}
	return name, f.err
}
func (f fakeOwners) BlueprintProject(id uint64) (string, errors.Error) { return f.projects[id], f.err }
func (f fakeOwners) PipelineProject(id uint64) (string, errors.Error)  { return f.projects[id], f.err }
func (f fakeOwners) TaskProject(id uint64) (string, errors.Error)      { return f.projects[id], f.err }
func (f fakeOwners) BlueprintConnections(uint64) ([]Connection, errors.Error) {
	return f.connections, f.err
}
func (f fakeOwners) BlueprintScopes(uint64) ([]BlueprintScope, errors.Error) { return f.scopes, f.err }
func (f fakeOwners) BlueprintPlans(uint64) (*BlueprintPlans, errors.Error)   { return f.plans, f.err }
func (f fakeOwners) ConnectionProjects(string, uint64) ([]string, errors.Error) {
	return f.connectionProjects, f.err
}
func (f fakeOwners) PlanProjects(string, uint64) ([]string, errors.Error) {
	return f.planProjects, f.err
}
func (f fakeOwners) ConnectionOwner(pluginName string, id uint64) (string, errors.Error) {
	if owner, ok := f.ownerOf[Connection{PluginName: pluginName, ConnectionId: id}]; ok {
		return owner, f.err
	}
	return f.owner, f.err
}
func (f fakeOwners) OwnedConnections(_ string, projects []string) ([]uint64, errors.Error) {
	var ids []uint64
	for _, project := range projects {
		ids = append(ids, f.owned[project]...)
	}
	return ids, f.err
}
func (f fakeOwners) UsedConnections(_ string, projects []string) ([]uint64, errors.Error) {
	var ids []uint64
	for _, project := range projects {
		ids = append(ids, f.used[project]...)
	}
	return ids, f.err
}
func (f fakeOwners) ConnectionOwners(pluginName string) (map[uint64]string, errors.Error) {
	owners := map[uint64]string{}
	for connection, project := range f.ownerOf {
		if connection.PluginName == pluginName {
			owners[connection.ConnectionId] = project
		}
	}
	return owners, f.err
}
func (f fakeOwners) ScopeProjects(_ string, _ uint64, scopeIDs []string) ([]string, errors.Error) {
	var names []string
	for _, id := range scopeIDs {
		names = append(names, f.scopeProjects[id]...)
	}
	return names, f.err
}

var (
	editor = &access.Principal{UserID: 2, Role: access.RoleEditor, Email: "e@example.com"}
	viewer = &access.Principal{UserID: 3, Role: access.RoleViewer, Email: "v@example.com"}
	admin  = &access.Principal{UserID: 1, Role: access.RoleCustomerAdmin, Email: "a@example.com"}
)

type result struct {
	Code    int
	Body    map[string]interface{}
	Reached bool
}

// serve sends one JSON request through middleware to a handler that records whether it ran.
func serve(t *testing.T, method, route, target, body string, apiKey bool, middleware ...gin.HandlerFunc) result {
	t.Helper()
	return serveAs(t, "application/json", method, route, target, body, apiKey, middleware...)
}

// serveAs is serve with the request's Content-Type set to contentType.
func serveAs(t *testing.T, contentType, method, route, target, body string, apiKey bool, middleware ...gin.HandlerFunc) result {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	reached := false
	r.Handle(method, route, append(middleware, func(c *gin.Context) {
		reached = true
		c.Status(http.StatusNoContent)
	})...)
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if apiKey {
		req = shared.SetRestAuthUser(req, &common.User{Name: "key"})
	}
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)
	out := result{Code: resp.Code, Reached: reached}
	_ = json.Unmarshal(resp.Body.Bytes(), &out.Body)
	return out
}

func newGuard(t *testing.T, p *access.Principal, projects *fakeProjects, o fakeOwners) *Guard {
	t.Helper()
	g, err := New(fakePrincipals{principal: p}, projects, o)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return g
}

func TestNewRejectsNil(t *testing.T) {
	if _, err := NewRoles(nil); err == nil {
		t.Error("NewRoles(nil) error = nil")
	}
	if _, err := New(nil, &fakeProjects{}, fakeOwners{}); err == nil {
		t.Error("New(nil principals) error = nil")
	}
	if _, err := New(fakePrincipals{}, nil, fakeOwners{}); err == nil {
		t.Error("New(nil projects) error = nil")
	}
	if _, err := New(fakePrincipals{}, &fakeProjects{}, nil); err == nil {
		t.Error("New(nil owners) error = nil")
	}
	if _, err := NewDBOwners(nil); err == nil {
		t.Error("NewDBOwners(nil) error = nil")
	}
}

func TestWriters(t *testing.T) {
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		err       errors.Error
		wantCode  int
		wantBody  string
	}{
		{name: "an admin writes", principal: admin, wantCode: http.StatusNoContent},
		{name: "an editor writes", principal: editor, wantCode: http.StatusNoContent},
		{name: "a viewer is refused", principal: viewer, wantCode: http.StatusForbidden, wantBody: access.ErrCodeRoleForbidden},
		{name: "an API key skips the role check", principal: viewer, apiKey: true, wantCode: http.StatusNoContent},
		{name: "no session", err: errors.Unauthorized.New("sign in"), wantCode: http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			roles, _ := NewRoles(fakePrincipals{principal: tc.principal, err: tc.err})

			got := serve(t, http.MethodPost, "/x", "/x", "", tc.apiKey, roles.Writers())

			if got.Code != tc.wantCode || got.Reached != (tc.wantCode == http.StatusNoContent) || tc.wantBody != "" && got.Body["code"] != tc.wantBody {
				t.Errorf("got %d %v reached=%v, want %d %s", got.Code, got.Body, got.Reached, tc.wantCode, tc.wantBody)
			}
		})
	}
}

func TestAdmins(t *testing.T) {
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		wantCode  int
	}{
		{name: "an admin", principal: admin, wantCode: http.StatusNoContent},
		{name: "an editor is refused", principal: editor, wantCode: http.StatusForbidden},
		{name: "a viewer is refused", principal: viewer, wantCode: http.StatusForbidden},
		{name: "an API key passes", principal: viewer, apiKey: true, wantCode: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			roles, _ := NewRoles(fakePrincipals{principal: tc.principal})

			got := serve(t, http.MethodDelete, "/x", "/x", "", tc.apiKey, roles.Admins())

			if got.Code != tc.wantCode || got.Reached != (tc.wantCode == http.StatusNoContent) {
				t.Errorf("got %d reached=%v, want %d", got.Code, got.Reached, tc.wantCode)
			}
		})
	}
}

func TestScope(t *testing.T) {
	var seen shared.ProjectScope
	record := func(c *gin.Context) { seen = shared.GetProjectScope(c); c.Next() }

	cases := []struct {
		name      string
		principal *access.Principal
		projects  *fakeProjects
		apiKey    bool
		wantCode  int
		want      shared.ProjectScope
	}{
		{name: "an admin lists everything", principal: admin, projects: &fakeProjects{all: true}, wantCode: http.StatusNoContent, want: shared.AllProjects()},
		{name: "an editor lists the mapped projects", principal: editor, projects: &fakeProjects{reach: map[string]bool{"A": true}}, wantCode: http.StatusNoContent,
			want: shared.ProjectScope{Names: []string{"A"}}},
		{name: "a person with none lists none", principal: viewer, projects: &fakeProjects{}, wantCode: http.StatusNoContent, want: shared.ProjectScope{}},
		{name: "an API key lists everything", principal: viewer, projects: &fakeProjects{}, apiKey: true, wantCode: http.StatusNoContent, want: shared.AllProjects()},
		{name: "a failed lookup stops the request", principal: editor, projects: &fakeProjects{err: errors.Default.New("db")}, wantCode: http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			seen = shared.ProjectScope{}
			g := newGuard(t, tc.principal, tc.projects, fakeOwners{})

			got := serve(t, http.MethodGet, "/x", "/x", "", tc.apiKey, g.Scope(), record)

			if got.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", got.Code, tc.wantCode)
			}
			if tc.wantCode == http.StatusNoContent && (seen.All != tc.want.All || len(seen.Names) != len(tc.want.Names)) {
				t.Errorf("scope = %+v, want %+v", seen, tc.want)
			}
		})
	}
}

func TestProjectByName(t *testing.T) {
	cases := []struct {
		name      string
		principal *access.Principal
		reach     map[string]bool
		apiKey    bool
		target    string
		wantCode  int
	}{
		{name: "an editor on their project", principal: editor, reach: map[string]bool{"Mine": true}, target: "/p/Mine", wantCode: http.StatusNoContent},
		{name: "an editor on someone else's project", principal: editor, reach: map[string]bool{"Mine": true}, target: "/p/Theirs", wantCode: http.StatusForbidden},
		{name: "a viewer on their project", principal: viewer, reach: map[string]bool{"Mine": true}, target: "/p/Mine", wantCode: http.StatusNoContent},
		{name: "a project that does not exist reads as forbidden", principal: viewer, target: "/p/Ghost", wantCode: http.StatusForbidden},
		{name: "an admin on any project", principal: admin, target: "/p/Ghost", wantCode: http.StatusNoContent},
		{name: "an API key on any project", principal: viewer, apiKey: true, target: "/p/Ghost", wantCode: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: tc.reach}, fakeOwners{})

			got := serve(t, http.MethodGet, "/p/:projectName", tc.target, "", tc.apiKey, g.Project(ByName("projectName")))

			if got.Code != tc.wantCode || got.Reached != (tc.wantCode == http.StatusNoContent) {
				t.Fatalf("got %d reached=%v, want %d", got.Code, got.Reached, tc.wantCode)
			}
			if tc.wantCode == http.StatusForbidden && (got.Body["code"] != access.ErrCodeProjectForbidden || got.Body["success"] != false) {
				t.Errorf("body = %v, want success false and the code PROJECT_FORBIDDEN", got.Body)
			}
		})
	}
}

func TestProjectStopsOnALookupFailure(t *testing.T) {
	g := newGuard(t, editor, &fakeProjects{err: errors.Default.New("db")}, fakeOwners{})

	got := serve(t, http.MethodGet, "/p/:projectName", "/p/Mine", "", false, g.Project(ByName("projectName")))

	if got.Code != http.StatusInternalServerError || got.Reached {
		t.Errorf("got %d reached=%v, want 500 and the handler not run", got.Code, got.Reached)
	}
}

func TestProjectResolvers(t *testing.T) {
	owners := fakeOwners{projects: map[uint64]string{7: "Mine", 8: "Theirs"}}
	cases := []struct {
		name, method, route, target, body string
		resolver                          func(g *Guard) Resolver
		wantCode                          int
	}{
		{name: "blueprint of mine", method: http.MethodGet, route: "/b/:id", target: "/b/7", resolver: func(g *Guard) Resolver { return g.ByBlueprint("id") }, wantCode: http.StatusNoContent},
		{name: "blueprint of theirs", method: http.MethodGet, route: "/b/:id", target: "/b/8", resolver: func(g *Guard) Resolver { return g.ByBlueprint("id") }, wantCode: http.StatusForbidden},
		{name: "blueprint without a project", method: http.MethodGet, route: "/b/:id", target: "/b/99", resolver: func(g *Guard) Resolver { return g.ByBlueprint("id") }, wantCode: http.StatusForbidden},
		{name: "blueprint id that is not a number", method: http.MethodGet, route: "/b/:id", target: "/b/abc", resolver: func(g *Guard) Resolver { return g.ByBlueprint("id") }, wantCode: http.StatusForbidden},
		{name: "pipeline of mine", method: http.MethodGet, route: "/p/:id", target: "/p/7", resolver: func(g *Guard) Resolver { return g.ByPipeline("id") }, wantCode: http.StatusNoContent},
		{name: "pipeline of theirs", method: http.MethodGet, route: "/p/:id", target: "/p/8", resolver: func(g *Guard) Resolver { return g.ByPipeline("id") }, wantCode: http.StatusForbidden},
		{name: "task of mine", method: http.MethodPost, route: "/t/:id", target: "/t/7", resolver: func(g *Guard) Resolver { return g.ByTask("id") }, wantCode: http.StatusNoContent},
		{name: "task of theirs", method: http.MethodPost, route: "/t/:id", target: "/t/8", resolver: func(g *Guard) Resolver { return g.ByTask("id") }, wantCode: http.StatusForbidden},
		{name: "body project of mine", method: http.MethodPost, route: "/x", target: "/x", body: `{"projectName":"Mine"}`, resolver: func(*Guard) Resolver { return ByBodyProject() }, wantCode: http.StatusNoContent},
		{name: "body project of theirs", method: http.MethodPost, route: "/x", target: "/x", body: `{"projectName":"Theirs"}`, resolver: func(*Guard) Resolver { return ByBodyProject() }, wantCode: http.StatusForbidden},
		{name: "body without a project", method: http.MethodPost, route: "/x", target: "/x", body: `{}`, resolver: func(*Guard) Resolver { return ByBodyProject() }, wantCode: http.StatusForbidden},
		{name: "body that is not JSON", method: http.MethodPost, route: "/x", target: "/x", body: `nope`, resolver: func(*Guard) Resolver { return ByBodyProject() }, wantCode: http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, editor, &fakeProjects{reach: map[string]bool{"Mine": true}}, owners)

			got := serve(t, tc.method, tc.route, tc.target, tc.body, false, g.Project(tc.resolver(g)))

			if got.Code != tc.wantCode {
				t.Errorf("got %d %v, want %d", got.Code, got.Body, tc.wantCode)
			}
		})
	}
}

func TestPeekedBodyReachesTheHandlerIntact(t *testing.T) {
	g := newGuard(t, editor, &fakeProjects{reach: map[string]bool{"Mine": true}}, fakeOwners{})
	var seen string
	read := func(c *gin.Context) { b, _ := io.ReadAll(c.Request.Body); seen = string(b); c.Next() }

	got := serve(t, http.MethodPost, "/x", "/x", `{"projectName":"Mine","extra":1}`, false, g.Project(ByBodyProject()), read)

	if got.Code != http.StatusNoContent || seen != `{"projectName":"Mine","extra":1}` {
		t.Errorf("got %d and body %q, want the whole body kept for the handler", got.Code, seen)
	}
}

func TestPeekedBodyOverTheLimitNamesNoProject(t *testing.T) {
	g := newGuard(t, editor, &fakeProjects{reach: map[string]bool{"Mine": true}}, fakeOwners{})
	body := `{"projectName":"Mine","pad":"` + strings.Repeat("a", maxPeekedBody) + `"}`

	got := serve(t, http.MethodPost, "/x", "/x", body, false, g.Project(ByBodyProject()))

	if got.Code != http.StatusForbidden {
		t.Errorf("got %d, want 403 for a body too large to read", got.Code)
	}
}

func TestBlueprintPatch(t *testing.T) {
	hook := Connection{PluginName: "webhook", ConnectionId: 1}
	jira := Connection{PluginName: "jira", ConnectionId: 2}
	cases := []struct {
		name        string
		principal   *access.Principal
		apiKey      bool
		body        string
		existing    []Connection
		wantCode    int
		wantCodeStr string
	}{
		{name: "rename inside my project", principal: editor, body: `{"name":"x"}`, wantCode: http.StatusNoContent},
		{name: "same project", principal: editor, body: `{"projectName":"Mine"}`, wantCode: http.StatusNoContent},
		{name: "move to another of mine", principal: editor, body: `{"projectName":"Mine2"}`, wantCode: http.StatusNoContent},
		{name: "move to a project I cannot reach", principal: editor, body: `{"projectName":"Theirs"}`, wantCode: http.StatusForbidden, wantCodeStr: access.ErrCodeProjectForbidden},
		{name: "an admin moves anywhere", principal: admin, body: `{"projectName":"Theirs"}`, wantCode: http.StatusNoContent},
		{name: "an API key moves anywhere", principal: editor, apiKey: true, body: `{"projectName":"Theirs"}`, wantCode: http.StatusNoContent},
		{name: "first webhook", principal: editor, existing: []Connection{jira}, body: `{"connections":[{"pluginName":"jira","connectionId":2},{"pluginName":"webhook","connectionId":1}]}`, wantCode: http.StatusNoContent},
		{name: "second webhook", principal: editor, existing: []Connection{hook}, body: `{"connections":[{"pluginName":"webhook","connectionId":1},{"pluginName":"webhook","connectionId":5}]}`, wantCode: http.StatusForbidden, wantCodeStr: CodeWebhookLimit},
		{name: "two new webhooks at once", principal: editor, body: `{"connections":[{"pluginName":"webhook","connectionId":1},{"pluginName":"webhook","connectionId":5}]}`, wantCode: http.StatusForbidden, wantCodeStr: CodeWebhookLimit},
		{name: "the same webhook listed twice", principal: editor, body: `{"connections":[{"pluginName":"webhook","connectionId":1},{"pluginName":"webhook","connectionId":1}]}`, wantCode: http.StatusNoContent},
		{name: "keeping the one webhook", principal: editor, existing: []Connection{hook}, body: `{"connections":[{"pluginName":"webhook","connectionId":1}]}`, wantCode: http.StatusNoContent},
		{name: "removing the webhook", principal: editor, existing: []Connection{hook}, body: `{"connections":[]}`, wantCode: http.StatusNoContent},
		{name: "swapping the webhook", principal: editor, existing: []Connection{hook}, body: `{"connections":[{"pluginName":"webhook","connectionId":5}]}`, wantCode: http.StatusForbidden, wantCodeStr: CodeWebhookLimit},
		{name: "an admin adds a second webhook", principal: admin, existing: []Connection{hook}, body: `{"connections":[{"pluginName":"webhook","connectionId":1},{"pluginName":"webhook","connectionId":5}]}`, wantCode: http.StatusNoContent},
		{name: "a body that is not JSON is refused", principal: editor, body: `nope`, wantCode: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: map[string]bool{"Mine": true, "Mine2": true}},
				fakeOwners{projects: map[uint64]string{7: "Mine"}, connections: tc.existing, owner: "Mine"})

			got := serve(t, http.MethodPatch, "/b/:id", "/b/7", tc.body, tc.apiKey, g.BlueprintPatch("id"))

			if got.Code != tc.wantCode || got.Reached != (tc.wantCode == http.StatusNoContent) {
				t.Fatalf("got %d %v reached=%v, want %d", got.Code, got.Body, got.Reached, tc.wantCode)
			}
			if tc.wantCodeStr != "" && got.Body["code"] != tc.wantCodeStr {
				t.Errorf("code = %v, want %s", got.Body["code"], tc.wantCodeStr)
			}
		})
	}
}

func TestBlueprintPatchRefusesBodiesItCannotRead(t *testing.T) {
	g := newGuard(t, editor, &fakeProjects{reach: map[string]bool{"Mine": true}}, fakeOwners{projects: map[uint64]string{7: "Mine"}})
	cases := []struct {
		name        string
		contentType string
		body        string
	}{
		{name: "YAML, which the handler would bind", contentType: "application/x-yaml", body: "projectName: Theirs\n"},
		{name: "TOML, which the handler would bind", contentType: "application/toml", body: `projectName = "Theirs"`},
		{name: "JSON over the size limit", contentType: "application/json", body: `{"name":"x","pad":"` + strings.Repeat("a", maxPeekedBody) + `"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := serveAs(t, tc.contentType, http.MethodPatch, "/b/:id", "/b/7", tc.body, false, g.BlueprintPatch("id"))

			if got.Code != http.StatusBadRequest || got.Reached {
				t.Errorf("got %d reached=%v, want 400 and the handler not run", got.Code, got.Reached)
			}
		})
	}
}

func TestBlueprintPatchLetsAnAdminSendAnyBody(t *testing.T) {
	g := newGuard(t, admin, &fakeProjects{}, fakeOwners{})

	got := serveAs(t, "application/x-yaml", http.MethodPatch, "/b/:id", "/b/7", "projectName: X\n", false, g.BlueprintPatch("id"))

	if got.Code != http.StatusNoContent {
		t.Errorf("got %d, want an admin's request passed on", got.Code)
	}
}

func TestBlueprintPatchStopsOnALookupFailure(t *testing.T) {
	g := newGuard(t, editor, &fakeProjects{}, fakeOwners{err: errors.Default.New("db")})

	got := serve(t, http.MethodPatch, "/b/:id", "/b/7", `{"projectName":"X"}`, false, g.BlueprintPatch("id"))

	if got.Code != http.StatusInternalServerError || got.Reached {
		t.Errorf("got %d reached=%v, want 500 and the handler not run", got.Code, got.Reached)
	}
}

func TestHasKeysDifferingInCase(t *testing.T) {
	cases := []struct {
		name string
		json string
		want bool
	}{
		{name: "plain object", json: `{"projectName":"a","name":"b"}`},
		{name: "exact duplicate", json: `{"projectName":"a","projectName":"b"}`},
		{name: "top level", json: `{"ProjectName":"Theirs","projectName":"Mine"}`, want: true},
		{name: "inside an array of objects", json: `{"connections":[{"pluginName":"jira","PluginName":"webhook"}]}`, want: true},
		{name: "same key in sibling objects", json: `{"a":{"name":1},"b":{"Name":2}}`},
		{name: "key equal to a value", json: `{"name":"Name","Name2":"name"}`},
		{name: "nested after a nested object", json: `{"a":{"x":1},"A":2}`, want: true},
		{name: "array of scalars", json: `["a","A"]`},
		{name: "long s", json: `{"projectNames":["Theirs"],"projectName\u017f":["Mine"]}`, want: true},
		{name: "long s written raw", json: "{\"projectNames\":[\"Theirs\"],\"projectName\u017f\":[\"Mine\"]}", want: true},
		{name: "Kelvin sign", json: `{"skip":1,"s\u212aip":2}`, want: true},
		{name: "a long s that spells another key", json: `{"connections":[{"pluginName":"jira","pluginName\u017f":"x"}]}`, want: false},
		{name: "long s nested key", json: `{"a":{"connections":[],"connection\u017f":[]}}`, want: true},
		{name: "different keys", json: `{"a":1,"b":2}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := hasKeysDifferingInCase([]byte(tc.json))
			if err != nil {
				t.Fatalf("hasKeysDifferingInCase(%s) error = %v", tc.json, err)
			}
			if got != tc.want {
				t.Errorf("hasKeysDifferingInCase(%s) = %v, want %v", tc.json, got, tc.want)
			}
		})
	}
}

// TestFoldKeyMatchesEqualFold checks that foldKey treats two keys as one exactly when strings.EqualFold does, which
// is how encoding/json and mapstructure match keys to fields.
func TestFoldKeyMatchesEqualFold(t *testing.T) {
	pairs := [][2]string{
		{"projectNames", "projectNames"},
		{"projectNames", "PROJECTNAMES"},
		{"projectNames", "projectName\u017f"},
		{"skip", "s\u212aip"},
		{"\u00e5ngstr\u00f6m", "\u212bngstr\u00d6m"},
		{"\u03c3", "\u03c2"},
		{"connections", "connection"},
		{"a", "b"},
		{"", ""},
	}
	for _, pair := range pairs {
		a, b := pair[0], pair[1]
		if got, want := foldKey(a) == foldKey(b), strings.EqualFold(a, b); got != want {
			t.Errorf("foldKey(%q) == foldKey(%q) is %v, strings.EqualFold says %v", a, b, got, want)
		}
	}
}

func TestGuardsRefuseKeysDifferingInCase(t *testing.T) {
	g := newGuard(t, editor, &fakeProjects{reach: map[string]bool{"Mine": true}},
		fakeOwners{projects: map[uint64]string{7: "Mine"}})
	moved := `{"ProjectName":"Theirs","projectName":"Mine"}`
	webhooks := `{"Connections":[{"pluginName":"webhook","connectionId":5}],"connections":[]}`
	webhooksLongS := `{"connection\u017f":[{"pluginName":"webhook","connectionId":5}],"connections":[]}`
	otherProjectsLongS := `{"teamName":"t","projectNames":["Theirs"],"projectName\u017f":["Mine"]}`

	cases := []struct {
		name     string
		method   string
		route    string
		target   string
		body     string
		guard    gin.HandlerFunc
		wantCode int
	}{
		{name: "patch moving the blueprint", method: http.MethodPatch, route: "/b/:id", target: "/b/7", body: moved, guard: g.BlueprintPatch("id"), wantCode: http.StatusBadRequest},
		{name: "patch adding a webhook", method: http.MethodPatch, route: "/b/:id", target: "/b/7", body: webhooks, guard: g.BlueprintPatch("id"), wantCode: http.StatusBadRequest},
		{name: "create in another project", method: http.MethodPost, route: "/x", target: "/x", body: moved, guard: g.Project(ByBodyProject()), wantCode: http.StatusForbidden},
		{name: "patch adding a webhook through a long s", method: http.MethodPatch, route: "/b/:id", target: "/b/7", body: webhooksLongS, guard: g.BlueprintPatch("id"), wantCode: http.StatusBadRequest},
		{name: "projects listed twice through a long s", method: http.MethodPost, route: "/x", target: "/x", body: otherProjectsLongS, guard: g.ProjectsInBody("projectNames"), wantCode: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := serve(t, tc.method, tc.route, tc.target, tc.body, false, tc.guard)

			if got.Code != tc.wantCode || got.Reached {
				t.Errorf("got %d reached=%v, want %d and the handler not run", got.Code, got.Reached, tc.wantCode)
			}
		})
	}
}

func TestBlueprintPatchKeepsHandWrittenPlans(t *testing.T) {
	stored := models.PipelinePlan{{{Plugin: "gitextractor", Options: map[string]interface{}{"url": "https://x"}}}}
	storedJSON, _ := json.Marshal(stored)
	cases := []struct {
		name      string
		principal *access.Principal
		plans     *BlueprintPlans
		body      string
		wantCode  int
		wantErr   string
	}{
		{name: "the stored plans sent back unchanged", principal: editor, plans: &BlueprintPlans{Mode: "NORMAL", BeforePlan: stored}, body: `{"name":"x","beforePlan":` + string(storedJSON) + `,"afterPlan":[[]]}`, wantCode: http.StatusNoContent},
		{name: "empty plans in any form", principal: editor, plans: &BlueprintPlans{Mode: "NORMAL"}, body: `{"beforePlan":null,"afterPlan":[[]]}`, wantCode: http.StatusNoContent},
		{name: "a new beforePlan", principal: editor, plans: &BlueprintPlans{Mode: "NORMAL"}, body: `{"beforePlan":[[{"plugin":"org","options":{"projectName":"Theirs"}}]]}`, wantCode: http.StatusForbidden, wantErr: CodePlanAdminOnly},
		{name: "a changed afterPlan", principal: editor, plans: &BlueprintPlans{Mode: "NORMAL", AfterPlan: stored}, body: `{"afterPlan":[[{"plugin":"dora"}]]}`, wantCode: http.StatusForbidden, wantErr: CodePlanAdminOnly},
		{name: "an advanced blueprint", principal: editor, plans: &BlueprintPlans{Mode: "ADVANCED"}, body: `{"name":"x"}`, wantCode: http.StatusForbidden, wantErr: CodeAdvancedBlueprint},
		{name: "an admin changes the plans", principal: admin, plans: &BlueprintPlans{Mode: "ADVANCED"}, body: `{"beforePlan":[[{"plugin":"dora"}]]}`, wantCode: http.StatusNoContent},
		{name: "a null beforePlan that clears the stored one", principal: editor, plans: &BlueprintPlans{Mode: "NORMAL", BeforePlan: stored}, body: `{"beforePlan":null}`, wantCode: http.StatusForbidden, wantErr: CodePlanAdminOnly},
		{name: "a null afterPlan that clears the stored one", principal: editor, plans: &BlueprintPlans{Mode: "NORMAL", AfterPlan: stored}, body: `{"AfterPlan":null}`, wantCode: http.StatusForbidden, wantErr: CodePlanAdminOnly},
		{name: "a null projectName", principal: editor, plans: &BlueprintPlans{Mode: "NORMAL"}, body: `{"projectName":null}`, wantCode: http.StatusForbidden, wantErr: access.ErrCodeProjectForbidden},
		{name: "a projectName that is not a string", principal: editor, plans: &BlueprintPlans{Mode: "NORMAL"}, body: `{"projectName":5}`, wantCode: http.StatusBadRequest},
		{name: "a missing blueprint is left to the handler", principal: editor, body: `{"beforePlan":[[{"plugin":"dora"}]]}`, wantCode: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: map[string]bool{"Mine": true}},
				fakeOwners{projects: map[uint64]string{7: "Mine"}, plans: tc.plans})

			got := serve(t, http.MethodPatch, "/b/:id", "/b/7", tc.body, false, g.BlueprintPatch("id"))

			if got.Code != tc.wantCode || got.Reached != (tc.wantCode == http.StatusNoContent) {
				t.Fatalf("got %d %v reached=%v, want %d", got.Code, got.Body, got.Reached, tc.wantCode)
			}
			if tc.wantErr != "" && got.Body["code"] != tc.wantErr {
				t.Errorf("code = %v, want %s", got.Body["code"], tc.wantErr)
			}
		})
	}
}

func TestBlueprintCreate(t *testing.T) {
	cases := []struct {
		name        string
		principal   *access.Principal
		apiKey      bool
		contentType string
		body        string
		wantCode    int
		wantErr     string
	}{
		{name: "a normal blueprint", principal: editor, body: `{"name":"x","mode":"NORMAL","beforePlan":[[]]}`, wantCode: http.StatusNoContent},
		{name: "an advanced blueprint", principal: editor, body: `{"name":"x","mode":"ADVANCED","plan":[[{"plugin":"org"}]]}`, wantCode: http.StatusForbidden, wantErr: CodeAdvancedBlueprint},
		{name: "a beforePlan", principal: editor, body: `{"mode":"NORMAL","beforePlan":[[{"plugin":"org"}]]}`, wantCode: http.StatusForbidden, wantErr: CodePlanAdminOnly},
		{name: "an afterPlan", principal: editor, body: `{"mode":"NORMAL","afterPlan":[[{"plugin":"org"}]]}`, wantCode: http.StatusForbidden, wantErr: CodePlanAdminOnly},
		{name: "a body that is not JSON", principal: editor, contentType: "application/x-yaml", body: "mode: ADVANCED\n", wantCode: http.StatusBadRequest},
		{name: "one webhook", principal: editor, body: `{"projectName":"Mine","mode":"NORMAL","connections":[{"pluginName":"github","connectionId":1},{"pluginName":"webhook","connectionId":4}]}`, wantCode: http.StatusNoContent},
		{name: "two different webhooks", principal: editor, body: `{"projectName":"Mine","mode":"NORMAL","connections":[{"pluginName":"webhook","connectionId":4},{"pluginName":"webhook","connectionId":5}]}`, wantCode: http.StatusForbidden, wantErr: CodeWebhookLimit},
		{name: "the same webhook twice", principal: editor, body: `{"projectName":"Mine","mode":"NORMAL","connections":[{"pluginName":"webhook","connectionId":4},{"pluginName":"webhook","connectionId":4}]}`, wantCode: http.StatusNoContent},
		{name: "a webhook and a connection of another plugin with the same id", principal: editor, body: `{"projectName":"Mine","mode":"NORMAL","connections":[{"pluginName":"webhook","connectionId":4},{"pluginName":"github","connectionId":5}]}`, wantCode: http.StatusNoContent},
		{name: "an admin", principal: admin, body: `{"mode":"ADVANCED","beforePlan":[[{"plugin":"org"}]]}`, wantCode: http.StatusNoContent},
		{name: "an admin with two webhooks", principal: admin, body: `{"projectName":"Mine","mode":"NORMAL","connections":[{"pluginName":"webhook","connectionId":4},{"pluginName":"webhook","connectionId":5}]}`, wantCode: http.StatusNoContent},
		{name: "an API key", principal: editor, apiKey: true, body: `{"mode":"ADVANCED"}`, wantCode: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{}, fakeOwners{owner: "Mine"})
			contentType := tc.contentType
			if contentType == "" {
				contentType = "application/json"
			}

			got := serveAs(t, contentType, http.MethodPost, "/b", "/b", tc.body, tc.apiKey, g.BlueprintCreate())

			if got.Code != tc.wantCode || got.Reached != (tc.wantCode == http.StatusNoContent) {
				t.Fatalf("got %d %v reached=%v, want %d", got.Code, got.Body, got.Reached, tc.wantCode)
			}
			if tc.wantErr != "" && got.Body["code"] != tc.wantErr {
				t.Errorf("code = %v, want %s", got.Body["code"], tc.wantErr)
			}
		})
	}
}

func TestProjectsInBody(t *testing.T) {
	cases := []struct {
		name        string
		principal   *access.Principal
		contentType string
		body        string
		wantCode    int
	}{
		{name: "only my projects", principal: editor, body: `{"projectNames":["Mine"]}`, wantCode: http.StatusNoContent},
		{name: "the field in another case", principal: editor, body: `{"ProjectNames":["Theirs"]}`, wantCode: http.StatusForbidden},
		{name: "one project I cannot reach", principal: editor, body: `{"projectNames":["Mine","Theirs"]}`, wantCode: http.StatusForbidden},
		{name: "no projects", principal: editor, body: `{"teamName":"t"}`, wantCode: http.StatusNoContent},
		{name: "a list that is not names", principal: editor, body: `{"projectNames":"Mine"}`, wantCode: http.StatusBadRequest},
		{name: "a body that is not JSON", principal: editor, contentType: "application/x-yaml", body: "projectNames: [Theirs]\n", wantCode: http.StatusBadRequest},
		{name: "an admin", principal: admin, body: `{"projectNames":["Theirs"]}`, wantCode: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: map[string]bool{"Mine": true}}, fakeOwners{})
			contentType := tc.contentType
			if contentType == "" {
				contentType = "application/json"
			}

			got := serveAs(t, contentType, http.MethodPost, "/c", "/c", tc.body, false, g.ProjectsInBody("projectNames"))

			if got.Code != tc.wantCode || got.Reached != (tc.wantCode == http.StatusNoContent) {
				t.Errorf("got %d %v reached=%v, want %d", got.Code, got.Body, got.Reached, tc.wantCode)
			}
		})
	}
}

func TestPrincipalLookupFailureIsNotAMissingSignIn(t *testing.T) {
	roles, _ := NewRoles(fakePrincipals{err: errors.Default.New("database down")})

	got := serve(t, http.MethodPost, "/x", "/x", "", false, roles.Writers())

	if got.Code != http.StatusInternalServerError || got.Reached {
		t.Fatalf("got %d reached=%v, want 500 and the handler not run", got.Code, got.Reached)
	}
	if message, _ := got.Body["message"].(string); strings.Contains(message, "authentication is required") {
		t.Errorf("message = %q, want one that does not blame a missing sign-in", message)
	}
}

// storedAt returns a StoredHost that finds every connection at the given host.
func storedAt(endpoint, proxy string) StoredHost {
	return func(uint64) (Host, bool, errors.Error) { return Host{Endpoint: endpoint, Proxy: proxy}, true, nil }
}

func TestConnectionHost(t *testing.T) {
	mine := &fakeProjects{reach: map[string]bool{"Mine": true}}
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		stored    StoredHost
		users     []string
		planUsers []string
		owner     string
		body      string
		want      int
		wantCode  string
	}{
		{name: "a new endpoint on an unused connection their project owns", principal: editor, stored: storedAt("https://api.example.com", ""), owner: "Mine", body: `{"endpoint":"https://other.example.com"}`, want: http.StatusNoContent},
		{name: "a new endpoint on an unused connection another project owns", principal: editor, stored: storedAt("https://api.example.com", ""), owner: "Theirs", body: `{"endpoint":"https://other.example.com"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "an editor sends the stored host", principal: editor, stored: storedAt("https://api.example.com", ""), users: []string{"Theirs"}, body: `{"endpoint":"https://api.example.com"}`, want: http.StatusNoContent},
		{name: "a trailing slash and spaces are not a change", principal: editor, stored: storedAt("https://api.example.com/", ""), users: []string{"Theirs"}, body: `{"endpoint":" https://api.example.com "}`, want: http.StatusNoContent},
		{name: "a new endpoint on a connection only their project uses", principal: editor, stored: storedAt("https://api.example.com", ""), owner: "Mine", users: []string{"Mine"}, body: `{"endpoint":"https://other.example.com"}`, want: http.StatusNoContent},
		{name: "a new endpoint on a connection no project uses", principal: editor, stored: storedAt("https://api.example.com", ""), body: `{"endpoint":"https://other.example.com"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "the stored endpoint on a connection no project uses", principal: editor, stored: storedAt("https://api.example.com", ""), body: `{"endpoint":"https://api.example.com"}`, want: http.StatusNoContent},
		{name: "an admin changes the host of a connection no project uses", principal: admin, stored: storedAt("https://api.example.com", ""), body: `{"endpoint":"https://other.example.com"}`, want: http.StatusNoContent},
		{name: "a new endpoint on a connection only a blueprint with no project uses", principal: editor, stored: storedAt("https://api.example.com", ""), owner: "Mine", users: []string{""}, body: `{"endpoint":"https://other.example.com"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "a new endpoint on a connection their project and a blueprint with no project use", principal: editor, stored: storedAt("https://api.example.com", ""), owner: "Mine", users: []string{"Mine", ""}, body: `{"endpoint":"https://other.example.com"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "an Editor of both projects with no owner", principal: editor, stored: storedAt("https://api.example.com", ""), users: []string{"Mine"}, body: `{"endpoint":"https://other.example.com"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "an Editor of a project that only uses it", principal: editor, stored: storedAt("https://api.example.com", ""), owner: "Theirs", users: []string{"Mine"}, body: `{"endpoint":"https://other.example.com"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "a new endpoint on a connection another project uses", principal: editor, stored: storedAt("https://api.example.com", ""), owner: "Mine", users: []string{"Mine", "Theirs"}, body: `{"endpoint":"https://attacker.example"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "a new proxy on a connection another project uses", principal: editor, stored: storedAt("", ""), owner: "Mine", users: []string{"Theirs"}, body: `{"proxy":"http://attacker.example:3128"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "a new endpoint on a connection that only another project's plan uses", principal: editor, stored: storedAt("https://api.example.com", ""), owner: "Mine", planUsers: []string{"Theirs"}, body: `{"endpoint":"https://other.example.com"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "a body with neither field", principal: editor, stored: storedAt("https://api.example.com", ""), users: []string{"Theirs"}, body: `{"name":"renamed","token":"new"}`, want: http.StatusNoContent},
		{name: "an empty body", principal: editor, stored: storedAt("https://api.example.com", ""), users: []string{"Theirs"}, body: ``, want: http.StatusNoContent},
		{name: "an admin changes the host", principal: admin, stored: storedAt("https://api.example.com", ""), users: []string{"Theirs"}, body: `{"endpoint":"https://other.example.com"}`, want: http.StatusNoContent},
		{name: "an API key changes the host", apiKey: true, stored: storedAt("https://api.example.com", ""), users: []string{"Theirs"}, body: `{"endpoint":"https://other.example.com"}`, want: http.StatusNoContent},
		{name: "the stored host can't be read", principal: editor, stored: func(uint64) (Host, bool, errors.Error) { return Host{}, false, errors.Default.New("db") }, owner: "Mine", users: []string{"Theirs"}, body: `{"endpoint":"https://api.example.com"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "the connection is not found", principal: editor, stored: func(uint64) (Host, bool, errors.Error) { return Host{}, false, nil }, owner: "Mine", users: []string{"Theirs"}, body: `{"endpoint":"https://api.example.com"}`, want: http.StatusForbidden, wantCode: CodeConnectionHostForbidden},
		{name: "a body that is not JSON", principal: editor, stored: storedAt("", ""), body: `{`, want: http.StatusBadRequest},
		{name: "keys that differ only in case", principal: editor, stored: storedAt("https://api.example.com", ""), body: `{"endpoint":"https://api.example.com","Endpoint":"https://attacker.example"}`, want: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, mine, fakeOwners{connectionProjects: tc.users, planProjects: tc.planUsers, owner: tc.owner})

			got := serve(t, http.MethodPatch, "/c/:connectionId", "/c/5", tc.body, tc.apiKey, g.ConnectionHost("github", "connectionId", tc.stored))

			code, _ := got.Body["code"].(string)
			if got.Code != tc.want || code != tc.wantCode || got.Reached != (tc.want == http.StatusNoContent) {
				t.Errorf("got %d code=%q reached=%v, want %d code=%q", got.Code, code, got.Reached, tc.want, tc.wantCode)
			}
		})
	}
}

func TestConnectionHostStopsOnAProjectLookupFailure(t *testing.T) {
	g := newGuard(t, editor, &fakeProjects{}, fakeOwners{err: errors.Default.New("db")})

	got := serve(t, http.MethodPatch, "/c/:connectionId", "/c/5", `{"endpoint":"https://x.example.com"}`, false,
		g.ConnectionHost("github", "connectionId", storedAt("https://api.example.com", "")))

	if got.Code != http.StatusInternalServerError || got.Reached {
		t.Errorf("got %d reached=%v, want 500 and the handler not run", got.Code, got.Reached)
	}
}

func TestScopes(t *testing.T) {
	mine := &fakeProjects{reach: map[string]bool{"Mine": true}}
	owners := fakeOwners{scopeProjects: map[string][]string{"own": {"Mine"}, "shared": {"Mine", "Theirs"}, "theirs": {"Theirs"}, "admins": {""}, "mixed": {"Mine", ""}}}
	find := func(ids ...string) ScopeFinder {
		return func(*gin.Context) (uint64, []string, error) { return 5, ids, nil }
	}
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		find      ScopeFinder
		want      int
		wantCode  string
	}{
		{name: "a new scope no project uses", principal: editor, find: find("new"), want: http.StatusNoContent},
		{name: "a scope only their project uses", principal: editor, find: find("own"), want: http.StatusNoContent},
		{name: "a scope another project uses too", principal: editor, find: find("shared"), want: http.StatusForbidden, wantCode: access.ErrCodeProjectForbidden},
		{name: "one shared scope among new ones", principal: editor, find: find("new", "own", "shared"), want: http.StatusForbidden, wantCode: access.ErrCodeProjectForbidden},
		{name: "a scope of another project", principal: editor, find: find("theirs"), want: http.StatusForbidden, wantCode: access.ErrCodeProjectForbidden},
		{name: "a scope of a blueprint with no project", principal: editor, find: find("admins"), want: http.StatusForbidden, wantCode: access.ErrCodeProjectForbidden},
		{name: "a scope of their project and of a blueprint with none", principal: editor, find: find("mixed"), want: http.StatusForbidden, wantCode: access.ErrCodeProjectForbidden},
		{name: "an admin changes a scope of a blueprint with no project", principal: admin, find: find("admins"), want: http.StatusNoContent},
		{name: "an admin changes a shared scope", principal: admin, find: find("shared"), want: http.StatusNoContent},
		{name: "an API key changes a shared scope", apiKey: true, find: find("shared"), want: http.StatusNoContent},
		{name: "the finder fails", principal: editor, find: func(*gin.Context) (uint64, []string, error) { return 0, nil, io.EOF }, want: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, mine, owners)

			got := serve(t, http.MethodPut, "/c/:connectionId/scopes", "/c/5/scopes", `{}`, tc.apiKey, g.Scopes("github", tc.find))

			code, _ := got.Body["code"].(string)
			if got.Code != tc.want || code != tc.wantCode || got.Reached != (tc.want == http.StatusNoContent) {
				t.Errorf("got %d code=%q reached=%v, want %d code=%q", got.Code, code, got.Reached, tc.want, tc.wantCode)
			}
		})
	}
}

func TestScopesStopsOnALookupFailure(t *testing.T) {
	g := newGuard(t, editor, &fakeProjects{}, fakeOwners{err: errors.Default.New("db")})

	got := serve(t, http.MethodPut, "/c/:connectionId/scopes", "/c/5/scopes", `{}`, false,
		g.Scopes("github", func(*gin.Context) (uint64, []string, error) { return 5, []string{"x"}, nil }))

	if got.Code != http.StatusInternalServerError || got.Reached {
		t.Errorf("got %d reached=%v, want 500 and the handler not run", got.Code, got.Reached)
	}
}

// TestConnectionHostRefusesAnIDThatIsNotANumber checks ids that the database would still match to a connection.
func TestConnectionHostRefusesAnIDThatIsNotANumber(t *testing.T) {
	cases := []struct {
		name   string
		route  string
		target string
	}{
		{name: "digits then letters", route: "/c/:connectionId", target: "/c/5abc"},
		{name: "a plus sign", route: "/c/:connectionId", target: "/c/+5"},
		{name: "no id", route: "/c", target: "/c"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, editor, &fakeProjects{}, fakeOwners{})

			got := serve(t, http.MethodPatch, tc.route, tc.target, `{"endpoint":"https://x.example.com"}`, false,
				g.ConnectionHost("github", "connectionId", storedAt("https://api.example.com", "")))

			if got.Code != http.StatusBadRequest || got.Reached {
				t.Errorf("got %d reached=%v, want 400 and the handler not run", got.Code, got.Reached)
			}
		})
	}
}
