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

package access

import "testing"

func TestLocalUserEmail(t *testing.T) {
	cases := []struct {
		name    string
		role    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "an editor's email is normalized", role: RoleEditor, raw: " Alice@Example.COM ", want: "alice@example.com"},
		{name: "a viewer's email is normalized", role: RoleViewer, raw: "bob@example.com", want: "bob@example.com"},
		{name: "an editor without an email", role: RoleEditor, raw: "  ", wantErr: true},
		{name: "a viewer without an email", role: RoleViewer, raw: "", wantErr: true},
		{name: "an editor with an invalid email", role: RoleEditor, raw: "alice", wantErr: true},
		{name: "an admin without an email", role: RoleCustomerAdmin, raw: ""},
		{name: "an admin with an email", role: RoleCustomerAdmin, raw: "Boss@Example.com", want: "boss@example.com"},
		{name: "an admin with an invalid email", role: RoleCustomerAdmin, raw: "not an email", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := localUserEmail(tc.role, tc.raw)

			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("localUserEmail() = %q, %v, want %q, error=%v", got, err, tc.want, tc.wantErr)
			}
			if err != nil {
				if code, _ := err.GetData().(string); code != ErrCodeInvalidUser {
					t.Errorf("error code = %q, want %q", code, ErrCodeInvalidUser)
				}
			}
		})
	}
}
