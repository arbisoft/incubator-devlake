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
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	dalmocks "github.com/apache/incubator-devlake/mocks/core/dal"
	"github.com/apache/incubator-devlake/server/api/access"
)

func TestUserID(t *testing.T) {
	a, b := UserID("lead@arbisoft.com"), UserID("other@arbisoft.com")
	long := UserID(strings.Repeat("a", 250) + "@b.com")

	if a != UserID("lead@arbisoft.com") {
		t.Error("UserID is not the same for the same email")
	}
	if a == b {
		t.Error("UserID is the same for two emails")
	}
	if !strings.HasPrefix(a, userIDPrefix) || len(long) != len(a) || len(long) > 255 {
		t.Errorf("UserID = %q (%d characters), want %q and a fixed length within the id column", a, len(long), userIDPrefix)
	}
}

func TestVisibility(t *testing.T) {
	cases := []struct {
		column string
		want   Visibility
	}{
		{"✅ Jira, Plane", Visibility{Visible: true, Sources: "Jira, Plane"}},
		{"✅ GitHub", Visibility{Visible: true, Sources: "GitHub"}},
		{"❌ Not available", Visibility{}},
		{"", Visibility{}},
	}
	for _, tc := range cases {
		t.Run(tc.column, func(t *testing.T) {
			if got := visibility(tc.column); got != tc.want {
				t.Errorf("visibility(%q) = %+v, want %+v", tc.column, got, tc.want)
			}
		})
	}
}

func TestScore(t *testing.T) {
	cases := map[string]string{"🚨 00.0%": "00.0%", "🔶 33.3%": "33.3%", "⚠️ 66.6%": "66.6%", "✅ 100%": "100%", "": ""}
	for column, want := range cases {
		if got := score(column); got != want {
			t.Errorf("score(%q) = %q, want %q", column, got, want)
		}
	}
}

func TestNewOnboardingRejectsNil(t *testing.T) {
	if _, err := NewOnboarding(nil); err == nil {
		t.Error("NewOnboarding(nil) error = nil, want an error")
	}
}

// mapUserMocks returns a DAL whose transaction finds no user and no mapping, and fails the mapping insert with
// mappingErr when it is set.
func mapUserMocks(mappingErr errors.Error) (*dalmocks.Dal, *dalmocks.Transaction) {
	db, tx := &dalmocks.Dal{}, &dalmocks.Transaction{}
	db.On("Begin").Return(tx)
	// no access-directory row yet: EnsurePlaceholderUser adds an invitation row and its audit event
	tx.On("First", mock.AnythingOfType("*access.AccessUser"), mock.Anything).Return(errors.NotFound.New("not found"))
	// the email's domain has no rule
	tx.On("First", mock.AnythingOfType("*access.AccessDomain"), mock.Anything).Return(errors.NotFound.New("not found"))
	tx.On("IsErrorNotFound", mock.Anything).Return(true)
	tx.On("Create", mock.AnythingOfType("*access.AccessUser")).Return(nil)
	tx.On("Create", mock.AnythingOfType("*access.AuditEvent")).Return(nil)
	tx.On("All", mock.AnythingOfType("*[]crossdomain.User"), mock.Anything, mock.Anything).Return(nil)
	tx.On("CreateIfNotExist", mock.AnythingOfType("*crossdomain.User")).Return(nil)
	tx.On("Count", mock.Anything, mock.Anything).Return(int64(0), nil)
	tx.On("Pluck", "user_login", mock.AnythingOfType("*[]string"), mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	tx.On("CreateIfNotExist", mock.AnythingOfType("*models.UserProjectMapping")).Return(mappingErr)
	return db, tx
}

func TestMapUserCommitsTheUserAndTheAccessTogether(t *testing.T) {
	db, tx := mapUserMocks(nil)
	tx.On("Commit").Return(nil)
	repo, _ := NewOnboarding(db)

	got, err := repo.MapUser("lead@arbisoft.com", "Ali Khan", "Payments", "editor", "api-key:integration-service")

	if err != nil {
		t.Fatalf("MapUser() error = %v", err)
	}
	if got != (UserMapping{UserCreated: true, AccessCreated: true, Role: "editor"}) {
		t.Errorf("MapUser() = %+v, want a new user, new access and the editor role", got)
	}
	tx.AssertCalled(t, "Create", mock.MatchedBy(func(u *access.AccessUser) bool {
		return u.Email == "lead@arbisoft.com" && u.Role == "editor" && u.Issuer == "" && u.Subject == "email:lead@arbisoft.com" && u.Status == "active"
	}))
	tx.AssertCalled(t, "Create", mock.MatchedBy(func(e *access.AuditEvent) bool {
		return e.Action == "user.invited" && e.ActorEmail == "api-key:integration-service" && e.TargetEmail == "lead@arbisoft.com"
	}))
	tx.AssertCalled(t, "CreateIfNotExist", mock.MatchedBy(func(u *crossdomain.User) bool {
		return u.Id == UserID("lead@arbisoft.com") && u.Email == "lead@arbisoft.com" && u.Name == "Ali Khan"
	}))
	tx.AssertCalled(t, "CreateIfNotExist", &models.UserProjectMapping{UserLogin: "lead@arbisoft.com", ProjectName: "Payments"})
	tx.AssertNotCalled(t, "Rollback")
}

func TestMapUserRenamesAnExistingUserOnlyWhenAllowed(t *testing.T) {
	cases := []struct {
		name       string
		opts       []MapOption
		wantRename bool
	}{
		{name: "by default", wantRename: true},
		{name: "with KeepExistingName", opts: []MapOption{KeepExistingName()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, tx := &dalmocks.Dal{}, &dalmocks.Transaction{}
			db.On("Begin").Return(tx)
			tx.On("First", mock.AnythingOfType("*access.AccessUser"), mock.Anything).Run(func(args mock.Arguments) {
				*args.Get(0).(*access.AccessUser) = access.AccessUser{Email: "boss@arbisoft.com", Role: access.RoleCustomerAdmin, Status: "active"}
			}).Return(nil)
			tx.On("All", mock.AnythingOfType("*[]crossdomain.User"), mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				*args.Get(0).(*[]crossdomain.User) = []crossdomain.User{{Email: "boss@arbisoft.com", Name: "The Boss"}}
			}).Return(nil)
			tx.On("UpdateColumn", mock.Anything, "name", mock.Anything, mock.Anything).Return(nil)
			tx.On("Count", mock.Anything, mock.Anything).Return(int64(1), nil)
			tx.On("Commit").Return(nil)
			repo, _ := NewOnboarding(db)

			got, err := repo.MapUser("boss@arbisoft.com", "Someone Else", "Payments", access.RoleViewer, "editor@arbisoft.com", tc.opts...)

			if err != nil {
				t.Fatalf("MapUser() error = %v", err)
			}
			if got.NameUpdated != tc.wantRename {
				t.Errorf("NameUpdated = %v, want %v", got.NameUpdated, tc.wantRename)
			}
			if tc.wantRename {
				tx.AssertCalled(t, "UpdateColumn", mock.Anything, "name", "Someone Else", mock.Anything)
			} else {
				tx.AssertNotCalled(t, "UpdateColumn", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
}

func TestMapUserRetriesWhenAnotherCallAddsThePersonFirst(t *testing.T) {
	db := &dalmocks.Dal{}
	lost, won := &dalmocks.Transaction{}, &dalmocks.Transaction{}
	db.On("Begin").Return(lost).Once()
	db.On("Begin").Return(won).Once()
	duplicate := errors.Default.New("duplicate entry")
	// the first attempt sees no row, and its insert loses to the other call's
	lost.On("First", mock.AnythingOfType("*access.AccessUser"), mock.Anything).Return(errors.NotFound.New("not found"))
	lost.On("IsErrorNotFound", mock.Anything).Return(true)
	lost.On("Create", mock.AnythingOfType("*access.AccessUser")).Return(duplicate)
	lost.On("IsDuplicationError", duplicate).Return(true)
	lost.On("Rollback").Return(nil)
	// the second attempt finds the row the other call added
	won.On("First", mock.AnythingOfType("*access.AccessUser"), mock.Anything).Run(func(args mock.Arguments) {
		*args.Get(0).(*access.AccessUser) = access.AccessUser{Email: "lead@arbisoft.com", Role: access.RoleViewer, Status: "active"}
	}).Return(nil)
	won.On("All", mock.AnythingOfType("*[]crossdomain.User"), mock.Anything, mock.Anything).Return(nil)
	won.On("CreateIfNotExist", mock.AnythingOfType("*crossdomain.User")).Return(nil)
	won.On("Count", mock.Anything, mock.Anything).Return(int64(1), nil)
	won.On("Commit").Return(nil)
	repo, _ := NewOnboarding(db)

	got, err := repo.MapUser("lead@arbisoft.com", "Ali Khan", "Payments", access.RoleViewer, "editor@arbisoft.com")

	if err != nil || got.Role != access.RoleViewer {
		t.Fatalf("MapUser() = %+v, %v, want the row the other call added", got, err)
	}
	lost.AssertCalled(t, "Rollback")
	won.AssertCalled(t, "Commit")
}

func TestMapUserRollsBackTheUserWhenTheAccessFails(t *testing.T) {
	db, tx := mapUserMocks(errors.Default.New("insert failed"))
	tx.On("Rollback").Return(nil)
	repo, _ := NewOnboarding(db)

	_, err := repo.MapUser("lead@arbisoft.com", "Ali Khan", "Payments", "editor", "api-key:integration-service")

	if err == nil || !strings.Contains(err.Error(), "create the project access") {
		t.Fatalf("MapUser() error = %v, want the access insert error", err)
	}
	tx.AssertCalled(t, "Rollback")
	tx.AssertNotCalled(t, "Commit")
}

func TestMapUserRefusesABlockedUserAndSavesNothing(t *testing.T) {
	hidden := time.Now()
	for _, tc := range []struct {
		name string
		user access.AccessUser
	}{
		{name: "disabled", user: access.AccessUser{Email: "lead@arbisoft.com", Role: "editor", Status: access.StatusDisabled}},
		{name: "hidden", user: access.AccessUser{Email: "lead@arbisoft.com", Role: "editor", Status: access.StatusActive, HiddenAt: &hidden}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, tx := &dalmocks.Dal{}, &dalmocks.Transaction{}
			db.On("Begin").Return(tx)
			tx.On("First", mock.AnythingOfType("*access.AccessUser"), mock.Anything).Run(func(args mock.Arguments) {
				*args.Get(0).(*access.AccessUser) = tc.user
			}).Return(nil)
			tx.On("Rollback").Return(nil)
			repo, _ := NewOnboarding(db)

			_, err := repo.MapUser("lead@arbisoft.com", "Ali Khan", "Payments", "editor", "api-key:integration-service")

			if err == nil || err.GetType() != errors.Forbidden || err.GetData() != access.ErrCodeUserBlocked {
				t.Fatalf("MapUser() error = %v, want a Forbidden error with the code USER_BLOCKED", err)
			}
			tx.AssertNotCalled(t, "CreateIfNotExist", mock.Anything)
			tx.AssertNotCalled(t, "Create", mock.Anything)
			tx.AssertNotCalled(t, "Commit")
			tx.AssertCalled(t, "Rollback")
		})
	}
}

func TestMapUserKeepsTheRoleOfAnExistingUser(t *testing.T) {
	db, tx := mapUserMocks(nil)
	tx.ExpectedCalls = nil
	db.On("Begin").Return(tx)
	tx.On("First", mock.AnythingOfType("*access.AccessUser"), mock.Anything).Run(func(args mock.Arguments) {
		*args.Get(0).(*access.AccessUser) = access.AccessUser{Email: "lead@arbisoft.com", Role: "customer_admin", Status: access.StatusActive}
	}).Return(nil)
	tx.On("All", mock.AnythingOfType("*[]crossdomain.User"), mock.Anything, mock.Anything).Return(nil)
	tx.On("CreateIfNotExist", mock.Anything).Return(nil)
	// the CI mocks take the variadic clauses as one slice argument, so cover both call shapes
	tx.On("CreateIfNotExist", mock.Anything, mock.Anything).Return(nil)
	tx.On("Count", mock.Anything, mock.Anything).Return(int64(0), nil)
	tx.On("Pluck", "user_login", mock.AnythingOfType("*[]string"), mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	tx.On("Commit").Return(nil)
	repo, _ := NewOnboarding(db)

	got, err := repo.MapUser("lead@arbisoft.com", "Ali Khan", "Payments", "viewer", "editor@arbisoft.com")

	if err != nil || got.Role != "customer_admin" {
		t.Fatalf("MapUser() = %+v, %v, want the existing role customer_admin, not the given viewer", got, err)
	}
	tx.AssertNotCalled(t, "Create", mock.Anything)
}
