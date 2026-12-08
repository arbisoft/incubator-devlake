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

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/impls/logruslog"
	"github.com/apache/incubator-devlake/server/api/integration/repositories"
	"github.com/apache/incubator-devlake/server/api/integration/services"
	"github.com/apache/incubator-devlake/server/api/shared"
)

const (
	mapPath    = "/integration/map-project-user"
	invitePath = "/integration/send-invite-email"
)

// fakeAccess records what Map got and returns err or a canned result.
type fakeAccess struct {
	args    []string
	options int
	err     errors.Error
}

func (f *fakeAccess) Map(projectName, email, name, role, actor string, opts ...repositories.MapOption) (*services.ProjectUserMapping, errors.Error) {
	f.args = []string{projectName, email, name, role, actor}
	f.options = len(opts)
	if f.err != nil {
		return nil, f.err
	}
	return &services.ProjectUserMapping{ProjectName: projectName, Email: email, UserCreated: true, AccessCreated: true, Role: role}, nil
}

// fakeInvites records what Send got and returns err or a queued email.
type fakeInvites struct {
	args      []string
	err       errors.Error
	duplicate bool
}

func (f *fakeInvites) Send(projectName, email, sentBy string) (*services.InviteEmail, errors.Error) {
	f.args = []string{projectName, email, sentBy}
	if f.err != nil {
		return nil, f.err
	}
	return &services.InviteEmail{ID: 9, Status: "QUEUED", Duplicate: f.duplicate}, nil
}

// scopedKey is an API key whose allowed path names the onboarding routes.
var scopedKey = shared.RestAPIKey{Name: "integration-service", AllowedPath: "^/integration/(map-project-user|send-invite-email)$"}

// newOnboardingRouter registers the routes as router.go does. caller, when set, marks requests as
// RestAuthentication does for scopedKey, or for key when one is given.
func newOnboardingRouter(t *testing.T, access projectAccessGranter, invites inviteQueuer, caller *common.User, key ...shared.RestAPIKey) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h, err := NewOnboardingHandlers(access, invites, logruslog.Global)
	if err != nil {
		t.Fatalf("NewOnboardingHandlers() error = %v", err)
	}
	r := gin.New()
	if caller != nil {
		r.Use(func(c *gin.Context) {
			used := scopedKey
			if len(key) > 0 {
				used = key[0]
			}
			c.Request = shared.SetRestAPIKey(shared.SetRestAuthUser(c.Request, caller), used)
			c.Next()
		})
	}
	only := RequireScopedAPIKey()
	r.POST(mapPath, only, h.PostMapProjectUser)
	r.POST(invitePath, only, h.PostSendInviteEmail)
	return r
}

func post(r *gin.Engine, path, body string) *httptest.ResponseRecorder {
	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(resp, req)
	return resp
}

var apiKeyCaller = &common.User{Name: "Integration Bot", Email: "bot@arbisoft.com"}

func TestNewOnboardingHandlersRejectsNil(t *testing.T) {
	if _, err := NewOnboardingHandlers(nil, &fakeInvites{}, logruslog.Global); err == nil {
		t.Error("NewOnboardingHandlers(nil access) error = nil, want an error")
	}
	if _, err := NewOnboardingHandlers(&fakeAccess{}, nil, logruslog.Global); err == nil {
		t.Error("NewOnboardingHandlers(nil invites) error = nil, want an error")
	}
	if _, err := NewOnboardingHandlers(&fakeAccess{}, &fakeInvites{}, nil); err == nil {
		t.Error("NewOnboardingHandlers(nil logger) error = nil, want an error")
	}
}

func TestOnboardingRoutesNeedAnAPIKey(t *testing.T) {
	for _, path := range []string{mapPath, invitePath} {
		t.Run(path, func(t *testing.T) {
			access, invites := &fakeAccess{}, &fakeInvites{}

			resp := post(newOnboardingRouter(t, access, invites, nil), path, `{"projectName":"P","email":"a@b.com","name":"A"}`)

			if resp.Code != http.StatusUnauthorized {
				t.Errorf("POST %s without an API key = %d, want 401", path, resp.Code)
			}
			if access.args != nil || invites.args != nil {
				t.Error("the service was called without an API key")
			}
		})
	}
}

func TestOnboardingRoutesNeedAKeyThatNamesThem(t *testing.T) {
	cases := []struct {
		name, allowedPath string
		allowed           bool
	}{
		{name: "everything", allowedPath: ".*"},
		{name: "anything non-empty", allowedPath: ".+"},
		{name: "everything, anchored", allowedPath: "^/.*$"},
		{name: "any one segment", allowedPath: "/[^/]+"},
		{name: "any two segments", allowedPath: "/[^/]+/[^/]+"},
		{name: "starting with a letter", allowedPath: "/[a-z].*"},
		{name: "no underscores", allowedPath: "^/[^_]*$"},
		{name: "letters, then anything", allowedPath: `/[a-z]+/.*`},
		{name: "word characters, then anything", allowedPath: `/\w+/.*`},
		{name: "letters with an optional rest", allowedPath: `/[a-z]+(/.*)?`},
		{name: "not starting with s or _", allowedPath: `/[^s_].*`},
		{name: "any project with integration", allowedPath: `/projects/.+|/integration/.+`},
		{name: "a catch-all among named routes", allowedPath: "/projects|.*"},
		{name: "does not compile", allowedPath: "("},
		{name: "named routes", allowedPath: scopedKey.AllowedPath, allowed: true},
		{name: "a list with the Integration Service's other routes", allowed: true,
			allowedPath: "^/(is_valid|stats/.+|projects|user-project-mappings/[^/]+|integration/(map-project-user|send-invite-email))$"},
		{name: "everything under integration", allowedPath: "/integration/.+", allowed: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, path := range []string{mapPath, invitePath} {
				access, invites := &fakeAccess{}, &fakeInvites{}
				r := newOnboardingRouter(t, access, invites, apiKeyCaller, shared.RestAPIKey{Name: "k", AllowedPath: tc.allowedPath})

				resp := post(r, path, `{"projectName":"P","email":"a@b.com","name":"A"}`)

				called := access.args != nil || invites.args != nil
				if tc.allowed {
					if resp.Code >= http.StatusMultipleChoices || !called {
						t.Errorf("POST %s with allowed path %q = %d %s, want it served", path, tc.allowedPath, resp.Code, resp.Body.String())
					}
					continue
				}
				if resp.Code != http.StatusForbidden || called || !strings.Contains(resp.Body.String(), "must name "+path+" explicitly") {
					t.Errorf("POST %s with allowed path %q = %d %s, want 403 and no service call", path, tc.allowedPath, resp.Code, resp.Body.String())
				}
			}
		})
	}
}

func TestPostMapProjectUser(t *testing.T) {
	access := &fakeAccess{}

	resp := post(newOnboardingRouter(t, access, &fakeInvites{}, apiKeyCaller), mapPath,
		`{"projectName":"Payments","email":"lead@arbisoft.com","name":"Ali Khan"}`)

	if resp.Code != http.StatusCreated {
		t.Fatalf("status = %d %s, want 201", resp.Code, resp.Body.String())
	}
	if want := []string{"Payments", "lead@arbisoft.com", "Ali Khan", "editor", "api-key:integration-service"}; !reflect.DeepEqual(access.args, want) {
		t.Errorf("Map got %q, want %q: the API maps a new user as an editor", access.args, want)
	}
	var body services.ProjectUserMapping
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil || !body.UserCreated || !body.AccessCreated || body.ProjectName != "Payments" || body.Role != "editor" {
		t.Errorf("body = %s (%v), want the mapping result", resp.Body.String(), err)
	}
}

func TestPostMapProjectUserRefusesABlockedUserWithItsCode(t *testing.T) {
	blocked := errors.Forbidden.New("This user cannot be added to the project. Contact your administrator.", errors.WithData("USER_BLOCKED"))

	resp := post(newOnboardingRouter(t, &fakeAccess{err: blocked}, &fakeInvites{}, apiKeyCaller), mapPath,
		`{"projectName":"Payments","email":"lead@arbisoft.com"}`)

	var body struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is not JSON: %v", resp.Body.String(), err)
	}
	if resp.Code != http.StatusForbidden || body.Code != "USER_BLOCKED" || body.Message != "This user cannot be added to the project. Contact your administrator." {
		t.Errorf("got %d %+v, want 403 with the code USER_BLOCKED and the contact-your-administrator message", resp.Code, body)
	}
}

func TestPostSendInviteEmailRefusesABlockedUserWithItsCode(t *testing.T) {
	blocked := errors.Forbidden.New("This user cannot be added to the project. Contact your administrator.", errors.WithData("USER_BLOCKED"))

	resp := post(newOnboardingRouter(t, &fakeAccess{}, &fakeInvites{err: blocked}, apiKeyCaller), invitePath,
		`{"projectName":"Payments","email":"lead@arbisoft.com"}`)

	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is not JSON: %v", resp.Body.String(), err)
	}
	if resp.Code != http.StatusForbidden || body.Code != "USER_BLOCKED" {
		t.Errorf("got %d %+v, want 403 with the code USER_BLOCKED", resp.Code, body)
	}
}

func TestPostSendInviteEmail(t *testing.T) {
	long := strings.Repeat("é", 300)
	cases := []struct {
		name       string
		keyName    string
		wantSentBy string
	}{
		{name: "records the key", keyName: "integration-service", wantSentBy: "api-key:integration-service"},
		{name: "cuts a long key name to the column", keyName: long, wantSentBy: "api-key:" + strings.Repeat("é", 255-len("api-key:"))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invites := &fakeInvites{}
			key := shared.RestAPIKey{Name: tc.keyName, AllowedPath: scopedKey.AllowedPath}

			resp := post(newOnboardingRouter(t, &fakeAccess{}, invites, apiKeyCaller, key), invitePath, `{"projectName":"Payments","email":"lead@arbisoft.com"}`)

			if resp.Code != http.StatusAccepted {
				t.Fatalf("status = %d %s, want 202", resp.Code, resp.Body.String())
			}
			if want := []string{"Payments", "lead@arbisoft.com", tc.wantSentBy}; !reflect.DeepEqual(invites.args, want) {
				t.Errorf("Send got %q, want %q", invites.args, want)
			}
			var body services.InviteEmail
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil || body.ID != 9 || body.Status != "QUEUED" {
				t.Errorf("body = %s (%v), want the queued email", resp.Body.String(), err)
			}
		})
	}
}

func TestPostSendInviteEmailAnswers200ForADuplicate(t *testing.T) {
	resp := post(newOnboardingRouter(t, &fakeAccess{}, &fakeInvites{duplicate: true}, apiKeyCaller), invitePath,
		`{"projectName":"Payments","email":"lead@arbisoft.com"}`)

	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"duplicate":true`) {
		t.Errorf("got %d %s, want 200 with duplicate true", resp.Code, resp.Body.String())
	}
}

func TestOnboardingRoutesReturnTheErrorStatus(t *testing.T) {
	cases := []struct {
		name, path, body string
		err              errors.Error
		want             int
		wantMessage      string
	}{
		{name: "map: not JSON", path: mapPath, body: `{`, want: http.StatusBadRequest},
		{name: "map: empty body", path: mapPath, body: ``, want: http.StatusBadRequest},
		{name: "map: wrong type", path: mapPath, body: `{"email":5}`, want: http.StatusBadRequest},
		{name: "map: too large", path: mapPath, body: `{"name":"` + strings.Repeat("a", maxOnboardingBody) + `"}`, want: http.StatusBadRequest},
		{name: "map: invalid field", path: mapPath, body: `{}`, err: errors.BadInput.New("email is required"), want: http.StatusBadRequest, wantMessage: "email is required"},
		{name: "map: unknown project", path: mapPath, body: `{}`, err: errors.NotFound.New("project not found"), want: http.StatusNotFound},
		{name: "invite: not JSON", path: invitePath, body: `nope`, want: http.StatusBadRequest},
		{name: "invite: no access", path: invitePath, body: `{}`, err: errors.NotFound.New("the user has no access to this project"), want: http.StatusNotFound},
		{name: "invite: mail off is not a conflict", path: invitePath, body: `{}`, err: errors.Conflict.New("mail is disabled"), want: http.StatusServiceUnavailable, wantMessage: `"message":"mail is disabled"`},
		{name: "invite: database failure", path: invitePath, body: `{}`, err: errors.Default.New("look up the user"), want: http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newOnboardingRouter(t, &fakeAccess{err: tc.err}, &fakeInvites{err: tc.err}, apiKeyCaller)

			resp := post(r, tc.path, tc.body)

			if resp.Code != tc.want {
				t.Errorf("status = %d %s, want %d", resp.Code, resp.Body.String(), tc.want)
			}
			if tc.wantMessage != "" && !strings.Contains(resp.Body.String(), tc.wantMessage) {
				t.Errorf("body = %s, want it to say %q", resp.Body.String(), tc.wantMessage)
			}
		})
	}
}
