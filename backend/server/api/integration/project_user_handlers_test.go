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

package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/impls/logruslog"
	mocklog "github.com/apache/incubator-devlake/mocks/core/log"
	"github.com/apache/incubator-devlake/server/api/access"
)

type fakeRoles struct {
	role           string
	found, blocked bool
	err            errors.Error
	asked          string
}

func (f *fakeRoles) AccessRole(email string) (string, bool, bool, errors.Error) {
	f.asked = email
	return f.role, f.found, f.blocked, f.err
}

const (
	rolePath  = "/projects/:projectName/users/role"
	usersPath = "/projects/:projectName/users"
)

func newProjectUserRouter(t *testing.T, users projectAccessGranter, invites inviteQueuer, roles roleLookup, principal *access.Principal) *gin.Engine {
	t.Helper()
	return newProjectUserRouterLogging(t, logruslog.Global, users, invites, roles, principal)
}

// newProjectUserRouterLogging is newProjectUserRouter with the handlers logging to logger.
func newProjectUserRouterLogging(t *testing.T, logger log.Logger, users projectAccessGranter, invites inviteQueuer, roles roleLookup, principal *access.Principal) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h, err := NewProjectUserHandlers(users, invites, roles, logger)
	if err != nil {
		t.Fatalf("NewProjectUserHandlers() error = %v", err)
	}
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if principal != nil {
			access.SetPrincipal(c, principal)
		}
		c.Next()
	})
	r.POST(rolePath, h.LookupUserRole)
	r.POST(usersPath, h.PostUser)
	return r
}

func do(r *gin.Engine, method, target, body string) *httptest.ResponseRecorder {
	resp := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(resp, req)
	return resp
}

var projectEditor = &access.Principal{UserID: 2, Role: access.RoleEditor, Email: "editor@arbisoft.com"}

func TestNewProjectUserHandlersRejectsNil(t *testing.T) {
	if _, err := NewProjectUserHandlers(&fakeAccess{}, &fakeInvites{}, &fakeRoles{}, nil); err == nil {
		t.Error("NewProjectUserHandlers(nil logger) error = nil")
	}
	if _, err := NewProjectUserHandlers(nil, &fakeInvites{}, &fakeRoles{}, logruslog.Global); err == nil {
		t.Error("nil users: error = nil")
	}
	if _, err := NewProjectUserHandlers(&fakeAccess{}, nil, &fakeRoles{}, logruslog.Global); err == nil {
		t.Error("nil invites: error = nil")
	}
	if _, err := NewProjectUserHandlers(&fakeAccess{}, &fakeInvites{}, nil, logruslog.Global); err == nil {
		t.Error("nil roles: error = nil")
	}
}

func TestLookupUserRole(t *testing.T) {
	admin := &access.Principal{UserID: 1, Role: access.RoleCustomerAdmin, Email: "admin@arbisoft.com"}
	cases := []struct {
		name      string
		principal *access.Principal
		body      string
		roles     fakeRoles
		want      ProjectUserRole
		wantIn    int
	}{
		{name: "an existing editor", body: `{"email":"Ed@Arbisoft.com"}`, roles: fakeRoles{role: access.RoleEditor, found: true},
			want: ProjectUserRole{Email: "ed@arbisoft.com", Exists: true, Role: access.RoleEditor}, wantIn: http.StatusOK},
		{name: "an administrator, asked by an editor", body: `{"email":"boss@arbisoft.com"}`, roles: fakeRoles{role: access.RoleCustomerAdmin, found: true},
			want: ProjectUserRole{Email: "boss@arbisoft.com", Exists: true}, wantIn: http.StatusOK},
		{name: "an administrator, asked by an administrator", principal: admin, body: `{"email":"boss@arbisoft.com"}`, roles: fakeRoles{role: access.RoleCustomerAdmin, found: true},
			want: ProjectUserRole{Email: "boss@arbisoft.com", Exists: true, Role: access.RoleCustomerAdmin}, wantIn: http.StatusOK},
		{name: "a person with no entry", body: `{"email":"new@arbisoft.com"}`, want: ProjectUserRole{Email: "new@arbisoft.com"}, wantIn: http.StatusOK},
		{name: "a blocked person", body: `{"email":"off@arbisoft.com"}`, roles: fakeRoles{found: true, blocked: true},
			want: ProjectUserRole{Email: "off@arbisoft.com", Exists: true, Blocked: true}, wantIn: http.StatusOK},
		{name: "no email", body: `{}`, wantIn: http.StatusBadRequest},
		{name: "not an email", body: `{"email":"nobody"}`, wantIn: http.StatusBadRequest},
		{name: "no domain", body: `{"email":"a@"}`, wantIn: http.StatusBadRequest},
		{name: "a name and an address", body: `{"email":"Ali <ali@arbisoft.com>"}`, wantIn: http.StatusBadRequest},
		{name: "not JSON", body: `nope`, wantIn: http.StatusBadRequest},
		{name: "a lookup failure", body: `{"email":"a@arbisoft.com"}`, roles: fakeRoles{err: errors.Default.New("db")}, wantIn: http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			roles := tc.roles
			principal := tc.principal
			if principal == nil {
				principal = projectEditor
			}
			r := newProjectUserRouter(t, &fakeAccess{}, &fakeInvites{}, &roles, principal)

			resp := do(r, http.MethodPost, "/projects/Payments/users/role", tc.body)

			if resp.Code != tc.wantIn {
				t.Fatalf("status = %d %s, want %d", resp.Code, resp.Body.String(), tc.wantIn)
			}
			if tc.wantIn != http.StatusOK {
				return
			}
			var got ProjectUserRole
			if err := json.Unmarshal(resp.Body.Bytes(), &got); err != nil || got != tc.want {
				t.Errorf("body = %s (%v), want %+v", resp.Body.String(), err, tc.want)
			}
		})
	}
}

func TestLookupUserRoleNeedsASignedInUser(t *testing.T) {
	r := newProjectUserRouter(t, &fakeAccess{}, &fakeInvites{}, &fakeRoles{}, nil)

	resp := do(r, http.MethodPost, "/projects/Payments/users/role", `{"email":"a@arbisoft.com"}`)

	if resp.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", resp.Code)
	}
}

func TestPostUserAddsANewPersonAsAViewerAndQueuesTheInvite(t *testing.T) {
	users, invites := &fakeAccess{}, &fakeInvites{}
	r := newProjectUserRouter(t, users, invites, &fakeRoles{}, projectEditor)

	resp := do(r, http.MethodPost, "/projects/Payments/users", `{"email":"sara@arbisoft.com","name":"Sara Ahmed"}`)

	if resp.Code != http.StatusCreated {
		t.Fatalf("status = %d %s, want 201", resp.Code, resp.Body.String())
	}
	if want := []string{"Payments", "sara@arbisoft.com", "Sara Ahmed", access.RoleViewer, "editor@arbisoft.com"}; !reflect.DeepEqual(users.args, want) {
		t.Errorf("Map got %q, want %q: a new person is a viewer and the editor is the actor", users.args, want)
	}
	if users.options != 1 {
		t.Errorf("Map got %d options, want KeepExistingName: an Editor must not rename a person every project shares", users.options)
	}
	if want := []string{"Payments", "sara@arbisoft.com", "editor@arbisoft.com"}; !reflect.DeepEqual(invites.args, want) {
		t.Errorf("Send got %q, want %q", invites.args, want)
	}
	var body AddedProjectUser
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil || !body.InviteQueued || body.Mapping == nil || body.Mapping.Role != access.RoleViewer {
		t.Errorf("body = %s (%v), want a viewer mapping and inviteQueued true", resp.Body.String(), err)
	}
}

func TestPostUserKeepsTheAddedPersonWhenTheInviteFails(t *testing.T) {
	logger := &mocklog.Logger{}
	logger.On("Warn", mock.Anything, mock.Anything, mock.Anything).Return()
	r := newProjectUserRouterLogging(t, logger, &fakeAccess{}, &fakeInvites{err: errors.Conflict.New("mail is disabled")}, &fakeRoles{}, projectEditor)

	resp := do(r, http.MethodPost, "/projects/Payments/users", `{"email":"sara@arbisoft.com"}`)

	var body AddedProjectUser
	if resp.Code != http.StatusCreated || json.Unmarshal(resp.Body.Bytes(), &body) != nil || body.InviteQueued || body.Mapping == nil {
		t.Errorf("got %d %s, want 201, the mapping kept and inviteQueued false", resp.Code, resp.Body.String())
	}
	logger.AssertCalled(t, "Warn", mock.Anything, "project user invite was not queued project=%s", "Payments")
}

func TestPostUserRefusesABlockedPersonWithItsCode(t *testing.T) {
	blocked := errors.Forbidden.New(access.BlockedUserMessage, errors.WithData(access.ErrCodeUserBlocked))
	invites := &fakeInvites{}
	r := newProjectUserRouter(t, &fakeAccess{err: blocked}, invites, &fakeRoles{}, projectEditor)

	resp := do(r, http.MethodPost, "/projects/Payments/users", `{"email":"off@arbisoft.com"}`)

	var body struct{ Message, Code string }
	_ = json.Unmarshal(resp.Body.Bytes(), &body)
	if resp.Code != http.StatusForbidden || body.Code != access.ErrCodeUserBlocked || body.Message != access.BlockedUserMessage {
		t.Errorf("got %d %+v, want 403 with USER_BLOCKED and the contact-your-administrator message", resp.Code, body)
	}
	if invites.args != nil {
		t.Error("an invite was queued for a blocked person")
	}
}

func TestPostUserErrors(t *testing.T) {
	cases := []struct {
		name      string
		principal *access.Principal
		body      string
		err       errors.Error
		want      int
	}{
		{name: "no session", body: `{"email":"a@b.com"}`, want: http.StatusForbidden},
		{name: "not JSON", principal: projectEditor, body: `{`, want: http.StatusBadRequest},
		{name: "an invalid email", principal: projectEditor, body: `{"email":"x"}`, err: errors.BadInput.New("email is invalid"), want: http.StatusBadRequest},
		{name: "an unknown project", principal: projectEditor, body: `{"email":"a@b.com"}`, err: errors.NotFound.New("project not found"), want: http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newProjectUserRouter(t, &fakeAccess{err: tc.err}, &fakeInvites{}, &fakeRoles{}, tc.principal)

			if resp := do(r, http.MethodPost, "/projects/Payments/users", tc.body); resp.Code != tc.want {
				t.Errorf("status = %d %s, want %d", resp.Code, resp.Body.String(), tc.want)
			}
		})
	}
}
