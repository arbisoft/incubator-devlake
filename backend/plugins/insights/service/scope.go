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

package service

import (
	"context"
	"strings"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	coremodels "github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/common"
)

// Caller is who is asking, as the server's access boundary reported it.
type Caller struct {
	User  *common.User
	Admin bool
}

// ProjectScope decides which projects a caller may see.
type ProjectScope interface {
	Allowed(ctx context.Context, caller Caller) ([]string, errors.Error)
}

type MappingScope struct {
	db dal.Dal
}

func NewMappingScope(db dal.Dal) *MappingScope {
	return &MappingScope{db: db}
}

func (s *MappingScope) Allowed(_ context.Context, caller Caller) ([]string, errors.Error) {
	names := make([]string, 0)
	clauses := []dal.Clause{dal.From(&coremodels.Project{})}
	if !caller.Admin {
		if caller.User == nil || strings.TrimSpace(caller.User.Email) == "" {
			return names, nil
		}
		login := strings.ToLower(strings.TrimSpace(caller.User.Email))
		clauses = append(clauses,
			dal.Join("JOIN user_project_mapping ON user_project_mapping.project_name = projects.name"),
			dal.Where("LOWER(user_project_mapping.user_login) = ?", login),
		)
	}
	clauses = append(clauses, dal.Groupby("projects.name"), dal.Orderby("projects.name ASC"))
	if err := s.db.Pluck("projects.name", &names, clauses...); err != nil {
		return nil, errors.Default.Wrap(err, "list allowed projects")
	}
	return names, nil
}

// resolveProjects returns the selected projects the caller may see, or all allowed ones when none are selected.
func resolveProjects(allowed []string, selected []string) []string {
	resolved := make([]string, 0, len(allowed))
	if len(selected) == 0 {
		return append(resolved, allowed...)
	}
	wanted := make(map[string]struct{}, len(selected))
	for _, name := range selected {
		wanted[name] = struct{}{}
	}
	for _, name := range allowed {
		if _, ok := wanted[name]; ok {
			resolved = append(resolved, name)
		}
	}
	return resolved
}
