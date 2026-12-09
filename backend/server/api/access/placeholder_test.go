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

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
)

// fakeDirectory is an in-memory directoryDB: one optional row, plus a record of what was created.
type fakeDirectory struct {
	row       *AccessUser   // the row First finds; nil means none
	domain    *AccessDomain // the domain rule First finds; nil means none
	created   []interface{}
	createErr map[string]error // type name to the error Create returns for it
	firstErr  errors.Error
	raced     *AccessUser // appears after a duplicate-key error, as when a racing call wins
}

func (f *fakeDirectory) First(dst interface{}, _ ...dal.Clause) errors.Error {
	if f.firstErr != nil {
		return f.firstErr
	}
	if rule, ok := dst.(*AccessDomain); ok {
		if f.domain == nil || f.domain.HiddenAt != nil { // the query filters out a hidden rule
			return errNotFound
		}
		*rule = *f.domain
		return nil
	}
	if f.row == nil {
		return errNotFound
	}
	*dst.(*AccessUser) = *f.row
	return nil
}

func (f *fakeDirectory) Create(entity interface{}, _ ...dal.Clause) errors.Error {
	name := reflect.TypeOf(entity).Elem().Name()
	if err := f.createErr[name]; err != nil {
		f.row = f.raced
		return errors.Convert(err)
	}
	if user, ok := entity.(*AccessUser); ok {
		user.ID = 77
	}
	f.created = append(f.created, entity)
	return nil
}

var errNotFound = errors.NotFound.New("record not found")

func (f *fakeDirectory) IsErrorNotFound(err error) bool { return err == errNotFound }

var errDuplicate = errors.Default.New("duplicate entry")

func (f *fakeDirectory) IsDuplicationError(err error) bool {
	return err != nil && err.Error() == errDuplicate.Error()
}

func TestEnsurePlaceholderUser(t *testing.T) {
	hidden := time.Now()
	cases := []struct {
		name        string
		db          fakeDirectory
		email, role string
		want        *PlaceholderResult
		wantCode    string
		wantStatus  int
		wantCreated int // rows created: the user and its audit event
	}{
		{name: "adds an invitation row and an audit event", email: " New@Example.COM ", role: RoleViewer,
			want: &PlaceholderResult{Role: RoleViewer, Created: true}, wantCreated: 2},
		{name: "adds an editor row", email: "new@example.com", role: RoleEditor,
			want: &PlaceholderResult{Role: RoleEditor, Created: true}, wantCreated: 2},
		{name: "an invitation to an active domain", db: fakeDirectory{domain: &AccessDomain{Domain: "example.com", Status: StatusActive, DefaultRole: RoleEditor}},
			email: "new@example.com", role: RoleViewer, want: &PlaceholderResult{Role: RoleViewer, Created: true}, wantCreated: 2},
		{name: "a domain with no rule does not block", email: "new@example.com", role: RoleViewer,
			want: &PlaceholderResult{Role: RoleViewer, Created: true}, wantCreated: 2},
		{name: "a hidden domain rule is a removed rule", db: fakeDirectory{domain: &AccessDomain{Domain: "example.com", Status: StatusDisabled, HiddenAt: &hidden}},
			email: "new@example.com", role: RoleViewer, want: &PlaceholderResult{Role: RoleViewer, Created: true}, wantCreated: 2},
		{name: "a disabled domain is blocked", db: fakeDirectory{domain: &AccessDomain{Domain: "example.com", Status: StatusDisabled}},
			email: "new@example.com", role: RoleViewer, wantCode: ErrCodeUserBlocked, wantStatus: 403},
		{name: "an existing editor keeps the role", db: fakeDirectory{row: &AccessUser{Email: "a@example.com", Role: RoleEditor, Status: StatusActive}},
			email: "a@example.com", role: RoleViewer, want: &PlaceholderResult{Role: RoleEditor}},
		{name: "an existing admin keeps the role", db: fakeDirectory{row: &AccessUser{Email: "a@example.com", Role: RoleCustomerAdmin, Status: StatusActive}},
			email: "a@example.com", role: RoleViewer, want: &PlaceholderResult{Role: RoleCustomerAdmin}},
		{name: "a disabled user is blocked", db: fakeDirectory{row: &AccessUser{Email: "a@example.com", Role: RoleEditor, Status: StatusDisabled}},
			email: "a@example.com", role: RoleViewer, wantCode: ErrCodeUserBlocked, wantStatus: 403},
		{name: "a hidden user is blocked", db: fakeDirectory{row: &AccessUser{Email: "a@example.com", Role: RoleEditor, Status: StatusActive, HiddenAt: &hidden}},
			email: "a@example.com", role: RoleViewer, wantCode: ErrCodeUserBlocked, wantStatus: 403},
		{name: "a racing call that wins asks for a retry", db: fakeDirectory{createErr: map[string]error{"AccessUser": errDuplicate},
			raced: &AccessUser{Email: "a@example.com", Role: RoleEditor, Status: StatusActive}},
			email: "a@example.com", role: RoleViewer, wantCode: ErrCodeUserAddedConcurrently, wantStatus: 409},
		{name: "an invalid email", email: "not-an-email", role: RoleViewer, wantCode: ErrCodeInvalidUser, wantStatus: 400},
		{name: "an unknown role", email: "a@example.com", role: "member", wantCode: ErrCodeInvalidUser, wantStatus: 400},
		{name: "a lookup failure", db: fakeDirectory{firstErr: errors.Default.New("database down")}, email: "a@example.com", role: RoleViewer, wantStatus: 500},
		{name: "a create failure", db: fakeDirectory{createErr: map[string]error{"AccessUser": errors.Default.New("disk full")}},
			email: "a@example.com", role: RoleViewer, wantStatus: 500},
		{name: "an audit failure undoes the call", db: fakeDirectory{createErr: map[string]error{"AuditEvent": errors.Default.New("disk full")}},
			email: "a@example.com", role: RoleViewer, wantStatus: 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := tc.db

			got, err := EnsurePlaceholderUser(&db, "editor@example.com", tc.email, tc.role)

			if tc.wantStatus != 0 {
				if err == nil || err.GetType().GetHttpCode() != tc.wantStatus {
					t.Fatalf("error = %v, want status %d", err, tc.wantStatus)
				}
				if code, _ := err.GetData().(string); code != tc.wantCode {
					t.Errorf("error code = %q, want %q", code, tc.wantCode)
				}
				if tc.wantCode == ErrCodeUserBlocked && !strings.HasPrefix(err.Messages().Get(), BlockedUserMessage) {
					t.Errorf("message = %q, want %q", err.Messages().Get(), BlockedUserMessage)
				}
				if tc.wantCode != "" && len(db.created) != 0 {
					t.Errorf("a refused call created %d rows, want none", len(db.created))
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("EnsurePlaceholderUser() = %+v, %v, want %+v", got, err, tc.want)
			}
			if len(db.created) != tc.wantCreated {
				t.Fatalf("created %d rows, want %d", len(db.created), tc.wantCreated)
			}
			if tc.wantCreated == 0 {
				return
			}
			user := db.created[0].(*AccessUser)
			if user.Issuer != "" || user.Subject != "email:new@example.com" || user.Status != StatusActive || user.Role != tc.role || user.Email != "new@example.com" {
				t.Errorf("invitation row = %+v, want an unclaimed active row for new@example.com with role %s", user, tc.role)
			}
			event := db.created[1].(*AuditEvent)
			if event.Action != "user.invited" || event.ActorEmail != "editor@example.com" || event.TargetEmail != "new@example.com" || event.TargetID != 77 {
				t.Errorf("audit event = %+v", event)
			}
		})
	}
}

func TestLookupAccessRole(t *testing.T) {
	hidden := time.Now()
	cases := []struct {
		name                 string
		row                  *AccessUser
		wantRole             string
		wantFound, wantBlock bool
	}{
		{name: "an active viewer", row: &AccessUser{Role: RoleViewer, Status: StatusActive}, wantRole: RoleViewer, wantFound: true},
		{name: "an active admin", row: &AccessUser{Role: RoleCustomerAdmin, Status: StatusActive}, wantRole: RoleCustomerAdmin, wantFound: true},
		{name: "a disabled user", row: &AccessUser{Role: RoleEditor, Status: StatusDisabled}, wantFound: true, wantBlock: true},
		{name: "a hidden user", row: &AccessUser{Role: RoleEditor, Status: StatusActive, HiddenAt: &hidden}, wantFound: true, wantBlock: true},
		{name: "nobody", row: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			role, blocked, found, err := LookupAccessRole(&fakeDirectory{row: tc.row}, " A@Example.com ")

			if err != nil || role != tc.wantRole || found != tc.wantFound || blocked != tc.wantBlock {
				t.Errorf("LookupAccessRole() = %q, %v, %v, %v, want %q, %v, %v", role, blocked, found, err, tc.wantRole, tc.wantBlock, tc.wantFound)
			}
		})
	}
}

func TestPrincipalRoleChecks(t *testing.T) {
	cases := []struct {
		principal       *Principal
		admin, canWrite bool
	}{
		{principal: nil},
		{principal: &Principal{Role: RoleViewer}},
		{principal: &Principal{Role: RoleEditor}, canWrite: true},
		{principal: &Principal{Role: RoleCustomerAdmin}, admin: true, canWrite: true},
		{principal: &Principal{Role: "member"}},
	}
	for _, tc := range cases {
		if got := tc.principal.IsAdmin(); got != tc.admin {
			t.Errorf("%+v IsAdmin() = %v, want %v", tc.principal, got, tc.admin)
		}
		if got := tc.principal.CanWrite(); got != tc.canWrite {
			t.Errorf("%+v CanWrite() = %v, want %v", tc.principal, got, tc.canWrite)
		}
	}
}
