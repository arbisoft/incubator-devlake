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

// Package changenotify emails the people a change reaches: when someone edits a data connection or a scope config
// that other projects use, the Editors of those projects hear about it.
package changenotify

import (
	"fmt"
	"sort"
	"strings"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/server/api/access"
	mailsvc "github.com/apache/incubator-devlake/server/services/mail"
)

const (
	// SourceConnection marks connection change emails in the email history.
	SourceConnection = "connection_changed"
	// SourceScopeConfig marks scope config change emails in the email history.
	SourceScopeConfig = "scope_config_changed"

	connectionTitle  = "A data connection was changed"
	scopeConfigTitle = "A scope config was changed"
)

// reader is what the Notifier reads. dal.Dal satisfies it.
type reader interface {
	All(dst interface{}, clauses ...dal.Clause) errors.Error
	Pluck(column string, dest interface{}, clauses ...dal.Clause) errors.Error
}

var _ reader = (dal.Dal)(nil)

// mailer queues an email and says whether mail is on. mail.Service satisfies it.
type mailer interface {
	Send(req mailsvc.SendRequest) (*mailsvc.SendResult, errors.Error)
	Status() mailsvc.Status
}

var _ mailer = (*mailsvc.Service)(nil)

// projectLister says which projects a principal reaches. access.ProjectAccess satisfies it.
type projectLister interface {
	AllowedProjects(principal *access.Principal) (names []string, all bool, err errors.Error)
}

var _ projectLister = (*access.ProjectAccess)(nil)

// Change describes one edit.
type Change struct {
	// Actor is who edited. Its own projects are left out of the notice, and so is its own address.
	Actor *access.Principal
	// ChangedBy is how the email names the actor, for example their address.
	ChangedBy string
	// Plugin is the plugin the connection or scope config belongs to, for example "github".
	Plugin string
	// Name is the display name of the connection or scope config. It is never a token or any other secret.
	Name string
}

// Notifier sends change emails. Its methods never return an error: a notice that can't be sent is logged, and the
// edit that caused it still stands. It is safe for concurrent use.
type Notifier struct {
	db       reader
	mail     mailer
	projects projectLister
	logger   log.Logger
}

// New returns a Notifier. None of the arguments may be nil.
func New(db reader, mail mailer, projects projectLister, logger log.Logger) (*Notifier, errors.Error) {
	if db == nil || mail == nil || projects == nil || logger == nil {
		return nil, errors.Default.New("change notifier: nil dependency")
	}
	return &Notifier{db: db, mail: mail, projects: projects, logger: logger}, nil
}

// ConnectionChanged emails the Editors of the other projects that use the connection, and every admin. The email
// names the connection, the projects and who changed it, and never carries the token.
func (n *Notifier) ConnectionChanged(change Change, connectionID uint64) {
	if !n.mailOn(SourceConnection) {
		return
	}
	using, err := n.projectsUsingConnection(change.Plugin, connectionID)
	if err != nil {
		n.logger.Error(err, "change notice: look up the projects of connection %s:%d", change.Plugin, connectionID)
		return
	}
	others, err := n.otherProjects(change.Actor, using)
	if err != nil {
		n.logger.Error(err, "change notice: look up the actor's projects")
		return
	}
	if len(others) == 0 {
		return
	}
	// A failed lookup leaves out only its own people: the admins still hear when the editors can't be read, and
	// the other way round.
	recipients, err := n.editorRecipients(others)
	if err != nil {
		n.logger.Error(err, "change notice: look up the editors of connection %s:%d", change.Plugin, connectionID)
		recipients = make(map[string][]string)
	}
	admins, err := n.adminEmails()
	if err != nil {
		n.logger.Error(err, "change notice: look up the admins")
	}
	for _, email := range admins {
		recipients[email] = using
	}
	delete(recipients, actorEmail(change))
	sourceID := fmt.Sprintf("%s:%d", change.Plugin, connectionID)
	n.sendAll(SourceConnection, sourceID, recipients, func(email string) (string, interface{}) {
		return mailsvc.TemplateConnectionChanged, mailsvc.ConnectionChangedData{
			Title: connectionTitle, Plugin: change.Plugin, ConnectionName: change.Name,
			ChangedBy: change.ChangedBy, Projects: recipients[email],
		}
	}, change.ChangedBy)
}

// ScopeConfigChanged emails the Editors of the other projects in using, which are the projects that use the scope
// config. Admins are not told.
func (n *Notifier) ScopeConfigChanged(change Change, scopeConfigID uint64, using []string) {
	if !n.mailOn(SourceScopeConfig) {
		return
	}
	others, err := n.otherProjects(change.Actor, using)
	if err != nil {
		n.logger.Error(err, "change notice: look up the actor's projects")
		return
	}
	if len(others) == 0 {
		return
	}
	recipients, err := n.editorRecipients(others)
	if err != nil {
		n.logger.Error(err, "change notice: look up the editors of scope config %s:%d", change.Plugin, scopeConfigID)
		return
	}
	delete(recipients, actorEmail(change))
	sourceID := fmt.Sprintf("%s:%d", change.Plugin, scopeConfigID)
	n.sendAll(SourceScopeConfig, sourceID, recipients, func(email string) (string, interface{}) {
		return mailsvc.TemplateScopeConfigChanged, mailsvc.ScopeConfigChangedData{
			Title: scopeConfigTitle, Plugin: change.Plugin, ScopeConfigName: change.Name,
			ChangedBy: change.ChangedBy, Projects: recipients[email],
		}
	}, change.ChangedBy)
}

// mailOn reports whether mail is on, so no lookup runs for a notice that can't be sent.
func (n *Notifier) mailOn(source string) bool {
	if n.mail.Status().Enabled {
		return true
	}
	n.logger.Debug("change notice: mail is off source=%s", source)
	return false
}

// sendAll queues one email per recipient, each built by content, and logs one line with how many were queued and
// how many were not. The history records each email against sourceID, the plugin and id of what changed.
func (n *Notifier) sendAll(source, sourceID string, recipients map[string][]string, content func(email string) (string, interface{}), sentBy string) {
	sent, skipped := 0, 0
	for _, email := range sortedKeys(recipients) {
		template, data := content(email)
		_, err := n.mail.Send(mailsvc.SendRequest{
			Template: template, Data: data, Recipients: []string{email}, Source: source, SourceID: sourceID, SentBy: sentBy,
		})
		if err != nil {
			// The address may be outside the allowed domains. The edit already happened.
			skipped++
			n.logger.Debug("change notice: not sent source=%s source_id=%s reason=%s", source, sourceID, err.Messages().Get())
			continue
		}
		sent++
	}
	if sent+skipped > 0 {
		n.logger.Info("change notice: source=%s source_id=%s sent=%d skipped=%d", source, sourceID, sent, skipped)
	}
}

// otherProjects returns the projects in using that the actor does not reach. An admin reaches all of them, but has no
// project of their own, so every project counts for them.
func (n *Notifier) otherProjects(actor *access.Principal, using []string) ([]string, errors.Error) {
	if len(using) == 0 {
		return nil, nil
	}
	if actor.IsAdmin() {
		return using, nil
	}
	own, _, err := n.projects.AllowedProjects(actor)
	if err != nil {
		return nil, err
	}
	mine := make(map[string]bool, len(own))
	for _, name := range own {
		mine[name] = true
	}
	others := make([]string, 0, len(using))
	for _, name := range using {
		if !mine[name] {
			others = append(others, name)
		}
	}
	return others, nil
}

func (n *Notifier) projectsUsingConnection(plugin string, connectionID uint64) ([]string, errors.Error) {
	var names []string
	err := n.db.Pluck("DISTINCT b.project_name", &names,
		dal.From("_devlake_blueprint_connections bc"),
		dal.Join("JOIN _devlake_blueprints b ON b.id = bc.blueprint_id"),
		dal.Where("bc.plugin_name = ? AND bc.connection_id = ? AND b.project_name <> ''", plugin, connectionID),
		dal.Orderby("b.project_name"),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "list the projects that use a connection")
	}
	return names, nil
}

type editorRow struct {
	Email       string
	ProjectName string
}

// editorRecipients returns, for each active Editor mapped to any of projects, the projects of theirs in that list.
func (n *Notifier) editorRecipients(projects []string) (map[string][]string, errors.Error) {
	var rows []editorRow
	err := n.db.All(&rows,
		dal.Select("LOWER(u.email) AS email, m.project_name AS project_name"),
		dal.From("user_project_mapping m"),
		dal.Join("JOIN auth_access_users u ON LOWER(u.email) = LOWER(m.user_login)"),
		dal.Where("u.role = ? AND u.status = ? AND u.hidden_at IS NULL AND m.project_name IN ?", access.RoleEditor, access.StatusActive, projects),
		dal.Orderby("m.project_name"),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "list the editors of projects")
	}
	recipients := make(map[string][]string)
	for _, row := range rows {
		recipients[row.Email] = append(recipients[row.Email], row.ProjectName)
	}
	return recipients, nil
}

func (n *Notifier) adminEmails() ([]string, errors.Error) {
	var emails []string
	err := n.db.Pluck("LOWER(email)", &emails,
		dal.From(&access.AccessUser{}),
		dal.Where("role = ? AND status = ? AND hidden_at IS NULL AND email <> ''", access.RoleCustomerAdmin, access.StatusActive),
		dal.Orderby("email"),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "list the admins")
	}
	return emails, nil
}

// actorEmail is the actor's address in the lower case the recipients use, so the actor never mails themselves.
func actorEmail(change Change) string {
	if change.Actor == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(change.Actor.Email))
}

func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
