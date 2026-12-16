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
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/impls/logruslog"
)

type savedOwner struct {
	plugin  string
	id      uint64
	project string
}

type fakeOwnerStore struct {
	saved []savedOwner
	err   errors.Error
}

func (f *fakeOwnerStore) FindProjectName(name string) (string, errors.Error) {
	if name != "mine" && name != "Mine" {
		return "", errors.BadInput.New("project not found")
	}
	return "Mine", nil
}

func (f *fakeOwnerStore) SetConnectionOwner(pluginName string, id uint64, project string) errors.Error {
	f.saved = append(f.saved, savedOwner{pluginName, id, project})
	return f.err
}

func newTestOwners(t *testing.T, store connectionOwnerStore) *connectionOwners {
	t.Helper()
	owners, err := newConnectionOwners(store, logruslog.Global, func(string, uint64) errors.Error { return nil })
	if err != nil {
		t.Fatalf("newConnectionOwners() error = %v", err)
	}
	return owners
}

// nameOf reads an owner that before returned, where nil and "" both save none for a new connection.
func nameOf(owner *string) string {
	if owner == nil {
		return ""
	}
	return *owner
}

func TestConnectionOwnersBeforeAChange(t *testing.T) {
	mine, none := "Mine", ""
	cases := []struct {
		name       string
		notAdmin   bool
		plugin     string
		body       map[string]interface{}
		want       *string
		wantStatus int
		left       int
	}{
		{name: "another project", plugin: "github", body: map[string]interface{}{"name": "x", "projectName": "mine"}, want: &mine, left: 1},
		{name: "no project", plugin: "github", body: map[string]interface{}{"projectName": ""}, want: &none},
		{name: "a null project", plugin: "github", body: map[string]interface{}{"projectName": nil}, want: &none},
		{name: "a body that does not name one", plugin: "github", body: map[string]interface{}{"name": "x"}, left: 1},
		{name: "an unknown project", plugin: "github", body: map[string]interface{}{"projectName": "nope"}, wantStatus: http.StatusBadRequest},
		{name: "someone who is no admin", notAdmin: true, plugin: "github", body: map[string]interface{}{"ProjectName": "mine"}, wantStatus: http.StatusForbidden},
		{name: "someone who is no admin, without a project", notAdmin: true, plugin: "github", body: map[string]interface{}{"name": "x"}, left: 1},
		{name: "claude_otel keeps its body", notAdmin: true, plugin: "claude_otel", body: map[string]interface{}{"projectName": "nope"}, left: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			owners := newTestOwners(t, &fakeOwnerStore{})

			got, err := owners.before(tc.plugin, connectionResource, http.MethodPatch, &plugin.ApiResourceInput{Body: tc.body, IsCustomerAdmin: !tc.notAdmin})

			if tc.wantStatus != 0 {
				if err == nil || err.GetType().GetHttpCode() != tc.wantStatus {
					t.Fatalf("before() error = %v, want status %d", err, tc.wantStatus)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("before() = %v, %v, want %v", got, err, tc.want)
			}
			if len(tc.body) != tc.left {
				t.Errorf("body = %v, want %d fields", tc.body, tc.left)
			}
		})
	}
}

func TestConnectionOwnersBefore(t *testing.T) {
	cases := []struct {
		name    string
		plugin  string
		body    map[string]interface{}
		want    string
		wantErr bool
		left    int
	}{
		{name: "takes the project out of the body", plugin: "github", body: map[string]interface{}{"name": "x", "projectName": "mine"}, want: "Mine", left: 1},
		{name: "in any case", plugin: "github", body: map[string]interface{}{"ProjectName": "Mine"}, want: "Mine"},
		{name: "no project", plugin: "github", body: map[string]interface{}{"name": "x"}, left: 1},
		{name: "a null project", plugin: "github", body: map[string]interface{}{"projectName": nil}},
		{name: "an unknown project", plugin: "github", body: map[string]interface{}{"projectName": "nope"}, wantErr: true},
		{name: "not a string", plugin: "github", body: map[string]interface{}{"projectName": 4}, wantErr: true},
		{name: "claude_otel keeps its body", plugin: "claude_otel", body: map[string]interface{}{"projectName": "nope"}, left: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			owners := newTestOwners(t, &fakeOwnerStore{})

			got, err := owners.before(tc.plugin, connectionsResource, http.MethodPost, &plugin.ApiResourceInput{Body: tc.body})

			if (err != nil) != tc.wantErr || nameOf(got) != tc.want {
				t.Fatalf("before() = %q, %v, want %q (error %v)", nameOf(got), err, tc.want, tc.wantErr)
			}
			if err != nil && err.GetType().GetHttpCode() != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", err.GetType().GetHttpCode())
			}
			if err == nil && len(tc.body) != tc.left {
				t.Errorf("body = %v, want %d fields", tc.body, tc.left)
			}
		})
	}
}

func TestConnectionOwnersAfter(t *testing.T) {
	created := &plugin.ApiResourceOutput{Body: map[string]interface{}{"id": 7}, Status: http.StatusCreated}
	cases := []struct {
		name     string
		plugin   string
		method   string
		resource string
		output   *plugin.ApiResourceOutput
		storeErr errors.Error
		want     []savedOwner
		wantErr  bool
		noOwner  bool // the body named no project
		// removeErr is what removing the connection answers, and wantRemoved tells that it is removed
		removeErr   errors.Error
		wantRemoved bool
	}{
		{name: "a new connection", plugin: "github", method: http.MethodPost, resource: connectionsResource, output: created, want: []savedOwner{{"github", 7, "Mine"}}},
		{name: "a save that fails", plugin: "github", method: http.MethodPost, resource: connectionsResource, output: created, storeErr: errors.BadInput.New("db"), want: []savedOwner{{"github", 7, "Mine"}}, wantErr: true, wantRemoved: true},
		{name: "a save and a removal that fail", plugin: "github", method: http.MethodPost, resource: connectionsResource, output: created, storeErr: errors.BadInput.New("db"), removeErr: errors.Default.New("db"), want: []savedOwner{{"github", 7, "Mine"}}, wantErr: true, wantRemoved: true},
		{name: "an answer with no id", plugin: "github", method: http.MethodPost, resource: connectionsResource, output: &plugin.ApiResourceOutput{Body: map[string]interface{}{}}, wantErr: true},
		{name: "a refused create", plugin: "github", method: http.MethodPost, resource: connectionsResource, output: &plugin.ApiResourceOutput{Status: http.StatusBadRequest}},
		{name: "a delete", plugin: "github", method: http.MethodDelete, resource: connectionResource, want: []savedOwner{{"github", 3, ""}}},
		{name: "a delete whose cleanup fails", plugin: "github", method: http.MethodDelete, resource: connectionResource, storeErr: errors.Default.New("db"), want: []savedOwner{{"github", 3, ""}}},
		{name: "claude_otel", plugin: "claude_otel", method: http.MethodPost, resource: connectionsResource, output: created},
		{name: "another route", plugin: "github", method: http.MethodPatch, resource: connectionsResource, output: created},
		{name: "a change", plugin: "github", method: http.MethodPatch, resource: connectionResource, want: []savedOwner{{"github", 3, "Mine"}}},
		{name: "a change whose owner can't be saved", plugin: "github", method: http.MethodPatch, resource: connectionResource, storeErr: errors.Default.New("db"), want: []savedOwner{{"github", 3, "Mine"}}, wantErr: true},
		{name: "a change that names no owner", plugin: "github", method: http.MethodPatch, resource: connectionResource, noOwner: true},
		{name: "a new connection that names no owner", plugin: "github", method: http.MethodPost, resource: connectionsResource, output: created, noOwner: true, want: []savedOwner{{"github", 7, ""}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeOwnerStore{err: tc.storeErr}
			input := &plugin.ApiResourceInput{Params: map[string]string{connectionIDParam: "3"}}

			var removed []savedOwner
			owners, newErr := newConnectionOwners(store, logruslog.Global, func(pluginName string, id uint64) errors.Error {
				removed = append(removed, savedOwner{plugin: pluginName, id: id})
				return tc.removeErr
			})
			if newErr != nil {
				t.Fatalf("newConnectionOwners() error = %v", newErr)
			}

			mine := "Mine"
			owner := &mine
			if tc.noOwner {
				owner = nil
			}
			err := owners.after(tc.plugin, tc.resource, tc.method, owner, input, tc.output)

			if (err != nil) != tc.wantErr {
				t.Fatalf("after() error = %v, want error %v", err, tc.wantErr)
			}
			// the connection exists already, so a failed save is the server's fault
			if err != nil && err.GetType().GetHttpCode() != http.StatusInternalServerError {
				t.Errorf("status = %d, want 500", err.GetType().GetHttpCode())
			}
			if len(store.saved) != len(tc.want) || (len(tc.want) > 0 && store.saved[0] != tc.want[0]) {
				t.Errorf("saved = %v, want %v", store.saved, tc.want)
			}
			var wantRemoved []savedOwner
			if tc.wantRemoved {
				wantRemoved = []savedOwner{{plugin: "github", id: 7}}
			}
			if !reflect.DeepEqual(removed, wantRemoved) {
				t.Errorf("removed = %v, want %v", removed, wantRemoved)
			}
		})
	}
}

func TestNewConnectionOwnersRefusesNil(t *testing.T) {
	remove := func(string, uint64) errors.Error { return nil }
	cases := map[string]func() (*connectionOwners, errors.Error){
		"store":  func() (*connectionOwners, errors.Error) { return newConnectionOwners(nil, logruslog.Global, remove) },
		"logger": func() (*connectionOwners, errors.Error) { return newConnectionOwners(&fakeOwnerStore{}, nil, remove) },
		"remove": func() (*connectionOwners, errors.Error) {
			return newConnectionOwners(&fakeOwnerStore{}, logruslog.Global, nil)
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := build(); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}
