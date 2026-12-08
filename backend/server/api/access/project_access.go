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
	"strings"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
)

// IsAdmin reports whether the principal is a customer admin, who sees and edits every project.
func (p *Principal) IsAdmin() bool { return p != nil && p.Role == RoleCustomerAdmin }

// CanWrite reports whether the principal may change things: admins and editors. Viewers only read.
func (p *Principal) CanWrite() bool {
	return p != nil && (p.Role == RoleCustomerAdmin || p.Role == RoleEditor)
}

// ProjectAccess answers which projects a principal reaches. user_project_mapping decides for everyone but admins.
type ProjectAccess struct {
	db dal.Dal
}

// NewProjectAccess returns a ProjectAccess that reads through db, which must not be nil.
func NewProjectAccess(db dal.Dal) (*ProjectAccess, errors.Error) {
	if db == nil {
		return nil, errors.Default.New("project access: nil db")
	}
	return &ProjectAccess{db: db}, nil
}

// CanAccessProject reports whether principal reaches the project called projectName. Admins reach every project,
// whether it exists or not. Anyone else reaches it only when a user_project_mapping row ties their email to it, so
// a project that does not exist is refused like one that belongs to someone else.
func (a *ProjectAccess) CanAccessProject(principal *Principal, projectName string) (bool, errors.Error) {
	if principal == nil {
		return false, nil
	}
	if principal.IsAdmin() {
		return true, nil
	}
	email := strings.ToLower(strings.TrimSpace(principal.Email))
	if email == "" || projectName == "" {
		return false, nil
	}
	count, err := a.db.Count(
		dal.From(&models.UserProjectMapping{}),
		dal.Where("LOWER(user_login) = ? AND project_name = ?", email, projectName),
	)
	if err != nil {
		return false, errors.Default.Wrap(err, "error checking project access")
	}
	return count > 0, nil
}

// AllowedProjects returns the names of the projects the principal reaches. all is true for admins, who reach every
// project; names is then empty and means nothing.
func (a *ProjectAccess) AllowedProjects(principal *Principal) (names []string, all bool, err errors.Error) {
	if principal == nil {
		return []string{}, false, nil
	}
	if principal.IsAdmin() {
		return nil, true, nil
	}
	names = []string{}
	email := strings.ToLower(strings.TrimSpace(principal.Email))
	if email == "" {
		return names, false, nil
	}
	err = a.db.Pluck("project_name", &names,
		dal.From(&models.UserProjectMapping{}),
		dal.Where("LOWER(user_login) = ?", email),
		dal.Orderby("project_name"),
	)
	if err != nil {
		return nil, false, errors.Default.Wrap(err, "error listing project access")
	}
	return names, false, nil
}
