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
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"gorm.io/gorm"
)

type Deps struct {
	Scope  ProjectScope
	Reader *gorm.DB
	Logger log.Logger
	Now    func() time.Time
}

type Insights struct {
	scope  ProjectScope
	reader *gorm.DB
	logger log.Logger
	now    func() time.Time
}

func NewInsights(deps Deps) (*Insights, errors.Error) {
	if deps.Scope == nil {
		return nil, errors.Default.New("insights scope is required")
	}
	if deps.Logger == nil {
		return nil, errors.Default.New("insights logger is required")
	}
	if deps.Now == nil {
		return nil, errors.Default.New("insights clock is required")
	}
	return &Insights{scope: deps.Scope, reader: deps.Reader, logger: deps.Logger, now: deps.Now}, nil
}

func (s *Insights) ListProjects(ctx context.Context, user *common.User) ([]models.ProjectSummary, errors.Error) {
	names, err := s.scope.Allowed(ctx, user)
	if err != nil {
		return nil, err
	}
	projects := make([]models.ProjectSummary, 0, len(names))
	for _, name := range names {
		projects = append(projects, models.ProjectSummary{Name: name})
	}
	return projects, nil
}
