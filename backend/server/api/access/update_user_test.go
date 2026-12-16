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
	"testing"

	"github.com/stretchr/testify/mock"

	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
)

func TestUpdateUserNeedsAnEmailForProjects(t *testing.T) {
	cases := []struct {
		name         string
		stored       AccessUser
		role, status string
		refused      bool
	}{
		{name: "an admin without an email becomes an editor", stored: AccessUser{Role: RoleCustomerAdmin}, role: RoleEditor, status: StatusActive, refused: true},
		{name: "an admin with a blank email becomes a viewer", stored: AccessUser{Role: RoleCustomerAdmin, Email: " "}, role: RoleViewer, status: StatusActive, refused: true},
		{name: "an editor without an email becomes a viewer", stored: AccessUser{Role: RoleEditor}, role: RoleViewer, status: StatusActive},
		{name: "a viewer without an email becomes an editor", stored: AccessUser{Role: RoleViewer}, role: RoleEditor, status: StatusActive, refused: true},
		{name: "an admin with an email becomes an editor", stored: AccessUser{Role: RoleCustomerAdmin, Email: "ann@example.com"}, role: RoleEditor, status: StatusActive},
		{name: "an admin without an email is disabled", stored: AccessUser{Role: RoleCustomerAdmin}, role: RoleCustomerAdmin, status: StatusDisabled},
		{name: "a migrated editor is disabled", stored: AccessUser{Role: RoleEditor}, role: RoleEditor, status: StatusDisabled},
		{name: "a migrated editor is enabled", stored: AccessUser{Role: RoleEditor, Status: StatusDisabled}, role: RoleEditor, status: StatusActive},
		{name: "a migrated editor becomes an admin", stored: AccessUser{Role: RoleEditor}, role: RoleCustomerAdmin, status: StatusActive},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, tx := &mockdal.Dal{}, &mockdal.Transaction{}
			db.On("Begin").Return(tx)
			db.On("Create", mock.Anything, mock.Anything).Return(nil)
			tx.On("Rollback").Return(nil)
			tx.On("Commit").Return(nil)
			tx.On("First", mock.AnythingOfType("*access.AccessUser"), mock.Anything).Run(func(args mock.Arguments) {
				user := args.Get(0).(*AccessUser)
				*user = tc.stored
				user.ID = 50
				if user.Status == "" {
					user.Status = StatusActive
				}
			}).Return(nil)
			// two admins, so the last-admin rule does not interfere
			tx.On("Count", mock.Anything, mock.Anything).Return(int64(2), nil)
			var saved *AccessUser
			tx.On("Update", mock.AnythingOfType("*access.AccessUser"), mock.Anything).Run(func(args mock.Arguments) { saved = args.Get(0).(*AccessUser) }).Return(nil)

			_, err := (&Service{db: db}).UpdateUser("admin@example.com", 50, tc.role, tc.status)

			if tc.refused {
				if err == nil || err.GetData() != ErrCodeEmailRequired || saved != nil {
					t.Fatalf("error = %v saved = %+v, want code %s and nothing saved", err, saved, ErrCodeEmailRequired)
				}
				return
			}
			if err != nil || saved == nil || saved.Role != tc.role || saved.Status != tc.status {
				t.Fatalf("saved = %+v, %v, want role %s status %s", saved, err, tc.role, tc.status)
			}
		})
	}
}
