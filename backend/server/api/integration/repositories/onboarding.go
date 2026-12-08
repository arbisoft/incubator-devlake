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

package repositories

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/services"
)

// userIDPrefix starts the id of every users row the Integration Service creates. Other sources keep their own rows,
// which this repository never changes.
const userIDPrefix = "integration:User:"

// InviteSource marks project invites in the email history.
const InviteSource = "integration_invite"

// visibleMark starts a compliance scorecard column when the project has that kind of data; the sources follow it.
// It must match compliance_scorecard.sql.
const visibleMark = "✅ "

// onboardingDB is what Onboarding needs from the DAL. dal.Dal satisfies it.
type onboardingDB interface {
	All(dst interface{}, clauses ...dal.Clause) errors.Error
	Count(clauses ...dal.Clause) (int64, errors.Error)
	First(dst interface{}, clauses ...dal.Clause) errors.Error
	IsErrorNotFound(err error) bool
	IsDuplicationError(err error) bool
	Create(entity interface{}, clauses ...dal.Clause) errors.Error
	Begin() dal.Transaction
}

var _ onboardingDB = (dal.Dal)(nil)

// UserMapping says what MapUser changed.
type UserMapping struct {
	UserCreated   bool
	NameUpdated   bool
	AccessCreated bool
	// Role is the access role the user has now: the role MapUser was given for a new access-directory row, or the
	// role the user already had.
	Role string
}

// Visibility is one compliance scorecard check of a project.
type Visibility struct {
	Visible bool
	Sources string // the tools with data, for example "Jira, Plane"; empty when not visible
}

// Compliance is a project's compliance scorecard row.
type Compliance struct {
	Issue Visibility // ticketing
	PR    Visibility // version control
	AI    Visibility // AI usage
	Score string     // as the readiness card shows it, without its icon, for example "33.3%"
}

// Invite is a project invite already in the email history.
type Invite struct {
	ID     uint64
	Status string // QUEUED, SENT or FAILED
}

// Onboarding reads and writes what the Integration Service needs to give a user a project: projects, the users rows
// it owns, user_project_mapping and the compliance scorecard. Emails must be lowercased by the caller. It is safe for
// concurrent use.
type Onboarding struct {
	db onboardingDB
}

// NewOnboarding returns a repository that works through db, which must not be nil.
func NewOnboarding(db onboardingDB) (*Onboarding, errors.Error) {
	if db == nil {
		return nil, errors.Default.New("onboarding repository: nil db")
	}
	return &Onboarding{db: db}, nil
}

// UserID is the id of the users row the Integration Service owns for email. It is a hash, so the same email always
// gives the same id and the id fits the 255-character column whatever the email's length.
func UserID(email string) string {
	sum := sha256.Sum256([]byte(email))
	return userIDPrefix + hex.EncodeToString(sum[:])
}

// ProjectName returns the stored name of the project called name, and false when there is none. The match follows
// the column's collation, so the stored name is the one to use from then on.
func (r *Onboarding) ProjectName(name string) (string, bool, errors.Error) {
	var names []string
	if err := r.db.All(&names, dal.Select("name"), dal.From(&models.Project{}), dal.Where("name = ?", name), dal.Limit(1)); err != nil {
		return "", false, errors.Default.Wrap(err, "look up the project")
	}
	if len(names) == 0 {
		return "", false, nil
	}
	return names[0], true, nil
}

// MapOption changes how MapUser treats a person who already has a users row.
type MapOption func(*mapOptions)

type mapOptions struct {
	keepExistingName bool
}

// KeepExistingName makes MapUser use the name only when it creates the users row. An existing row keeps its name.
// The row is shared by every project, so a caller who may change only one project passes it.
func KeepExistingName() MapOption {
	return func(o *mapOptions) { o.keepExistingName = true }
}

// MapUser makes sure email has an access-directory row (an invitation row with the given role when it has none, see
// access.EnsurePlaceholderUser; actor goes in its audit event), creates or renames the users row the Integration
// Service owns for email, and gives email access to projectName, in one transaction: either all are saved or none is.
// A user an administrator blocked is refused with a Forbidden error and nothing is saved. An existing user keeps
// their role. projectName must be a stored name.
//
// Concurrent calls for one email leave the right rows, but their results can overstate what each one changed: each
// may see no row and report it created, while the inserts after the first do nothing, names included. There is no
// lock, because SELECT ... FOR UPDATE on a row that doesn't exist yet takes a gap lock in MySQL and can deadlock.
// When two calls insert the person's access row at once, the loser is retried once in a new transaction.
//
// The org plugin's users.csv upload deletes every users row, this one included. Calling MapUser again restores it.
func (r *Onboarding) MapUser(email, name, projectName, role, actor string, opts ...MapOption) (UserMapping, errors.Error) {
	var options mapOptions
	for _, opt := range opts {
		opt(&options)
	}
	result, err := r.mapUserOnce(email, name, projectName, role, actor, options)
	if err != nil && err.GetData() == access.ErrCodeUserAddedConcurrently {
		// Another request added the person's access row first. This transaction is gone; a new one finds that row.
		return r.mapUserOnce(email, name, projectName, role, actor, options)
	}
	return result, err
}

// mapUserOnce is one attempt of MapUser, in one transaction.
func (r *Onboarding) mapUserOnce(email, name, projectName, role, actor string, options mapOptions) (result UserMapping, err errors.Error) {
	tx := r.db.Begin()
	defer func() {
		if err != nil {
			// The write error is the one to report; a failed rollback is dropped with the transaction.
			_ = tx.Rollback()
		}
	}()
	placeholder, err := access.EnsurePlaceholderUser(tx, actor, email, role)
	if err != nil {
		return UserMapping{}, err
	}
	result.Role = placeholder.Role
	if result.UserCreated, result.NameUpdated, err = saveUser(tx, email, name, options); err != nil {
		return UserMapping{}, err
	}
	if result.AccessCreated, err = saveMapping(tx, email, projectName); err != nil {
		return UserMapping{}, err
	}
	if err = tx.Commit(); err != nil {
		return UserMapping{}, errors.Default.Wrap(err, "commit the user and project access")
	}
	return result, nil
}

// AccessRole returns the access role of the active directory user with email. found is false when there is no such
// user, and blocked is true when an administrator disabled or hid them.
func (r *Onboarding) AccessRole(email string) (role string, found, blocked bool, err errors.Error) {
	role, blocked, found, err = access.LookupAccessRole(r.db, email)
	return role, found, blocked, err
}

// saveUser creates the user row, or updates its name when a different one is given and options allow it. An empty
// name never replaces a stored one.
func saveUser(tx dal.Transaction, email, name string, options mapOptions) (created, renamed bool, err errors.Error) {
	id := UserID(email)
	var existing []crossdomain.User
	if err = tx.All(&existing, dal.Where("id = ?", id), dal.Limit(1)); err != nil {
		return false, false, errors.Default.Wrap(err, "look up the user")
	}
	if len(existing) == 0 {
		user := &crossdomain.User{DomainEntity: domainlayer.NewDomainEntity(id), Email: email, Name: name}
		// CreateIfNotExist, so a call racing this one on the same email can't fail on the duplicate id.
		if err = tx.CreateIfNotExist(user); err != nil {
			return false, false, errors.Default.Wrap(err, "create the user")
		}
		return true, false, nil
	}
	if name == "" || existing[0].Name == name || options.keepExistingName {
		return false, false, nil
	}
	if err = tx.UpdateColumn(&crossdomain.User{}, "name", name, dal.Where("id = ?", id)); err != nil {
		return false, false, errors.Default.Wrap(err, "update the user's name")
	}
	return false, true, nil
}

// saveMapping adds the user_project_mapping row when it is missing. A row an admin stored with capital letters
// counts as present, as in HasAccess, so the same person never gets a second row. A new row uses the spelling the
// login already has on other projects, because dashboards compare user_login with the Grafana login exactly.
func saveMapping(tx dal.Transaction, email, projectName string) (bool, errors.Error) {
	count, err := tx.Count(dal.From(&models.UserProjectMapping{}), dal.Where("LOWER(user_login) = ? AND project_name = ?", email, projectName))
	if err != nil {
		return false, errors.Default.Wrap(err, "look up the project access")
	}
	if count > 0 {
		return false, nil
	}
	login, err := storedLogin(tx, email)
	if err != nil {
		return false, err
	}
	if err = tx.CreateIfNotExist(&models.UserProjectMapping{UserLogin: login, ProjectName: projectName}); err != nil {
		return false, errors.Default.Wrap(err, "create the project access")
	}
	return true, nil
}

// storedLogin returns email as user_project_mapping already spells it, or email itself when it has no row. When more
// than one spelling is stored, the descending order picks the lowercase one if there is one.
func storedLogin(tx dal.Transaction, email string) (string, errors.Error) {
	var logins []string
	err := tx.Pluck("user_login", &logins,
		dal.From(&models.UserProjectMapping{}),
		dal.Where("LOWER(user_login) = ?", email),
		dal.Orderby("user_login DESC"),
		dal.Limit(1),
	)
	if err != nil {
		return "", errors.Default.Wrap(err, "look up the stored login")
	}
	if len(logins) == 0 {
		return email, nil
	}
	return logins[0], nil
}

// HasAccess reports whether email is mapped to projectName. Logins stored with capital letters by an admin match too.
func (r *Onboarding) HasAccess(email, projectName string) (bool, errors.Error) {
	count, err := r.db.Count(dal.From(&models.UserProjectMapping{}), dal.Where("LOWER(user_login) = ? AND project_name = ?", email, projectName))
	if err != nil {
		return false, errors.Default.Wrap(err, "look up the project access")
	}
	return count > 0, nil
}

// UserName returns the name on the users row the Integration Service owns for email, and false when there is none.
func (r *Onboarding) UserName(email string) (string, bool, errors.Error) {
	var names []string
	if err := r.db.All(&names, dal.Select("name"), dal.From(&crossdomain.User{}), dal.Where("id = ?", UserID(email)), dal.Limit(1)); err != nil {
		return "", false, errors.Default.Wrap(err, "look up the user")
	}
	if len(names) == 0 {
		return "", false, nil
	}
	return names[0], true, nil
}

// RecentInvite returns the newest project invite to email for projectName that was queued at or after since, or nil
// when there is none. The invite's source_id is the email.
func (r *Onboarding) RecentInvite(email, projectName string, since time.Time) (*Invite, errors.Error) {
	var invites []Invite
	err := r.db.All(&invites,
		dal.Select("id, status"),
		dal.From(&models.EmailHistory{}),
		dal.Where("source = ? AND source_id = ? AND project_name = ? AND created_at >= ?", InviteSource, email, projectName, since),
		dal.Orderby("created_at DESC, id DESC"),
		dal.Limit(1),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "look up a recent project invite")
	}
	if len(invites) == 0 {
		return nil, nil
	}
	return &invites[0], nil
}

// Compliance returns projectName's compliance scorecard row. It returns a NotFound error when there is none.
func (r *Onboarding) Compliance(projectName string) (*Compliance, errors.Error) {
	row, err := services.ProjectComplianceScorecard(r.db, projectName)
	if err != nil {
		return nil, err
	}
	return &Compliance{
		Issue: visibility(row.IssueVisibility), PR: visibility(row.PrVisibility), AI: visibility(row.AiVisibility),
		Score: score(row.Compliance),
	}, nil
}

// score drops the icon in front of a scorecard compliance value, for example "🔶 33.3%" becomes "33.3%".
func score(column string) string {
	fields := strings.Fields(column)
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

// visibility reads one scorecard column, for example "✅ Jira, Plane" or "❌ Not available".
func visibility(column string) Visibility {
	sources, ok := strings.CutPrefix(column, visibleMark)
	if !ok {
		return Visibility{}
	}
	return Visibility{Visible: true, Sources: strings.TrimSpace(sources)}
}
