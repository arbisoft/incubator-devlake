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
	"reflect"
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/changenotify"
)

type notice struct {
	kind   string
	change changenotify.Change
	id     uint64
	using  []string
}

type recordingNotifier struct{ got []notice }

func (r *recordingNotifier) ConnectionChanged(change changenotify.Change, id uint64) {
	r.got = append(r.got, notice{kind: "connection", change: change, id: id})
}

func (r *recordingNotifier) ScopeConfigChanged(change changenotify.Change, id uint64, using []string) {
	r.got = append(r.got, notice{kind: "scope-config", change: change, id: id, using: using})
}

const scopeConfigResource = "connections/:connectionId/scope-configs/:scopeConfigId"

var noticeActor = &access.Principal{Role: access.RoleEditor, Email: "e@example.com"}

func projectsHandler(names ...string) plugin.ApiResourceHandler {
	return func(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
		out := &models.ProjectScopeOutput{}
		for _, name := range names {
			out.Projects = append(out.Projects, models.ProjectScope{Name: name})
		}
		return &plugin.ApiResourceOutput{Body: out}, nil
	}
}

func TestChangeNoticesAfter(t *testing.T) {
	resources := map[string]map[string]map[string]plugin.ApiResourceHandler{
		"github":      {scopeConfigProjectsResource: {http.MethodGet: projectsHandler("A", "", "B")}},
		"azuredevops": {pythonScopeConfigProjectsResource: {http.MethodGet: projectsHandler("C")}},
	}
	cases := []struct {
		name     string
		resource string
		method   string
		params   map[string]string
		output   *plugin.ApiResourceOutput
		plugin   string
		want     []notice
	}{
		{name: "a connection edit with a name", resource: connectionResource, method: http.MethodPatch, params: map[string]string{"connectionId": "4"},
			output: &plugin.ApiResourceOutput{Body: map[string]interface{}{"name": "Main", "token": "secret-token"}}, plugin: "github",
			want: []notice{{kind: "connection", id: 4, change: changenotify.Change{Actor: noticeActor, ChangedBy: "e@example.com", Plugin: "github", Name: "Main"}}}},
		{name: "a connection edit with no name falls back to the id", resource: connectionResource, method: http.MethodPatch, params: map[string]string{"connectionId": "4"},
			output: &plugin.ApiResourceOutput{Body: map[string]interface{}{"endpoint": "x"}}, plugin: "github",
			want: []notice{{kind: "connection", id: 4, change: changenotify.Change{Actor: noticeActor, ChangedBy: "e@example.com", Plugin: "github", Name: "#4"}}}},
		{name: "a connection id that is not a number sends nothing", resource: connectionResource, method: http.MethodPatch, params: map[string]string{"connectionId": "x"}, plugin: "github"},
		{name: "a scope config edit asks the plugin for its projects", resource: scopeConfigResource, method: http.MethodPatch, params: map[string]string{"scopeConfigId": "9"},
			output: &plugin.ApiResourceOutput{Body: map[string]interface{}{"name": "Default"}}, plugin: "github",
			want: []notice{{kind: "scope-config", id: 9, using: []string{"A", "B"}, change: changenotify.Change{Actor: noticeActor, ChangedBy: "e@example.com", Plugin: "github", Name: "Default"}}}},
		{name: "a scope config of a plugin without the projects route", resource: scopeConfigResource, method: http.MethodPatch, params: map[string]string{"scopeConfigId": "9"}, plugin: "jira",
			want: []notice{{kind: "scope-config", id: 9, change: changenotify.Change{Actor: noticeActor, ChangedBy: "e@example.com", Plugin: "jira", Name: "#9"}}}},
		{name: "a scope config id that is not a number sends nothing", resource: scopeConfigResource, method: http.MethodPatch, params: map[string]string{"scopeConfigId": "x"}, plugin: "github"},
		{name: "a python scope config edit", resource: "connections/:connectionId/scope-configs/:id", method: http.MethodPatch, params: map[string]string{"id": "9"}, plugin: "azuredevops",
			want: []notice{{kind: "scope-config", id: 9, using: []string{"C"}, change: changenotify.Change{Actor: noticeActor, ChangedBy: "e@example.com", Plugin: "azuredevops", Name: "#9"}}}},
		{name: "a wildcard scope config edit", resource: "connections/:connectionId/scope-configs/*scopeConfigId", method: http.MethodPatch, params: map[string]string{"scopeConfigId": "/9"}, plugin: "github",
			want: []notice{{kind: "scope-config", id: 9, using: []string{"A", "B"}, change: changenotify.Change{Actor: noticeActor, ChangedBy: "e@example.com", Plugin: "github", Name: "#9"}}}},
		{name: "the scope config list sends nothing", resource: "connections/:connectionId/scope-configs", method: http.MethodPatch, params: map[string]string{"connectionId": "4"}, plugin: "github"},
		{name: "a create sends nothing", resource: connectionResource, method: http.MethodPost, params: map[string]string{"connectionId": "4"}, plugin: "github"},
		{name: "a delete sends nothing", resource: connectionResource, method: http.MethodDelete, params: map[string]string{"connectionId": "4"}, plugin: "github"},
		{name: "another resource sends nothing", resource: "connections/:connectionId/test", method: http.MethodPatch, params: map[string]string{"connectionId": "4"}, plugin: "github"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recordingNotifier{}
			n := &changeNotices{notifier: rec, resources: resources}

			n.after(noticeActor, tc.plugin, tc.resource, tc.method, &plugin.ApiResourceInput{Params: tc.params}, tc.output)

			if !reflect.DeepEqual(rec.got, tc.want) {
				t.Errorf("notices = %+v, want %+v", rec.got, tc.want)
			}
		})
	}
}

func TestNilChangeNoticesDoNothing(t *testing.T) {
	var n *changeNotices

	n.after(noticeActor, "github", connectionResource, http.MethodPatch, &plugin.ApiResourceInput{Params: map[string]string{"connectionId": "1"}}, nil)
}

func TestScopeConfigProjectsGivesNoneWhenThePluginCallFails(t *testing.T) {
	failing := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
		return nil, errors.Default.New("boom")
	}
	wrongBody := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
		return &plugin.ApiResourceOutput{Body: "not a scope list"}, nil
	}
	noOutput := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) { return nil, nil }
	for name, handler := range map[string]plugin.ApiResourceHandler{"error": failing, "wrong body": wrongBody, "no output": noOutput} {
		t.Run(name, func(t *testing.T) {
			n := &changeNotices{resources: map[string]map[string]map[string]plugin.ApiResourceHandler{
				"github": {scopeConfigProjectsResource: {http.MethodGet: handler}},
			}}

			if got := n.scopeConfigProjects("github", "1"); len(got) != 0 {
				t.Errorf("scopeConfigProjects() = %q, want none", got)
			}
		})
	}
}

func TestProjectsOfScopeConfig(t *testing.T) {
	resources := func(handler plugin.ApiResourceHandler) map[string]map[string]plugin.ApiResourceHandler {
		return map[string]map[string]plugin.ApiResourceHandler{scopeConfigProjectsResource: {http.MethodGet: handler}}
	}
	t.Run("a blueprint with no project is an empty name", func(t *testing.T) {
		names, known, err := projectsOfScopeConfig(resources(projectsHandler("A", "")), "github", "1")

		if err != nil || !known || !reflect.DeepEqual(names, []string{"A", ""}) {
			t.Fatalf("got %q known=%v err=%v", names, known, err)
		}
	})
	t.Run("no route", func(t *testing.T) {
		_, known, err := projectsOfScopeConfig(nil, "plane", "1")

		if err != nil || known {
			t.Fatalf("got known=%v err=%v", known, err)
		}
	})
	t.Run("a wrong body", func(t *testing.T) {
		wrongBody := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
			return &plugin.ApiResourceOutput{Body: "not a scope list"}, nil
		}

		_, known, err := projectsOfScopeConfig(resources(wrongBody), "github", "1")

		if err != nil || known {
			t.Fatalf("got known=%v err=%v", known, err)
		}
	})
	t.Run("a failing handler", func(t *testing.T) {
		failing := func(*plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
			return nil, errors.Default.New("boom")
		}

		_, _, err := projectsOfScopeConfig(resources(failing), "github", "1")

		if err == nil {
			t.Fatal("want the handler's error")
		}
	})
}

func TestDisplayNameReadsOnlyTheName(t *testing.T) {
	type connection struct {
		Name  string `json:"name"`
		Token string `json:"token"`
	}
	cases := []struct {
		name   string
		output *plugin.ApiResourceOutput
		want   string
	}{
		{name: "nil output"},
		{name: "nil body", output: &plugin.ApiResourceOutput{}},
		{name: "a struct body", output: &plugin.ApiResourceOutput{Body: &connection{Name: "Main", Token: "secret"}}, want: "Main"},
		{name: "a map body", output: &plugin.ApiResourceOutput{Body: map[string]interface{}{"name": "Main"}}, want: "Main"},
		{name: "a body without a name", output: &plugin.ApiResourceOutput{Body: map[string]interface{}{"token": "secret"}}},
		{name: "a body that is not an object", output: &plugin.ApiResourceOutput{Body: []string{"a"}}},
		{name: "a body that cannot be encoded", output: &plugin.ApiResourceOutput{Body: make(chan int)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := displayName(tc.output); got != tc.want {
				t.Errorf("displayName() = %q, want %q", got, tc.want)
			}
		})
	}
}
