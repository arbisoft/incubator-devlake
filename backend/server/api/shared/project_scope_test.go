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

package shared

import (
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestProjectScopeRestrict(t *testing.T) {
	cases := []struct {
		name      string
		scope     ProjectScope
		requested []string
		want      []string
		wantNone  bool
	}{
		{name: "all keeps what was asked", scope: AllProjects(), requested: []string{"a", "x"}, want: []string{"a", "x"}},
		{name: "all with no request", scope: AllProjects()},
		{name: "none asked gives the allowed names", scope: ProjectScope{Names: []string{"a", "b"}}, want: []string{"a", "b"}},
		{name: "asked names are cut to the allowed ones", scope: ProjectScope{Names: []string{"a", "b"}}, requested: []string{"b", "x"}, want: []string{"b"}},
		{name: "nothing asked is allowed", scope: ProjectScope{Names: []string{"a"}}, requested: []string{"x"}, wantNone: true},
		{name: "a person with no projects", scope: ProjectScope{}, wantNone: true},
		{name: "a person with no projects asking for one", scope: ProjectScope{}, requested: []string{"a"}, wantNone: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, none := tc.scope.Restrict(tc.requested)

			if none != tc.wantNone || (len(got) > 0 || len(tc.want) > 0) && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Restrict(%q) = %q, %v, want %q, %v", tc.requested, got, none, tc.want, tc.wantNone)
			}
		})
	}
}

func TestProjectScopeAllows(t *testing.T) {
	scope := ProjectScope{Names: []string{"a", "b"}}
	if !scope.Allows("a") || scope.Allows("c") || scope.Allows("") {
		t.Error("a limited scope must allow only its names")
	}
	if !AllProjects().Allows("anything") {
		t.Error("AllProjects() must allow every name")
	}
	if (ProjectScope{}).Allows("a") {
		t.Error("an empty limited scope must allow nothing")
	}
}

func TestProjectScopeOnTheContext(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if got := GetProjectScope(c); got.All || len(got.Names) != 0 {
		t.Errorf("a request with no stored scope = %+v, want an empty scope: a list route without the guard shows nothing", got)
	}

	SetProjectScope(c, ProjectScope{Names: []string{"a"}})

	if got := GetProjectScope(c); got.All || !reflect.DeepEqual(got.Names, []string{"a"}) {
		t.Errorf("GetProjectScope() = %+v, want the stored scope", got)
	}
}
