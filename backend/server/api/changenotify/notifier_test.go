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

package changenotify

import (
	"reflect"
	"strings"
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/server/api/access"
	mailsvc "github.com/apache/incubator-devlake/server/services/mail"
)

// fakeReader answers the notifier's three queries by the column or shape it asks for.
type fakeReader struct {
	using   []string
	editors []editorRow
	admins  []string
	failOn  string // "using", "editors" or "admins"
}

func (f *fakeReader) Pluck(column string, dest interface{}, _ ...dal.Clause) errors.Error {
	switch column {
	case "DISTINCT b.project_name":
		if f.failOn == "using" {
			return errors.Default.New("db")
		}
		*dest.(*[]string) = f.using
	case "LOWER(email)":
		if f.failOn == "admins" {
			return errors.Default.New("db")
		}
		*dest.(*[]string) = f.admins
	}
	return nil
}

func (f *fakeReader) All(dst interface{}, _ ...dal.Clause) errors.Error {
	if f.failOn == "editors" {
		return errors.Default.New("db")
	}
	*dst.(*[]editorRow) = f.editors
	return nil
}

// quietLogger drops every message. The notifier only calls the four level methods.
type quietLogger struct{ log.Logger }

func (quietLogger) Debug(string, ...interface{})        {}
func (quietLogger) Info(string, ...interface{})         {}
func (quietLogger) Warn(error, string, ...interface{})  {}
func (quietLogger) Error(error, string, ...interface{}) {}

type fakeMailer struct {
	sent []mailsvc.SendRequest
	err  errors.Error
	off  bool
}

func (f *fakeMailer) Status() mailsvc.Status { return mailsvc.Status{Enabled: !f.off} }

func (f *fakeMailer) Send(req mailsvc.SendRequest) (*mailsvc.SendResult, errors.Error) {
	f.sent = append(f.sent, req)
	return &mailsvc.SendResult{}, f.err
}

type fakeProjects struct {
	own []string
	err errors.Error
}

func (f fakeProjects) AllowedProjects(*access.Principal) ([]string, bool, errors.Error) {
	return f.own, false, f.err
}

var (
	editorActor = &access.Principal{Role: access.RoleEditor, Email: "Actor@Example.com"}
	adminActor  = &access.Principal{Role: access.RoleCustomerAdmin, Email: "boss@example.com"}
)

func newNotifier(t *testing.T, db *fakeReader, mail *fakeMailer, own []string) *Notifier {
	t.Helper()
	n, err := New(db, mail, fakeProjects{own: own}, quietLogger{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return n
}

func recipientsOf(sent []mailsvc.SendRequest) []string {
	var out []string
	for _, req := range sent {
		out = append(out, req.Recipients...)
	}
	return out
}

func TestNewRejectsNil(t *testing.T) {
	if _, err := New(nil, &fakeMailer{}, fakeProjects{}, quietLogger{}); err == nil {
		t.Error("New(nil db) error = nil")
	}
	if _, err := New(&fakeReader{}, nil, fakeProjects{}, quietLogger{}); err == nil {
		t.Error("New(nil mail) error = nil")
	}
	if _, err := New(&fakeReader{}, &fakeMailer{}, nil, quietLogger{}); err == nil {
		t.Error("New(nil projects) error = nil")
	}
	if _, err := New(&fakeReader{}, &fakeMailer{}, fakeProjects{}, nil); err == nil {
		t.Error("New(nil logger) error = nil")
	}
}

func TestConnectionChangedTellsOtherProjectsEditorsAndAdmins(t *testing.T) {
	db := &fakeReader{
		using: []string{"Mine", "Other", "Third"},
		editors: []editorRow{
			{Email: "actor@example.com", ProjectName: "Other"},
			{Email: "carol@example.com", ProjectName: "Other"},
			{Email: "carol@example.com", ProjectName: "Third"},
			{Email: "dave@example.com", ProjectName: "Third"},
		},
		admins: []string{"boss@example.com"},
	}
	mail := &fakeMailer{}
	n := newNotifier(t, db, mail, []string{"Mine"})

	n.ConnectionChanged(Change{Actor: editorActor, ChangedBy: "Actor@Example.com", Plugin: "github", Name: "Main GitHub"}, 4)

	if got, want := recipientsOf(mail.sent), []string{"boss@example.com", "carol@example.com", "dave@example.com"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("recipients = %q, want %q: the actor is left out, other projects' editors and the admins are told", got, want)
	}
	byEmail := map[string]mailsvc.ConnectionChangedData{}
	for _, req := range mail.sent {
		if req.Template != mailsvc.TemplateConnectionChanged || req.Source != SourceConnection || req.SentBy != "Actor@Example.com" {
			t.Errorf("request = %+v, want the connection template, source and sender", req)
		}
		byEmail[req.Recipients[0]] = req.Data.(mailsvc.ConnectionChangedData)
	}
	if got := byEmail["carol@example.com"]; got.ConnectionName != "Main GitHub" || got.Plugin != "github" || got.ChangedBy != "Actor@Example.com" ||
		!reflect.DeepEqual(got.Projects, []string{"Other", "Third"}) {
		t.Errorf("carol's data = %+v", got)
	}
	if got := byEmail["boss@example.com"].Projects; !reflect.DeepEqual(got, []string{"Mine", "Other", "Third"}) {
		t.Errorf("the admin hears of every project that uses it, got %q", got)
	}
}

func TestConnectionChangedSendsNothingWhenOnlyTheActorsProjectsUseIt(t *testing.T) {
	db := &fakeReader{using: []string{"Mine"}, editors: []editorRow{{Email: "carol@example.com", ProjectName: "Mine"}}, admins: []string{"boss@example.com"}}
	mail := &fakeMailer{}
	n := newNotifier(t, db, mail, []string{"Mine"})

	n.ConnectionChanged(Change{Actor: editorActor, Plugin: "github", Name: "x"}, 4)

	if len(mail.sent) != 0 {
		t.Errorf("sent %d emails, want none: no other project uses the connection", len(mail.sent))
	}
}

func TestConnectionChangedByAnAdminTellsEditorsOfEveryProject(t *testing.T) {
	db := &fakeReader{using: []string{"A"}, editors: []editorRow{{Email: "carol@example.com", ProjectName: "A"}}, admins: []string{"boss@example.com", "other.admin@example.com"}}
	mail := &fakeMailer{}
	n := newNotifier(t, db, mail, nil)

	n.ConnectionChanged(Change{Actor: adminActor, ChangedBy: "boss@example.com", Plugin: "jira", Name: "Jira"}, 1)

	if got, want := recipientsOf(mail.sent), []string{"carol@example.com", "other.admin@example.com"}; !reflect.DeepEqual(got, want) {
		t.Errorf("recipients = %q, want %q: the admin who changed it is not told", got, want)
	}
}

func TestConnectionChangedNeverCarriesASecret(t *testing.T) {
	db := &fakeReader{using: []string{"A"}, editors: []editorRow{{Email: "carol@example.com", ProjectName: "A"}}}
	mail := &fakeMailer{}
	n := newNotifier(t, db, mail, nil)

	n.ConnectionChanged(Change{Actor: adminActor, Plugin: "github", Name: "Main"}, 1)

	for _, field := range reflect.VisibleFields(reflect.TypeOf(mailsvc.ConnectionChangedData{})) {
		if name := strings.ToLower(field.Name); strings.Contains(name, "token") || strings.Contains(name, "secret") || strings.Contains(name, "password") {
			t.Errorf("ConnectionChangedData has the field %s: change emails never carry a credential", field.Name)
		}
	}
}

func TestScopeConfigChangedTellsEditorsOnly(t *testing.T) {
	db := &fakeReader{
		editors: []editorRow{{Email: "carol@example.com", ProjectName: "Other"}, {Email: "actor@example.com", ProjectName: "Other"}},
		admins:  []string{"boss@example.com"},
	}
	mail := &fakeMailer{}
	n := newNotifier(t, db, mail, []string{"Mine"})

	n.ScopeConfigChanged(Change{Actor: editorActor, ChangedBy: "actor@example.com", Plugin: "github", Name: "Default"}, 7, []string{"Mine", "Other"})

	if got, want := recipientsOf(mail.sent), []string{"carol@example.com"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("recipients = %q, want %q: admins are not told of scope configs", got, want)
	}
	data := mail.sent[0].Data.(mailsvc.ScopeConfigChangedData)
	if mail.sent[0].Template != mailsvc.TemplateScopeConfigChanged || mail.sent[0].Source != SourceScopeConfig ||
		data.ScopeConfigName != "Default" || !reflect.DeepEqual(data.Projects, []string{"Other"}) {
		t.Errorf("request = %+v, data = %+v", mail.sent[0], data)
	}
}

func TestScopeConfigChangedWithNoOtherProjectSendsNothing(t *testing.T) {
	for name, using := range map[string][]string{"none use it": nil, "only mine": {"Mine"}} {
		t.Run(name, func(t *testing.T) {
			mail := &fakeMailer{}
			n := newNotifier(t, &fakeReader{editors: []editorRow{{Email: "carol@example.com", ProjectName: "Mine"}}}, mail, []string{"Mine"})

			n.ScopeConfigChanged(Change{Actor: editorActor, Name: "Default"}, 7, using)

			if len(mail.sent) != 0 {
				t.Errorf("sent %d emails, want none", len(mail.sent))
			}
		})
	}
}

func TestChangedNoticesSurviveFailures(t *testing.T) {
	cases := []struct {
		name   string
		failOn string
		mail   *fakeMailer
		own    fakeProjects
	}{
		{name: "project lookup fails", failOn: "using", mail: &fakeMailer{}},
		{name: "editor lookup fails", failOn: "editors", mail: &fakeMailer{}},
		{name: "admin lookup fails", failOn: "admins", mail: &fakeMailer{}},
		{name: "mail is off", mail: &fakeMailer{err: errors.Conflict.New("mail is disabled")}},
		{name: "the actor's projects cannot be read", mail: &fakeMailer{}, own: fakeProjects{err: errors.Default.New("db")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := &fakeReader{using: []string{"Other"}, editors: []editorRow{{Email: "carol@example.com", ProjectName: "Other"}}, failOn: tc.failOn}
			n, _ := New(db, tc.mail, tc.own, quietLogger{})

			n.ConnectionChanged(Change{Actor: editorActor, Plugin: "github", Name: "x"}, 1)
			n.ScopeConfigChanged(Change{Actor: editorActor, Plugin: "github", Name: "x"}, 1, []string{"Other"})
		})
	}
}

func TestConnectionChangedStillTellsWhomItCanRead(t *testing.T) {
	cases := []struct {
		name   string
		failOn string
		want   []string
	}{
		{name: "the editors can't be read, the admins still hear", failOn: "editors", want: []string{"boss@example.com"}},
		{name: "the admins can't be read, the editors still hear", failOn: "admins", want: []string{"carol@example.com"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := &fakeReader{using: []string{"Other"}, editors: []editorRow{{Email: "carol@example.com", ProjectName: "Other"}},
				admins: []string{"boss@example.com"}, failOn: tc.failOn}
			mail := &fakeMailer{}

			newNotifier(t, db, mail, nil).ConnectionChanged(Change{Actor: editorActor, Plugin: "github", Name: "x"}, 1)

			if got := recipientsOf(mail.sent); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recipients = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestChangedNoticesNameWhatChanged(t *testing.T) {
	db := &fakeReader{using: []string{"Other"}, editors: []editorRow{{Email: "carol@example.com", ProjectName: "Other"}}}
	mail := &fakeMailer{}
	n := newNotifier(t, db, mail, nil)

	n.ConnectionChanged(Change{Actor: editorActor, Plugin: "github", Name: "x"}, 4)
	n.ScopeConfigChanged(Change{Actor: editorActor, Plugin: "jira", Name: "y"}, 9, []string{"Other"})

	var got []string
	for _, req := range mail.sent {
		got = append(got, req.SourceID)
	}
	if want := []string{"github:4", "jira:9"}; !reflect.DeepEqual(got, want) {
		t.Errorf("source ids = %q, want %q: the history names the connection or scope config", got, want)
	}
}

func TestChangedNoticesLookNothingUpWhenMailIsOff(t *testing.T) {
	db := &fakeReader{using: []string{"Other"}, editors: []editorRow{{Email: "carol@example.com", ProjectName: "Other"}}, failOn: "using"}
	mail := &fakeMailer{off: true}
	logger := &countingLogger{}
	n, _ := New(db, mail, fakeProjects{}, logger)

	n.ConnectionChanged(Change{Actor: editorActor, Plugin: "github", Name: "x"}, 1)
	n.ScopeConfigChanged(Change{Actor: editorActor, Plugin: "github", Name: "x"}, 1, []string{"Other"})

	if len(mail.sent) != 0 || logger.errors != 0 {
		t.Errorf("sent %d, logged %d errors; want nothing sent and no lookup run", len(mail.sent), logger.errors)
	}
}

// countingLogger counts the error lines and drops the rest.
type countingLogger struct {
	quietLogger
	errors int
}

func (l *countingLogger) Error(error, string, ...interface{}) { l.errors++ }
