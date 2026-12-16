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
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/shared"
)

func TestConnectionOwner(t *testing.T) {
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		owner     string
		users     []string
		id        string
		err       errors.Error
		want      int
	}{
		{name: "an editor of the owner", principal: editor, owner: "Mine", id: "5", want: http.StatusNoContent},
		{name: "a viewer of the owner", principal: viewer, owner: "Mine", id: "5", want: http.StatusNoContent},
		{name: "an owner they do not reach", principal: editor, owner: "Theirs", id: "5", want: http.StatusNotFound},
		{name: "no owner", principal: editor, id: "5", want: http.StatusNotFound},
		{name: "a project that only uses it", principal: editor, owner: "Theirs", users: []string{"Mine"}, id: "5", want: http.StatusNotFound},
		{name: "an id that is not a number", principal: editor, owner: "Mine", id: "5abc", want: http.StatusNotFound},
		{name: "a failed lookup", principal: editor, id: "5", err: errors.Default.New("db"), want: http.StatusInternalServerError},
		{name: "an admin", principal: admin, id: "5", want: http.StatusNoContent},
		{name: "an API key", apiKey: true, id: "5", want: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: map[string]bool{"Mine": true}}, fakeOwners{owner: tc.owner, connectionProjects: tc.users, err: tc.err})

			got := serve(t, http.MethodGet, "/c/:connectionId", "/c/"+tc.id, "", tc.apiKey, g.ConnectionOwner("github", "connectionId"))

			if got.Code != tc.want || got.Reached != (tc.want == http.StatusNoContent) {
				t.Fatalf("got %d %v reached=%v, want %d", got.Code, got.Body, got.Reached, tc.want)
			}
			if tc.want == http.StatusNotFound && (got.Body["message"] != connectionNotFoundMessage || got.Body["code"] != nil) {
				t.Errorf("body = %v, want the plain not-found body", got.Body)
			}
		})
	}
}

func TestCreateConnection(t *testing.T) {
	cases := []struct {
		name        string
		principal   *access.Principal
		apiKey      bool
		contentType string
		body        string
		want        int
		wantCode    string
	}{
		{name: "their project", principal: editor, body: `{"name":"x","projectName":"Mine"}`, want: http.StatusNoContent},
		{name: "another project", principal: editor, body: `{"projectName":"Theirs"}`, want: http.StatusForbidden, wantCode: access.ErrCodeProjectForbidden},
		{name: "no projectName", principal: editor, body: `{"name":"x"}`, want: http.StatusBadRequest, wantCode: CodeConnectionProjectRequired},
		{name: "an empty projectName", principal: editor, body: `{"projectName":""}`, want: http.StatusBadRequest, wantCode: CodeConnectionProjectRequired},
		{name: "no body", principal: editor, body: ``, want: http.StatusBadRequest, wantCode: CodeConnectionProjectRequired},
		{name: "a body that is not JSON", principal: editor, body: `{`, want: http.StatusBadRequest},
		{name: "a multipart body", principal: editor, contentType: "multipart/form-data; boundary=x", body: `{"projectName":"Mine"}`, want: http.StatusBadRequest},
		{name: "keys that differ only in case", principal: editor, body: `{"projectName":"Mine","ProjectName":"Theirs"}`, want: http.StatusBadRequest},
		{name: "an admin without one", principal: admin, body: `{}`, want: http.StatusNoContent},
		{name: "an API key without one", apiKey: true, body: `{}`, want: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: map[string]bool{"Mine": true}}, fakeOwners{})
			contentType := tc.contentType
			if contentType == "" {
				contentType = "application/json"
			}

			got := serveAs(t, contentType, http.MethodPost, "/c", "/c", tc.body, tc.apiKey, g.CreateConnection("github"))

			code, _ := got.Body["code"].(string)
			if got.Code != tc.want || code != tc.wantCode || got.Reached != (tc.want == http.StatusNoContent) {
				t.Errorf("got %d code=%q reached=%v, want %d code=%q", got.Code, code, got.Reached, tc.want, tc.wantCode)
			}
		})
	}
}

func TestCreateConnectionLimitsWebhooks(t *testing.T) {
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		plugin    string
		project   string
		owned     map[string][]uint64
		want      int
		wantCode  string
	}{
		{name: "the first webhook of the project", principal: editor, plugin: "webhook", project: "Mine", owned: map[string][]uint64{"Theirs": {4}}, want: http.StatusNoContent},
		{name: "a second webhook", principal: editor, plugin: "webhook", project: "Mine", owned: map[string][]uint64{"Mine": {4}}, want: http.StatusForbidden, wantCode: CodeWebhookLimit},
		{name: "a second webhook, with the project spelled otherwise", principal: editor, plugin: "webhook", project: "mine", owned: map[string][]uint64{"Mine": {4}}, want: http.StatusForbidden, wantCode: CodeWebhookLimit},
		{name: "a second connection of another plugin", principal: editor, plugin: "github", project: "Mine", owned: map[string][]uint64{"Mine": {4}}, want: http.StatusNoContent},
		{name: "a project they do not reach", principal: editor, plugin: "webhook", project: "Theirs", want: http.StatusForbidden, wantCode: access.ErrCodeProjectForbidden},
		{name: "an admin", principal: admin, plugin: "webhook", project: "Mine", owned: map[string][]uint64{"Mine": {4}}, want: http.StatusNoContent},
		{name: "an API key", apiKey: true, plugin: "webhook", project: "Mine", owned: map[string][]uint64{"Mine": {4}}, want: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: map[string]bool{"Mine": true, "mine": true}},
				fakeOwners{storedNames: map[string]string{"mine": "Mine"}, owned: tc.owned})

			got := serve(t, http.MethodPost, "/c", "/c", `{"projectName":"`+tc.project+`"}`, tc.apiKey, g.CreateConnection(tc.plugin))

			code, _ := got.Body["code"].(string)
			if got.Code != tc.want || code != tc.wantCode || got.Reached != (tc.want == http.StatusNoContent) {
				t.Errorf("got %d code=%q reached=%v, want %d code=%q", got.Code, code, got.Reached, tc.want, tc.wantCode)
			}
		})
	}
}

func TestConnectionUser(t *testing.T) {
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		owner     string
		users     []string
		id        string
		err       errors.Error
		want      int
	}{
		{name: "an Editor of the owner", principal: editor, owner: "Mine", id: "5", want: http.StatusNoContent},
		{name: "an Editor of a project that uses it", principal: editor, owner: "Theirs", users: []string{"Theirs", "Mine"}, id: "5", want: http.StatusNoContent},
		{name: "a Viewer of a project that uses it", principal: viewer, owner: "Theirs", users: []string{"Mine"}, id: "5", want: http.StatusNoContent},
		{name: "unowned, used by their project", principal: editor, users: []string{"Mine"}, id: "5", want: http.StatusNoContent},
		{name: "used only by another project", principal: editor, owner: "Theirs", users: []string{"Theirs"}, id: "5", want: http.StatusNotFound},
		{name: "used by a blueprint with no project", principal: editor, owner: "Theirs", users: []string{""}, id: "5", want: http.StatusNotFound},
		{name: "an id that is not a number", principal: editor, owner: "Mine", id: "5abc", want: http.StatusNotFound},
		{name: "a failed lookup", principal: editor, id: "5", err: errors.Default.New("db"), want: http.StatusInternalServerError},
		{name: "an admin", principal: admin, owner: "Theirs", id: "5", want: http.StatusNoContent},
		{name: "an API key", apiKey: true, owner: "Theirs", id: "5", want: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: map[string]bool{"Mine": true}},
				fakeOwners{owner: tc.owner, connectionProjects: tc.users, err: tc.err})

			got := serve(t, http.MethodGet, "/c/:connectionId", "/c/"+tc.id, "", tc.apiKey, g.ConnectionUser("github", "connectionId"))

			if got.Code != tc.want || got.Reached != (tc.want == http.StatusNoContent) {
				t.Fatalf("got %d %v reached=%v, want %d", got.Code, got.Body, got.Reached, tc.want)
			}
		})
	}
}

func TestReachedConnectionScope(t *testing.T) {
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		all       bool
		wantAll   bool
		wantIDs   int
	}{
		{name: "an editor", principal: editor, wantIDs: 3},
		{name: "an admin", principal: admin, all: true, wantAll: true},
		{name: "an API key", apiKey: true, wantAll: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: map[string]bool{"Mine": true}, all: tc.all},
				fakeOwners{owned: map[string][]uint64{"Mine": {1, 2}, "Theirs": {3}}, used: map[string][]uint64{"Mine": {2, 4}}})
			var scope shared.ConnectionScope
			read := func(c *gin.Context) { scope = shared.GetConnectionScope(c); c.Next() }

			got := serve(t, http.MethodGet, "/c", "/c", "", tc.apiKey, g.ReachedConnectionScope("github"), read)

			if got.Code != http.StatusNoContent || scope.All != tc.wantAll || len(scope.IDs) != tc.wantIDs || scope.Allows(3) != tc.wantAll {
				t.Errorf("got %d scope=%+v, want all=%v and %d ids", got.Code, scope, tc.wantAll, tc.wantIDs)
			}
			if !scope.Owns(1) || !scope.Owns(2) || scope.Owns(4) != tc.wantAll {
				t.Errorf("owned = %+v, want 1 and 2 only unless all", scope)
			}
		})
	}
}

func TestBlueprintConnectionsMustBelongToTheProject(t *testing.T) {
	mine := Connection{PluginName: "github", ConnectionId: 1}
	theirs := Connection{PluginName: "github", ConnectionId: 2}
	unowned := Connection{PluginName: "github", ConnectionId: 3}
	owners := map[Connection]string{mine: "Mine", theirs: "Mine2", unowned: ""}
	const create, patch = http.MethodPost, http.MethodPatch
	cases := []struct {
		name     string
		method   string
		existing []Connection
		body     string
		want     int
		wantCode string // CodeConnectionNotInProject when a 403 names none
		stored   map[string]string
	}{
		{name: "create with the project's own", method: create, body: `{"projectName":"Mine","connections":[{"pluginName":"github","connectionId":1}]}`, want: http.StatusNoContent},
		{name: "create with the project's own, where the database ignores case", method: create, body: `{"projectName":"mine","connections":[{"pluginName":"github","connectionId":1}]}`, stored: map[string]string{"mine": "Mine"}, want: http.StatusNoContent},
		{name: "create with the connection of a project whose name differs in case", method: create, body: `{"projectName":"mine","connections":[{"pluginName":"github","connectionId":1}]}`, want: http.StatusForbidden},
		{name: "move and add, where the database ignores case", method: patch, body: `{"projectName":"mine2","connections":[{"pluginName":"github","connectionId":2}]}`, stored: map[string]string{"mine2": "Mine2"}, want: http.StatusNoContent},
		{name: "create with a scope of a blueprint with no project", method: create, body: `{"projectName":"Mine","connections":[{"pluginName":"github","connectionId":1,"scopes":[{"scopeId":"admins"}]}]}`, want: http.StatusForbidden, wantCode: CodeScopeInOtherProject},
		{name: "an empty project owns nothing", method: create, body: `{"projectName":"","connections":[{"pluginName":"github","connectionId":3}]}`, want: http.StatusForbidden},
		{name: "create with a scope another project collects", method: create, body: `{"projectName":"Mine","connections":[{"pluginName":"github","connectionId":1,"scopes":[{"scopeId":"taken"}]}]}`, want: http.StatusForbidden, wantCode: CodeScopeInOtherProject},
		{name: "create with a new scope", method: create, body: `{"projectName":"Mine","connections":[{"pluginName":"github","connectionId":1,"scopes":[{"scopeId":"new"}]}]}`, want: http.StatusNoContent},
		{name: "create with another project's", method: create, body: `{"projectName":"Mine","connections":[{"pluginName":"github","connectionId":2}]}`, want: http.StatusForbidden},
		{name: "create with an unowned one", method: create, body: `{"projectName":"Mine","connections":[{"pluginName":"github","connectionId":3}]}`, want: http.StatusForbidden},
		{name: "create with claude_otel", method: create, body: `{"projectName":"Mine","connections":[{"pluginName":"claude_otel","connectionId":9}]}`, want: http.StatusNoContent},
		{name: "add the project's own", method: patch, body: `{"connections":[{"pluginName":"github","connectionId":1}]}`, want: http.StatusNoContent},
		{name: "add another project's", method: patch, body: `{"connections":[{"pluginName":"github","connectionId":2}]}`, want: http.StatusForbidden},
		{name: "add an unowned one", method: patch, body: `{"connections":[{"pluginName":"github","connectionId":3}]}`, want: http.StatusForbidden},
		{name: "keep one an admin added", method: patch, existing: []Connection{theirs}, body: `{"connections":[{"pluginName":"github","connectionId":2}]}`, want: http.StatusNoContent},
		{name: "add claude_otel", method: patch, body: `{"connections":[{"pluginName":"claude_otel","connectionId":9}]}`, want: http.StatusNoContent},
		{name: "move and add the old project's", method: patch, body: `{"projectName":"Mine2","connections":[{"pluginName":"github","connectionId":1}]}`, want: http.StatusForbidden},
		{name: "move and add the new project's", method: patch, body: `{"projectName":"Mine2","connections":[{"pluginName":"github","connectionId":2}]}`, want: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, editor, &fakeProjects{reach: map[string]bool{"Mine": true, "mine": true, "Mine2": true, "mine2": true}},
				fakeOwners{projects: map[uint64]string{7: "Mine"}, connections: tc.existing, ownerOf: owners,
					storedNames: tc.stored, scopeProjects: map[string][]string{"taken": {"Theirs"}, "admins": {""}}})
			check, route, target := g.BlueprintCreate(), "/b", "/b"
			if tc.method == patch {
				check, route, target = g.BlueprintPatch("id"), "/b/:id", "/b/7"
			}

			got := serve(t, tc.method, route, target, tc.body, false, check)

			if got.Code != tc.want || got.Reached != (tc.want == http.StatusNoContent) {
				t.Fatalf("got %d %v, want %d", got.Code, got.Body, tc.want)
			}
			if tc.want == http.StatusForbidden {
				wantCode := tc.wantCode
				if wantCode == "" {
					wantCode = CodeConnectionNotInProject
				}
				if got.Body["code"] != wantCode {
					t.Errorf("code = %v, want %s", got.Body["code"], wantCode)
				}
			}
		})
	}
}

func TestBlueprintPatchKeepsScopesToOneProject(t *testing.T) {
	mine := Connection{PluginName: "github", ConnectionId: 1}
	theirs := Connection{PluginName: "github", ConnectionId: 2}
	unowned := Connection{PluginName: "github", ConnectionId: 3}
	otel := Connection{PluginName: "claude_otel", ConnectionId: 9}
	existing := []Connection{mine, theirs, unowned, otel}
	stored := []BlueprintScope{{Connection: mine, ScopeId: "m"}, {Connection: theirs, ScopeId: "s"}, {Connection: theirs, ScopeId: "t"}, {Connection: unowned, ScopeId: "u"}, {Connection: theirs, ScopeId: "42"}, {Connection: theirs, ScopeId: "1234567890123"}}
	const keepTheirs = `{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"s"},{"scopeId":"t"}]}`
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		body      string
		want      int
		wantCode  string
	}{
		{name: "send every scope back", principal: editor, body: `{"name":"x","connections":[` + keepTheirs + `]}`, want: http.StatusNoContent},
		{name: "drop one scope", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"s"}]}]}`, want: http.StatusNoContent},
		{name: "scopes null", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":null}]}`, want: http.StatusNoContent},
		{name: "detach it", principal: editor, body: `{"connections":[]}`, want: http.StatusNoContent},
		{name: "a new scope of another project's", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"s"},{"scopeId":"new"}]}]}`, want: http.StatusNoContent},
		{name: "a new scope of an unowned one", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":3,"scopes":[{"scopeId":"new"}]}]}`, want: http.StatusNoContent},
		{name: "a scope stored under another connection", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":3,"scopes":[{"scopeId":"s"}]}]}`, want: http.StatusForbidden, wantCode: CodeScopeInOtherProject},
		{name: "a new scope in a second entry", principal: editor, body: `{"connections":[` + keepTheirs + `,{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"new"}]}]}`, want: http.StatusNoContent},
		{name: "a scope id in another case", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"S"}]}]}`, want: http.StatusNoContent},
		{name: "keys in another case", principal: editor, body: `{"Connections":[{"PluginName":"github","ConnectionId":2,"Scopes":[{"ScopeID":"new"}]}]}`, want: http.StatusNoContent},
		{name: "a new scope of the project's own", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":1,"scopes":[{"scopeId":"new"}]}]}`, want: http.StatusNoContent},
		{name: "claude_otel", principal: editor, body: `{"connections":[{"pluginName":"claude_otel","connectionId":9,"scopes":[{"scopeId":"new"}]}]}`, want: http.StatusNoContent},
		{name: "move and keep scopes", principal: editor, body: `{"projectName":"Mine2","connections":[{"pluginName":"github","connectionId":1,"scopes":[{"scopeId":"m"}]}]}`, want: http.StatusNoContent},
		{name: "move and grow the old project's", principal: editor, body: `{"projectName":"Mine2","connections":[{"pluginName":"github","connectionId":1,"scopes":[{"scopeId":"new"}]}]}`, want: http.StatusNoContent},
		{name: "a scope id that is a number", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":7}]}]}`, want: http.StatusNoContent},
		{name: "a number equal to a stored scope", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":42}]}]}`, want: http.StatusNoContent},
		{name: "a large number equal to a stored scope", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":1234567890123}]}]}`, want: http.StatusNoContent},
		{name: "a null scope id on the project's own", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":1,"scopes":[{"scopeId":null}]}]}`, want: http.StatusNoContent},
		{name: "a scope id that is an object", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":{}}]}]}`, want: http.StatusBadRequest},
		{name: "a scope id that is a boolean", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":true}]}]}`, want: http.StatusBadRequest},
		{name: "another project's scope on connection 1", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":1,"scopes":[{"scopeId":"taken"}]}]}`, want: http.StatusForbidden, wantCode: CodeScopeInOtherProject},
		{name: "another project's scope on connection 2", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"taken"}]}]}`, want: http.StatusForbidden, wantCode: CodeScopeInOtherProject},
		{name: "another project's scope on connection 3", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":3,"scopes":[{"scopeId":"taken"}]}]}`, want: http.StatusForbidden, wantCode: CodeScopeInOtherProject},
		{name: "a scope of a blueprint with no project", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"admins"}]}]}`, want: http.StatusForbidden, wantCode: CodeScopeInOtherProject},
		{name: "a scope of a project whose name differs in case", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"twin"}]}]}`, want: http.StatusForbidden, wantCode: CodeScopeInOtherProject},
		{name: "a scope their project collects", principal: editor, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"own"}]}]}`, want: http.StatusNoContent},
		{name: "an admin adds another project's scope", principal: admin, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"taken"}]}]}`, want: http.StatusNoContent},
		{name: "an API key adds another project's scope", principal: editor, apiKey: true, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"taken"}]}]}`, want: http.StatusNoContent},
		{name: "an admin", principal: admin, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"new"}]}]}`, want: http.StatusNoContent},
		{name: "an API key", principal: editor, apiKey: true, body: `{"connections":[{"pluginName":"github","connectionId":2,"scopes":[{"scopeId":"new"}]}]}`, want: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: map[string]bool{"Mine": true, "Mine2": true}}, fakeOwners{
				projects: map[uint64]string{7: "Mine"}, connections: existing, scopes: stored,
				ownerOf:       map[Connection]string{mine: "Mine", theirs: "Theirs", unowned: ""},
				scopeProjects: map[string][]string{"taken": {"Theirs"}, "own": {"Mine"}, "twin": {"mine"}, "admins": {""}, "s": {"Mine", "Theirs"}},
			})

			got := serve(t, http.MethodPatch, "/b/:id", "/b/7", tc.body, tc.apiKey, g.BlueprintPatch("id"))

			if got.Code != tc.want || got.Reached != (tc.want == http.StatusNoContent) {
				t.Fatalf("got %d %v reached=%v, want %d", got.Code, got.Body, got.Reached, tc.want)
			}
			if code, _ := got.Body["code"].(string); code != tc.wantCode {
				t.Errorf("code = %q, want %q", code, tc.wantCode)
			}
		})
	}
}

func TestBlueprintScopeIDType(t *testing.T) {
	const payload = `{"connections":[{"pluginName":"github","connectionId":1,"scopes":[{"scopeId":{}}]}]}`
	cases := []struct {
		method, route, target string
		guard                 func(*Guard) gin.HandlerFunc
	}{
		{http.MethodPatch, "/b/:id", "/b/7", func(g *Guard) gin.HandlerFunc { return g.BlueprintPatch("id") }},
		{http.MethodPost, "/b", "/b", func(g *Guard) gin.HandlerFunc { return g.BlueprintCreate() }},
	}
	for _, tc := range cases {
		t.Run(tc.method, func(t *testing.T) {
			g := newGuard(t, editor, &fakeProjects{}, fakeOwners{})

			got := serve(t, tc.method, tc.route, tc.target, payload, false, tc.guard(g))

			if got.Code != http.StatusBadRequest || got.Body["message"] != scopeIDTypeMessage {
				t.Fatalf("got %d %v, want 400 %q", got.Code, got.Body, scopeIDTypeMessage)
			}
		})
	}
}
