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
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
)

// BlockedUserMessage is what a person sees when an administrator has blocked the user they tried to add.
const BlockedUserMessage = "This user cannot be added to the project. Contact your administrator."

// directoryDB is what EnsurePlaceholderUser needs from the DAL. dal.Dal and dal.Transaction satisfy it.
type directoryDB interface {
	First(dst interface{}, clauses ...dal.Clause) errors.Error
	Create(entity interface{}, clauses ...dal.Clause) errors.Error
	IsErrorNotFound(err error) bool
	IsDuplicationError(err error) bool
}

var _ directoryDB = (dal.Dal)(nil)

// PlaceholderResult says what EnsurePlaceholderUser found or did.
type PlaceholderResult struct {
	// Role is the role the user has now: the given one for a new row, the stored one for an existing row.
	Role string
	// Created is true when this call added the invitation row.
	Created bool
}

// EnsurePlaceholderUser makes sure an access-directory row exists for email, through db (a transaction when the
// caller needs the row and its own writes to stand or fall together). When there is no row, it adds an invitation
// row: issuer empty, subject "email:<email>", status active, with the given role. The person claims it at the
// first sign-in, as with an invitation an administrator created. It records a user.invited audit event for actor.
//
// An existing row is never changed, so a user keeps the role they have. A row that an administrator disabled or
// hid blocks the user: the call returns a Forbidden error with the code ErrCodeUserBlocked and changes nothing. A
// disabled rule for the email's domain blocks a new invitation the same way. A domain with no rule, or a hidden one,
// does not block.
//
// The invitation's role wins over the domain's default role at the person's first sign-in, as it does for the
// invitations an administrator creates. Editors can only invite Viewers, the lowest role, and an administrator can
// raise it afterwards.
// It returns a BadInput error for an invalid email or role.
//
// When another request adds the same person between the lookup and the insert, the call returns a Conflict error
// with the code ErrCodeUserAddedConcurrently. The transaction can't be used after that failed insert (PostgreSQL
// aborts it, and a MySQL read inside it still sees the snapshot without the new row), so the caller rolls it back
// and calls again in a new one, which finds the row.
func EnsurePlaceholderUser(db directoryDB, actor, email, role string) (*PlaceholderResult, errors.Error) {
	email = normalizeEmail(email)
	domain, ok := emailDomain(email)
	if !ok || !validRole(role) {
		return nil, errors.BadInput.New("provide a valid email and role", errors.WithData(ErrCodeInvalidUser))
	}
	existing, err := userByEmail(db, email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existingPlaceholderResult(existing)
	}
	if err := refuseDisabledDomain(db, domain); err != nil {
		return nil, err
	}
	user := &AccessUser{Email: email, Role: role, Status: StatusActive, Subject: invitationSubject(email)}
	if createErr := db.Create(user); createErr != nil {
		if !db.IsDuplicationError(createErr) {
			return nil, errors.Default.Wrap(createErr, "error creating access user")
		}
		return nil, errors.Conflict.Wrap(createErr, "another request added this person at the same moment; try again",
			errors.WithData(ErrCodeUserAddedConcurrently))
	}
	if auditErr := db.Create(&AuditEvent{ActorEmail: actor, Action: "user.invited", TargetID: user.ID, TargetEmail: user.Email}); auditErr != nil {
		return nil, errors.Default.Wrap(auditErr, "error recording access audit event")
	}
	return &PlaceholderResult{Role: role, Created: true}, nil
}

// refuseDisabledDomain returns a Forbidden error with the code ErrCodeUserBlocked when an administrator disabled the
// rule for the email domain. An invitation row is claimed before the domain rule is read at sign-in, so it would let
// the person in. A hidden rule is a removed rule, which sign-in ignores too, and a domain with no rule does not block:
// Editors may invite people from any domain.
func refuseDisabledDomain(db directoryDB, domain string) errors.Error {
	rule := &AccessDomain{}
	if err := db.First(rule, dal.Where("domain = ? AND hidden_at IS NULL", domain)); err != nil {
		if db.IsErrorNotFound(err) {
			return nil
		}
		return errors.Default.Wrap(err, "error looking up access domain")
	}
	if rule.Status == StatusDisabled {
		return errors.Forbidden.New(BlockedUserMessage, errors.WithData(ErrCodeUserBlocked))
	}
	return nil
}

func existingPlaceholderResult(user *AccessUser) (*PlaceholderResult, errors.Error) {
	if user.HiddenAt != nil || user.Status != StatusActive {
		return nil, errors.Forbidden.New(BlockedUserMessage, errors.WithData(ErrCodeUserBlocked))
	}
	return &PlaceholderResult{Role: user.Role}, nil
}

// userByEmail returns the row for email, hidden or not, and nil when there is none.
func userByEmail(db directoryDB, email string) (*AccessUser, errors.Error) {
	user := &AccessUser{}
	if err := db.First(user, dal.Where("email = ?", email)); err != nil {
		if db.IsErrorNotFound(err) {
			return nil, nil
		}
		return nil, errors.Default.Wrap(err, "error looking up access user")
	}
	return user, nil
}

// LookupAccessRole returns the role of the active directory user with email, and false when there is no such user
// or an administrator blocked them.
func LookupAccessRole(db directoryDB, email string) (role string, blocked, found bool, err errors.Error) {
	user, err := userByEmail(db, normalizeEmail(email))
	if err != nil || user == nil {
		return "", false, false, err
	}
	if user.HiddenAt != nil || user.Status != StatusActive {
		return "", true, true, nil
	}
	return user.Role, false, true, nil
}
