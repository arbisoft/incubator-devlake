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
)

func TestScopeConfig(t *testing.T) {
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		owner     string
		users     []string
		known     bool
		err       errors.Error
		unasked   bool // the users must not be looked up
		want      int
	}{
		{name: "the owner, also when another project uses it", principal: editor, owner: "Mine", unasked: true, want: http.StatusNoContent},
		{name: "used only by their project", principal: editor, owner: "Theirs", users: []string{"Mine"}, known: true, want: http.StatusNoContent},
		{name: "used by no project", principal: editor, owner: "Theirs", known: true, want: http.StatusNoContent},
		{name: "used by another project too", principal: editor, owner: "Theirs", users: []string{"Mine", "Theirs"}, known: true, want: http.StatusForbidden},
		{name: "used by a blueprint with no project", principal: editor, owner: "Theirs", users: []string{"Mine", ""}, known: true, want: http.StatusForbidden},
		{name: "the plugin can't tell", principal: editor, owner: "Theirs", want: http.StatusForbidden},
		{name: "the config is not found", principal: editor, owner: "Theirs", err: errors.NotFound.New("no config"), want: http.StatusNotFound},
		{name: "the lookup fails", principal: editor, owner: "Theirs", err: errors.Default.New("db"), want: http.StatusInternalServerError},
		{name: "an admin", principal: admin, owner: "Theirs", unasked: true, want: http.StatusNoContent},
		{name: "an API key", apiKey: true, owner: "Theirs", unasked: true, want: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{reach: map[string]bool{"Mine": true}}, fakeOwners{owner: tc.owner})
			users := func(*gin.Context) ([]string, bool, errors.Error) {
				if tc.unasked {
					t.Error("the users were looked up")
				}
				return tc.users, tc.known, tc.err
			}

			got := serve(t, http.MethodPatch, "/c/:connectionId", "/c/5", `{}`, tc.apiKey, g.ScopeConfig("github", "connectionId", users))

			if got.Code != tc.want || got.Reached != (tc.want == http.StatusNoContent) {
				t.Fatalf("got %d %v reached=%v, want %d", got.Code, got.Body, got.Reached, tc.want)
			}
			if tc.want == http.StatusForbidden && got.Body["code"] != CodeScopeConfigInOtherProject {
				t.Errorf("code = %v, want %s", got.Body["code"], CodeScopeConfigInOtherProject)
			}
		})
	}
}
