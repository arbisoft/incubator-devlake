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

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/server/api/access"
)

func TestWebhookName(t *testing.T) {
	const post, patch = http.MethodPost, http.MethodPatch
	cases := []struct {
		name      string
		principal *access.Principal
		apiKey    bool
		method    string
		body      string
		stored    string // the stored name; empty means the connection does not exist
		failure   errors.Error
		want      int
		wantCode  string
	}{
		{name: "an ordinary name", principal: editor, method: post, body: `{"name":"ci"}`, want: http.StatusNoContent},
		{name: "a reserved name", principal: editor, method: post, body: `{"name":"Mine_deployments"}`, want: http.StatusBadRequest, wantCode: CodeWebhookNameReserved},
		{name: "upper case and a space", principal: editor, method: post, body: `{"name":"Mine_DEPLOYMENTS "}`, want: http.StatusBadRequest, wantCode: CodeWebhookNameReserved},
		{name: "the key in another case", principal: editor, method: post, body: `{"Name":"Mine_deployments"}`, want: http.StatusBadRequest, wantCode: CodeWebhookNameReserved},
		{name: "no name", principal: editor, method: post, body: `{}`, want: http.StatusNoContent},
		{name: "no body", principal: editor, method: post, want: http.StatusNoContent},
		{name: "a body that is not JSON", principal: editor, method: post, body: `{`, want: http.StatusBadRequest},
		{name: "keys that differ only in case", principal: editor, method: post, body: `{"name":"ci","Name":"x_deployments"}`, want: http.StatusBadRequest},
		{name: "a rename to a reserved name", principal: editor, method: patch, stored: "ci", body: `{"name":"Mine_deployments"}`, want: http.StatusBadRequest, wantCode: CodeWebhookNameReserved},
		{name: "the stored reserved name", principal: editor, method: patch, stored: "Mine_deployments", body: `{"name":"Mine_deployments"}`, want: http.StatusNoContent},
		{name: "a connection that is not found", principal: editor, method: patch, body: `{"name":"Mine_deployments"}`, want: http.StatusBadRequest, wantCode: CodeWebhookNameReserved},
		{name: "the lookup fails", principal: editor, method: patch, failure: errors.Default.New("db"), body: `{"name":"Mine_deployments"}`, want: http.StatusInternalServerError},
		{name: "an admin", principal: admin, method: post, body: `{"name":"Mine_deployments"}`, want: http.StatusNoContent},
		{name: "an API key", apiKey: true, method: post, body: `{"name":"Mine_deployments"}`, want: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGuard(t, tc.principal, &fakeProjects{}, fakeOwners{})
			stored := func(id uint64) (string, bool, errors.Error) {
				return tc.stored, tc.stored != "", tc.failure
			}
			route, target := "/c", "/c"
			if tc.method == patch {
				route, target = "/c/:connectionId", "/c/5"
			}

			got := serve(t, tc.method, route, target, tc.body, tc.apiKey, g.WebhookName("connectionId", stored))

			code, _ := got.Body["code"].(string)
			if got.Code != tc.want || code != tc.wantCode || got.Reached != (tc.want == http.StatusNoContent) {
				t.Errorf("got %d code=%q reached=%v, want %d code=%q", got.Code, code, got.Reached, tc.want, tc.wantCode)
			}
		})
	}
}
