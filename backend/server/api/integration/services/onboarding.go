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
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/integration/repositories"
	mailsvc "github.com/apache/incubator-devlake/server/services/mail"
)

const (
	// maxColumnLength is the size of the users and user_project_mapping columns the values are stored in.
	maxColumnLength = 255
	// inviteDedupWindow is how long an invite stops another one for the same email and project, so a caller that
	// retries a slow request doesn't email the user again.
	inviteDedupWindow = 15 * time.Minute
	// inviteTitle is the heading of the project invite email.
	inviteTitle = "Your DevLake project is ready"
	// viewerInviteTitle is the heading of the viewer invite email.
	viewerInviteTitle = "You are invited to view a DevLake project"
	// projectPagePath is config-ui's project page, followed by the escaped project name.
	projectPagePath = "/projects/"
)

// displayName is a person's name: letters of any script with their marks, spaces (including the no-break space), the
// zero-width non-joiner and . ' ’ - ‐, starting with a letter or mark. The name is printed in an email, so line
// breaks, digits, commas and the : and / of a link are kept out.
var displayName = regexp.MustCompile(`^[\p{L}\p{M}][\p{L}\p{M} \x{00A0}\x{200C}.'\x{2019}\-\x{2010}]*$`)

// projectFinder finds a project's stored name. repositories.Onboarding satisfies it.
type projectFinder interface {
	ProjectName(name string) (string, bool, errors.Error)
}

// accessStore is what ProjectAccess needs. repositories.Onboarding satisfies it.
type accessStore interface {
	projectFinder
	MapUser(email, name, projectName, role, actor string, opts ...repositories.MapOption) (repositories.UserMapping, errors.Error)
}

// inviteStore is what InviteSender reads. repositories.Onboarding satisfies it.
type inviteStore interface {
	projectFinder
	HasAccess(email, projectName string) (bool, errors.Error)
	AccessRole(email string) (role string, found, blocked bool, err errors.Error)
	UserName(email string) (string, bool, errors.Error)
	RecentInvite(email, projectName string, since time.Time) (*repositories.Invite, errors.Error)
	Compliance(projectName string) (*repositories.Compliance, errors.Error)
}

// inviteMailer checks and queues an email. mail.Service satisfies it.
type inviteMailer interface {
	CheckRecipient(email string) errors.Error
	Send(req mailsvc.SendRequest) (*mailsvc.SendResult, errors.Error)
}

var (
	_ accessStore  = (*repositories.Onboarding)(nil)
	_ inviteStore  = (*repositories.Onboarding)(nil)
	_ inviteMailer = (*mailsvc.Service)(nil)
)

// ProjectAccess gives a user access to a project for the Integration Service, and keeps the user's name from the
// ERP in DevLake's users table. It is safe for concurrent use.
type ProjectAccess struct {
	store accessStore
}

// NewProjectAccess returns the service. store must not be nil.
func NewProjectAccess(store accessStore) (*ProjectAccess, errors.Error) {
	if store == nil {
		return nil, errors.Default.New("project access service: nil store")
	}
	return &ProjectAccess{store: store}, nil
}

// Map creates or renames the user with email and gives them access to projectName. name is optional: an empty one
// creates the user without a name and never replaces a stored name. A name that is too long or has characters a name
// can't have is ignored: access is still granted, the stored name is kept and the result has NameIgnored set. Calling
// it again changes nothing. The result's flags are this call's view: calls for the same user that run at once may
// each report created while only one of their names is kept. It returns a BadInput error naming the field when
// projectName or email is invalid, and a NotFound error when the project doesn't exist. Any email domain is accepted.
// role is the access role a new user gets (access.RoleEditor or access.RoleViewer); a user who already has a role keeps
// it. actor is who asked, for the audit event of a new user. A user an administrator blocked is refused with a
// Forbidden error and nothing changes.
func (s *ProjectAccess) Map(projectName, email, name, role, actor string, opts ...repositories.MapOption) (*ProjectUserMapping, errors.Error) {
	projectName, email, err := projectAndEmail(projectName, email)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	nameIgnored := name != "" && (utf8.RuneCountInString(name) > maxColumnLength || !displayName.MatchString(name))
	if nameIgnored {
		name = ""
	}
	stored, err := findProject(s.store, projectName)
	if err != nil {
		return nil, err
	}
	result, err := s.store.MapUser(email, name, stored, role, actor, opts...)
	if err != nil {
		return nil, err
	}
	return &ProjectUserMapping{
		ProjectName: stored, Email: email,
		UserCreated: result.UserCreated, NameUpdated: result.NameUpdated, AccessCreated: result.AccessCreated,
		NameIgnored: nameIgnored, Role: result.Role,
	}, nil
}

// InviteSender queues the email that tells a user their project is ready and what its compliance scorecard still
// needs. It is safe for concurrent use.
type InviteSender struct {
	store       inviteStore
	mailer      inviteMailer
	linkBaseURL string
	now         func() time.Time
}

// InviteOption changes an InviteSender.
type InviteOption func(*InviteSender)

// WithInviteClock replaces the clock; tests pass a fixed time.
func WithInviteClock(now func() time.Time) InviteOption {
	return func(s *InviteSender) { s.now = now }
}

// NewInviteSender returns the service. store and mailer must not be nil. linkBaseURL is config-ui's public address
// without a trailing /, or empty to send the email without a link.
func NewInviteSender(store inviteStore, mailer inviteMailer, linkBaseURL string, opts ...InviteOption) (*InviteSender, errors.Error) {
	if store == nil || mailer == nil {
		return nil, errors.Default.New("invite sender: nil dependency")
	}
	s := &InviteSender{store: store, mailer: mailer, linkBaseURL: linkBaseURL, now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

// Send queues a project invite to email, which must already have access to projectName and a users row from
// ProjectAccess.Map. When an invite to the same email and project was queued within inviteDedupWindow, none is
// queued and that one is returned with Duplicate set; two calls at the same moment can still both queue. sentBy is
// recorded in the history. It returns a BadInput error for invalid input or a recipient outside
// MAIL_ALLOWED_RECIPIENT_DOMAINS, a NotFound error when the project, the access or the user is missing, and a
// Conflict error when mail is off.
func (s *InviteSender) Send(projectName, email, sentBy string) (*InviteEmail, errors.Error) {
	projectName, email, err := projectAndEmail(projectName, email)
	if err != nil {
		return nil, err
	}
	// Before any query: the scorecard below is built for every project, and a mail that can't be sent needs none.
	if err := s.mailer.CheckRecipient(email); err != nil {
		return nil, err
	}
	stored, err := findProject(s.store, projectName)
	if err != nil {
		return nil, err
	}
	hasAccess, err := s.store.HasAccess(email, stored)
	if err != nil {
		return nil, err
	}
	if !hasAccess {
		return nil, errors.NotFound.New("the user has no access to this project: call map-project-user first")
	}
	name, found, err := s.store.UserName(email)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.NotFound.New("user not found: call map-project-user first")
	}
	recent, err := s.store.RecentInvite(email, stored, s.now().UTC().Add(-inviteDedupWindow))
	if err != nil {
		return nil, err
	}
	if recent != nil {
		return &InviteEmail{ID: recent.ID, Status: recent.Status, Duplicate: true}, nil
	}
	template, data, err := s.invite(email, name, stored)
	if err != nil {
		return nil, err
	}
	queued, err := s.mailer.Send(mailsvc.SendRequest{
		Template:    template,
		Data:        data,
		Recipients:  []string{email},
		ProjectName: stored,
		Source:      repositories.InviteSource,
		// The project has its own column; the email alone always fits source_id's 255 characters.
		SourceID: email,
		SentBy:   sentBy,
	})
	if err != nil {
		return nil, err
	}
	return &InviteEmail{ID: queued.ID, Status: queued.Status}, nil
}

// invite picks the email for the user's role. A Viewer gets a short invitation to view the project. Anyone else gets
// the project invite with the compliance scorecard, which only people who can act on it need.
func (s *InviteSender) invite(email, name, projectName string) (string, interface{}, errors.Error) {
	role, found, blocked, err := s.store.AccessRole(email)
	if err != nil {
		return "", nil, err
	}
	if blocked {
		return "", nil, errors.Forbidden.New(access.BlockedUserMessage, errors.WithData(access.ErrCodeUserBlocked))
	}
	if found && role == access.RoleViewer {
		return mailsvc.TemplateViewerInvite, viewerInviteData(name, projectName, s.linkBaseURL), nil
	}
	compliance, err := s.store.Compliance(projectName)
	if err != nil {
		return "", nil, err
	}
	return mailsvc.TemplateProjectInvite, inviteData(name, projectName, *compliance, s.linkBaseURL), nil
}

// viewerInviteData fills the viewer invite template. It does no I/O.
func viewerInviteData(name, projectName, linkBaseURL string) mailsvc.ViewerInviteData {
	data := mailsvc.ViewerInviteData{Title: viewerInviteTitle, Name: name, ProjectName: projectName}
	if linkBaseURL != "" {
		data.Link = linkBaseURL + projectPagePath + url.PathEscape(projectName)
	}
	return data
}

// inviteData fills the project invite template. It does no I/O.
func inviteData(name, projectName string, c repositories.Compliance, linkBaseURL string) mailsvc.ProjectInviteData {
	checks := []mailsvc.InviteCheck{
		check("Ticketing system", c.Issue, "Connect Jira, Plane or another issue tracker to the project."),
		check("Version control", c.PR, "Connect GitHub, GitLab or another code host to the project."),
		check("AI usage visibility", c.AI, "Connect Claude Code, GitHub Copilot, Cursor or another AI tool to the project."),
	}
	// the score comes from the scorecard row, so the email shows what the readiness card shows
	data := mailsvc.ProjectInviteData{Title: inviteTitle, Name: name, ProjectName: projectName, Checks: checks, Score: c.Score}
	if linkBaseURL != "" {
		data.Link = linkBaseURL + projectPagePath + url.PathEscape(projectName)
	}
	return data
}

func check(label string, v repositories.Visibility, hint string) mailsvc.InviteCheck {
	if v.Visible {
		return mailsvc.InviteCheck{Label: label, Done: true, Sources: v.Sources}
	}
	return mailsvc.InviteCheck{Label: label, Hint: hint}
}

// projectAndEmail trims projectName and checks it is present, and checks and lowercases email. Errors are BadInput
// and name the field.
func projectAndEmail(projectName, email string) (string, string, errors.Error) {
	projectName = strings.TrimSpace(projectName)
	if projectName == "" {
		return "", "", errors.BadInput.New("projectName is required")
	}
	if utf8.RuneCountInString(projectName) > maxColumnLength {
		return "", "", errors.BadInput.New(fmt.Sprintf("projectName must be at most %d characters", maxColumnLength))
	}
	normalized, err := normalizeEmail(email)
	if err != nil {
		return "", "", err
	}
	if len(normalized) > maxColumnLength {
		return "", "", errors.BadInput.New(fmt.Sprintf("email must be at most %d characters", maxColumnLength))
	}
	return projectName, normalized, nil
}

// findProject returns the stored name of projectName, or a NotFound error.
func findProject(store projectFinder, projectName string) (string, errors.Error) {
	stored, found, err := store.ProjectName(projectName)
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.NotFound.New("project not found")
	}
	return stored, nil
}
