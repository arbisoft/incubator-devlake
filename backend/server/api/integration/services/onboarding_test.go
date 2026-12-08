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

package services

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/integration/repositories"
	mailsvc "github.com/apache/incubator-devlake/server/services/mail"
)

// fakeOnboarding implements accessStore and inviteStore with canned answers and records what it was given.
type fakeOnboarding struct {
	storedProject string // the stored name ProjectName returns; empty means no project
	mapping       repositories.UserMapping
	hasAccess     bool
	userName      string // empty means no users row, unless unnamed
	unnamed       bool   // the users row exists with an empty name
	compliance    repositories.Compliance
	recent        *repositories.Invite
	failOn        string // the method that returns an error

	recentSince     time.Time // since given to RecentInvite
	complianceCalls int

	role       string // the access role AccessRole reports
	roleFound  bool
	blocked    bool
	mapped     []string // email, name, project, role, actor given to MapUser
	mapOptions int      // how many options MapUser got
	accessArgs []string // email, project given to HasAccess
}

var errStore = errors.Default.New("store failed")

func (f *fakeOnboarding) fail(method string) errors.Error {
	if f.failOn == method {
		return errStore
	}
	return nil
}

func (f *fakeOnboarding) ProjectName(string) (string, bool, errors.Error) {
	return f.storedProject, f.storedProject != "", f.fail("ProjectName")
}

func (f *fakeOnboarding) MapUser(email, name, projectName, role, actor string, opts ...repositories.MapOption) (repositories.UserMapping, errors.Error) {
	f.mapped = []string{email, name, projectName, role, actor}
	f.mapOptions = len(opts)
	return f.mapping, f.fail("MapUser")
}

func (f *fakeOnboarding) AccessRole(string) (string, bool, bool, errors.Error) {
	return f.role, f.roleFound, f.blocked, f.fail("AccessRole")
}

func (f *fakeOnboarding) HasAccess(email, projectName string) (bool, errors.Error) {
	f.accessArgs = []string{email, projectName}
	return f.hasAccess, f.fail("HasAccess")
}

func (f *fakeOnboarding) UserName(string) (string, bool, errors.Error) {
	return f.userName, f.userName != "" || f.unnamed, f.fail("UserName")
}

func (f *fakeOnboarding) RecentInvite(_, _ string, since time.Time) (*repositories.Invite, errors.Error) {
	f.recentSince = since
	return f.recent, f.fail("RecentInvite")
}

func (f *fakeOnboarding) Compliance(string) (*repositories.Compliance, errors.Error) {
	f.complianceCalls++
	if err := f.fail("Compliance"); err != nil {
		return nil, err
	}
	c := f.compliance
	return &c, nil
}

// fakeMailer records the request and returns err or a queued result. CheckRecipient returns checkErr.
type fakeMailer struct {
	req      *mailsvc.SendRequest
	err      errors.Error
	checkErr errors.Error
}

func (f *fakeMailer) CheckRecipient(string) errors.Error { return f.checkErr }

func (f *fakeMailer) Send(req mailsvc.SendRequest) (*mailsvc.SendResult, errors.Error) {
	f.req = &req
	if f.err != nil {
		return nil, f.err
	}
	return &mailsvc.SendResult{ID: 7, Status: "QUEUED", Recipients: 1}, nil
}

// wantStatus checks that err carries the HTTP status want and, when it is set, mentions field.
func wantStatus(t *testing.T, err errors.Error, want int, field string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want status %d", want)
	}
	if got := err.GetType().GetHttpCode(); got != want {
		t.Errorf("status = %d, want %d (error %v)", got, want, err)
	}
	if field != "" && !strings.Contains(err.Error(), field) {
		t.Errorf("error = %q, want it to name %q", err.Error(), field)
	}
}

func TestProjectAccessMap(t *testing.T) {
	long := strings.Repeat("a", 256)
	cases := []struct {
		name                 string
		project, email, user string
		store                fakeOnboarding
		wantStatus           int
		wantField            string
	}{
		{name: "maps with the stored project name and a lowercase email", project: " payments ", email: " Lead@Arbisoft.COM ", user: "  Ali Khan ",
			store: fakeOnboarding{storedProject: "Payments", mapping: repositories.UserMapping{UserCreated: true, AccessCreated: true}}},
		{name: "any domain", project: "Payments", email: "lead@client.example", user: "Ali", store: fakeOnboarding{storedProject: "Payments"}},
		{name: "project missing", email: "a@b.com", user: "Ali", wantStatus: http.StatusBadRequest, wantField: "projectName"},
		{name: "project too long", project: long, email: "a@b.com", user: "Ali", wantStatus: http.StatusBadRequest, wantField: "projectName"},
		{name: "email invalid", project: "P", email: "Ali <a@b.com>", user: "Ali", wantStatus: http.StatusBadRequest, wantField: "email"},
		{name: "email too long for the column", project: "P", email: strings.Repeat("a", 250) + "@b.com", user: "Ali", wantStatus: http.StatusBadRequest, wantField: "email"},
		{name: "name is optional", project: "P", email: "a@b.com", user: "  ", store: fakeOnboarding{storedProject: "P"}},
		{name: "unknown project", project: "Nope", email: "a@b.com", user: "Ali", wantStatus: http.StatusNotFound, wantField: "project"},
		{name: "store error", project: "P", email: "a@b.com", user: "Ali", store: fakeOnboarding{storedProject: "P", failOn: "MapUser"}, wantStatus: http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := tc.store
			svc, err := NewProjectAccess(&store)
			if err != nil {
				t.Fatalf("NewProjectAccess() error = %v", err)
			}

			got, err := svc.Map(tc.project, tc.email, tc.user, access.RoleViewer, "editor@arbisoft.com")

			if tc.wantStatus != 0 {
				wantStatus(t, err, tc.wantStatus, tc.wantField)
				return
			}
			if err != nil {
				t.Fatalf("Map() error = %v", err)
			}
			email := strings.ToLower(strings.TrimSpace(tc.email))
			if want := []string{email, strings.TrimSpace(tc.user), store.storedProject, access.RoleViewer, "editor@arbisoft.com"}; !reflect.DeepEqual(store.mapped, want) {
				t.Errorf("MapUser got %q, want %q", store.mapped, want)
			}
			want := &ProjectUserMapping{ProjectName: store.storedProject, Email: email,
				UserCreated: store.mapping.UserCreated, NameUpdated: store.mapping.NameUpdated, AccessCreated: store.mapping.AccessCreated,
				Role: store.mapping.Role}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Map() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestProjectAccessMapIgnoresAnInvalidName(t *testing.T) {
	cases := []struct {
		name, user string
		valid      bool
	}{
		{name: "marks, apostrophe and hyphen", user: "Zoë O'Neil-Smith", valid: true},
		{name: "initial", user: "Muhammad A. Khan", valid: true},
		{name: "combining marks", user: "Zoe\u0308 Nu\u0303ez", valid: true},
		{name: "Urdu", user: "محمد علی خان", valid: true},
		{name: "Arabic with marks", user: "مُحَمَّد", valid: true},
		{name: "curly apostrophe", user: "O\u2019Brien", valid: true},
		{name: "Unicode hyphen", user: "Anne\u2010Marie", valid: true},
		{name: "no-break space", user: "Ali\u00A0Khan", valid: true},
		{name: "Persian with a zero-width non-joiner", user: "علی\u200Cرضا", valid: true},
		{name: "newline", user: "Ali\nYour account is locked"},
		{name: "carriage return and tab", user: "Ali\r\tKhan"},
		{name: "URL", user: "Ali https://evil.example"},
		{name: "digits", user: "Ali 2"},
		{name: "emoji", user: "Ali 🎉"},
		{name: "markup", user: "<b>Ali</b>"},
		{name: "starts with punctuation", user: ". Ali"},
		{name: "comma", user: "Khan, Ali"},
		{name: "too long", user: strings.Repeat("a", 256)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeOnboarding{storedProject: "P"}
			svc, err := NewProjectAccess(store)
			if err != nil {
				t.Fatalf("NewProjectAccess() error = %v", err)
			}

			got, err := svc.Map("P", "a@b.com", tc.user, access.RoleEditor, "")

			if err != nil {
				t.Fatalf("Map(%q) error = %v, want access granted", tc.user, err)
			}
			if tc.valid {
				if len(store.mapped) != 5 || store.mapped[1] != tc.user || got.NameIgnored {
					t.Errorf("MapUser got %q and NameIgnored %v, want the name %q kept", store.mapped, got.NameIgnored, tc.user)
				}
				return
			}
			if want := []string{"a@b.com", "", "P", access.RoleEditor, ""}; !reflect.DeepEqual(store.mapped, want) || !got.NameIgnored {
				t.Errorf("MapUser got %q and NameIgnored %v, want %q and true", store.mapped, got.NameIgnored, want)
			}
		})
	}
}

func TestInviteSenderSend(t *testing.T) {
	ready := fakeOnboarding{storedProject: "Payments", hasAccess: true, userName: "Ali Khan",
		compliance: repositories.Compliance{PR: repositories.Visibility{Visible: true, Sources: "GitHub"}, Score: "33.3%"}}
	with := func(change func(*fakeOnboarding)) fakeOnboarding {
		f := ready
		change(&f)
		return f
	}
	cases := []struct {
		name       string
		email      string
		store      fakeOnboarding
		mailErr    errors.Error
		wantStatus int
		wantField  string
	}{
		{name: "queues the invite", email: " Lead@Arbisoft.com", store: ready},
		{name: "email invalid", email: "not-an-email", store: ready, wantStatus: http.StatusBadRequest, wantField: "email"},
		{name: "unknown project", email: "lead@arbisoft.com", store: with(func(f *fakeOnboarding) { f.storedProject = "" }), wantStatus: http.StatusNotFound, wantField: "project"},
		{name: "no access", email: "lead@arbisoft.com", store: with(func(f *fakeOnboarding) { f.hasAccess = false }), wantStatus: http.StatusNotFound, wantField: "access"},
		{name: "no users row", email: "lead@arbisoft.com", store: with(func(f *fakeOnboarding) { f.userName = "" }), wantStatus: http.StatusNotFound, wantField: "user not found"},
		{name: "recent invite lookup error", email: "lead@arbisoft.com", store: with(func(f *fakeOnboarding) { f.failOn = "RecentInvite" }), wantStatus: http.StatusInternalServerError},
		{name: "scorecard error", email: "lead@arbisoft.com", store: with(func(f *fakeOnboarding) { f.failOn = "Compliance" }), wantStatus: http.StatusInternalServerError},
		{name: "queueing fails", email: "lead@arbisoft.com", store: ready, mailErr: errors.Default.New("insert email history row"), wantStatus: http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, mailer := tc.store, &fakeMailer{err: tc.mailErr}
			svc, err := NewInviteSender(&store, mailer, "https://devlake.example.com")
			if err != nil {
				t.Fatalf("NewInviteSender() error = %v", err)
			}

			got, err := svc.Send("payments", tc.email, "Integration Bot")

			if tc.wantStatus != 0 {
				wantStatus(t, err, tc.wantStatus, tc.wantField)
				return
			}
			if err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			if want := (&InviteEmail{ID: 7, Status: "QUEUED"}); !reflect.DeepEqual(got, want) {
				t.Errorf("Send() = %+v, want %+v", got, want)
			}
			if want := []string{"lead@arbisoft.com", "Payments"}; !reflect.DeepEqual(store.accessArgs, want) {
				t.Errorf("HasAccess got %q, want %q", store.accessArgs, want)
			}
			req := mailer.req
			if req.Template != mailsvc.TemplateProjectInvite || req.ProjectName != "Payments" || req.Source != repositories.InviteSource ||
				req.SourceID != "lead@arbisoft.com" || req.SentBy != "Integration Bot" ||
				!reflect.DeepEqual(req.Recipients, []string{"lead@arbisoft.com"}) {
				t.Errorf("SendRequest = %+v", req)
			}
			data, ok := req.Data.(mailsvc.ProjectInviteData)
			if !ok || data.Name != "Ali Khan" || data.Score != "33.3%" || data.Link != "https://devlake.example.com/projects/Payments" {
				t.Errorf("Data = %+v", req.Data)
			}
		})
	}
}

func TestProjectAccessMapReportsTheRoleTheUserHas(t *testing.T) {
	store := &fakeOnboarding{storedProject: "P", mapping: repositories.UserMapping{Role: access.RoleEditor}}
	svc, _ := NewProjectAccess(store)

	got, err := svc.Map("P", "a@b.com", "Ali", access.RoleViewer, "editor@arbisoft.com")

	if err != nil || got.Role != access.RoleEditor {
		t.Fatalf("Map() = %+v, %v, want the role the store reports, editor: adding a person never changes their role", got, err)
	}
}

func TestInviteSenderPicksTheEmailByRole(t *testing.T) {
	ready := fakeOnboarding{storedProject: "Payments", hasAccess: true, userName: "Sara Ahmed",
		compliance: repositories.Compliance{Score: "33.3%"}}
	cases := []struct {
		name           string
		role           string
		roleFound      bool
		wantTemplate   string
		wantScorecards int
	}{
		{name: "viewer gets the viewer invite without the scorecard", role: access.RoleViewer, roleFound: true, wantTemplate: mailsvc.TemplateViewerInvite},
		{name: "editor gets the project invite", role: access.RoleEditor, roleFound: true, wantTemplate: mailsvc.TemplateProjectInvite, wantScorecards: 1},
		{name: "admin gets the project invite", role: access.RoleCustomerAdmin, roleFound: true, wantTemplate: mailsvc.TemplateProjectInvite, wantScorecards: 1},
		{name: "no directory row gets the project invite", wantTemplate: mailsvc.TemplateProjectInvite, wantScorecards: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, mailer := ready, &fakeMailer{}
			store.role, store.roleFound = tc.role, tc.roleFound
			svc, _ := NewInviteSender(&store, mailer, "https://devlake.example.com")

			if _, err := svc.Send("Payments", "sara@arbisoft.com", "editor@arbisoft.com"); err != nil {
				t.Fatalf("Send() error = %v", err)
			}

			if mailer.req.Template != tc.wantTemplate || store.complianceCalls != tc.wantScorecards {
				t.Errorf("template = %q and %d scorecard reads, want %q and %d", mailer.req.Template, store.complianceCalls, tc.wantTemplate, tc.wantScorecards)
			}
			if tc.wantTemplate == mailsvc.TemplateViewerInvite {
				data, ok := mailer.req.Data.(mailsvc.ViewerInviteData)
				if !ok || data.Name != "Sara Ahmed" || data.ProjectName != "Payments" || data.Link != "https://devlake.example.com/projects/Payments" {
					t.Errorf("Data = %+v", mailer.req.Data)
				}
			}
		})
	}
}

func TestInviteSenderRefusesABlockedUser(t *testing.T) {
	store := &fakeOnboarding{storedProject: "Payments", hasAccess: true, userName: "Ali", role: access.RoleEditor, roleFound: true, blocked: true}
	mailer := &fakeMailer{}
	svc, _ := NewInviteSender(store, mailer, "")

	_, err := svc.Send("Payments", "lead@arbisoft.com", "")

	wantStatus(t, err, http.StatusForbidden, "")
	if mailer.req != nil {
		t.Errorf("a blocked user was emailed: %+v", mailer.req)
	}
}

func TestInviteSenderDoesNotQueueARecentInviteAgain(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	store := &fakeOnboarding{storedProject: "Payments", hasAccess: true, userName: "Ali Khan",
		recent: &repositories.Invite{ID: 4, Status: "SENT"}}
	mailer := &fakeMailer{}
	svc, err := NewInviteSender(store, mailer, "", WithInviteClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewInviteSender() error = %v", err)
	}

	got, err := svc.Send("Payments", "lead@arbisoft.com", "api-key:integration-service")

	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if want := (&InviteEmail{ID: 4, Status: "SENT", Duplicate: true}); !reflect.DeepEqual(got, want) {
		t.Errorf("Send() = %+v, want %+v", got, want)
	}
	if mailer.req != nil || store.complianceCalls != 0 {
		t.Errorf("a duplicate queued %+v and read the scorecard %d times, want neither", mailer.req, store.complianceCalls)
	}
	if want := now.Add(-15 * time.Minute); !store.recentSince.Equal(want) {
		t.Errorf("RecentInvite since = %v, want %v", store.recentSince, want)
	}
}

func TestInviteSenderChecksTheMailBeforeTheScorecard(t *testing.T) {
	cases := []struct {
		name     string
		checkErr errors.Error
		want     int
	}{
		{name: "mail off", checkErr: errors.Conflict.New("mail is disabled"), want: http.StatusConflict},
		{name: "domain not allowed", checkErr: errors.BadInput.New("no valid recipients"), want: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeOnboarding{storedProject: "Payments", hasAccess: true, userName: "Ali Khan"}
			mailer := &fakeMailer{checkErr: tc.checkErr}
			svc, err := NewInviteSender(store, mailer, "")
			if err != nil {
				t.Fatalf("NewInviteSender() error = %v", err)
			}

			_, err = svc.Send("Payments", "lead@arbisoft.com", "")

			wantStatus(t, err, tc.want, "")
			if store.complianceCalls != 0 || store.accessArgs != nil || mailer.req != nil {
				t.Errorf("scorecard reads = %d, access args = %q, sent = %+v, want nothing done", store.complianceCalls, store.accessArgs, mailer.req)
			}
		})
	}
}

func TestInviteSenderSendsToAUserWithoutAName(t *testing.T) {
	store := &fakeOnboarding{storedProject: "Payments", hasAccess: true, unnamed: true}
	mailer := &fakeMailer{}
	svc, err := NewInviteSender(store, mailer, "")
	if err != nil {
		t.Fatalf("NewInviteSender() error = %v", err)
	}

	if _, err := svc.Send("Payments", "lead@arbisoft.com", ""); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if data, ok := mailer.req.Data.(mailsvc.ProjectInviteData); !ok || data.Name != "" {
		t.Errorf("Data = %+v, want an empty name", mailer.req.Data)
	}
}

func TestInviteData(t *testing.T) {
	visible := repositories.Visibility{Visible: true, Sources: "Jira"}
	cases := []struct {
		name      string
		c         repositories.Compliance
		base      string
		project   string
		wantScore string
		wantDone  []bool
		wantLink  string
	}{
		{name: "nothing set up, no link", c: repositories.Compliance{Score: "00.0%"}, wantScore: "00.0%", wantDone: []bool{false, false, false}, project: "P"},
		{name: "two set up", c: repositories.Compliance{Issue: visible, AI: visible, Score: "66.6%"}, wantScore: "66.6%", wantDone: []bool{true, false, true},
			base: "https://d.example.com", project: "P", wantLink: "https://d.example.com/projects/P"},
		{name: "all set up, name escaped in the link", c: repositories.Compliance{Issue: visible, PR: visible, AI: visible, Score: "100%"}, wantScore: "100%",
			wantDone: []bool{true, true, true}, base: "https://d.example.com/lake", project: "Team A/B?",
			wantLink: "https://d.example.com/lake/projects/Team%20A%2FB%3F"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := inviteData("Ali", tc.project, tc.c, tc.base)

			if got.Score != tc.wantScore || got.Link != tc.wantLink || got.Title != inviteTitle || got.Name != "Ali" {
				t.Errorf("inviteData() = %+v, want score %q and link %q", got, tc.wantScore, tc.wantLink)
			}
			done := make([]bool, 0, len(got.Checks))
			for _, c := range got.Checks {
				done = append(done, c.Done)
				if c.Done && c.Sources == "" || !c.Done && c.Hint == "" {
					t.Errorf("check %+v must have sources when done and a hint otherwise", c)
				}
			}
			if !reflect.DeepEqual(done, tc.wantDone) {
				t.Errorf("checks done = %v, want %v", done, tc.wantDone)
			}
		})
	}
}

func TestOnboardingConstructorsRejectNil(t *testing.T) {
	if _, err := NewProjectAccess(nil); err == nil {
		t.Error("NewProjectAccess(nil) error = nil, want an error")
	}
	if _, err := NewInviteSender(nil, &fakeMailer{}, ""); err == nil {
		t.Error("NewInviteSender(nil store) error = nil, want an error")
	}
	if _, err := NewInviteSender(&fakeOnboarding{}, nil, ""); err == nil {
		t.Error("NewInviteSender(nil mailer) error = nil, want an error")
	}
}

func TestProjectAccessMapPassesItsOptionsToTheStore(t *testing.T) {
	store := &fakeOnboarding{storedProject: "P"}
	svc, _ := NewProjectAccess(store)

	if _, err := svc.Map("P", "a@b.com", "Ali", access.RoleViewer, "editor@arbisoft.com", repositories.KeepExistingName()); err != nil {
		t.Fatalf("Map() error = %v", err)
	}

	if store.mapOptions != 1 {
		t.Errorf("MapUser got %d options, want the one Map was given", store.mapOptions)
	}
}
