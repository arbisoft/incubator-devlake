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

package migrationscripts

import (
	"time"

	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/migrationhelper"
)

var _ plugin.MigrationScript = (*addTeamLevels)(nil)

// addTeamLevels adds the table that holds each team's scorecard level. The schema is frozen here.
type addTeamLevels struct{}

type teamLevel20261203 struct {
	common.Model
	ProjectName       string     `gorm:"type:varchar(255);not null;uniqueIndex"`
	Level             int        `gorm:"not null"`
	PreviousLevel     int        `gorm:"not null;default:0"`
	LevelChangedAt    time.Time  `gorm:"type:datetime(3);not null"`
	MissingCategories string     `gorm:"type:varchar(255)"`
	LastEvaluatedAt   *time.Time `gorm:"type:datetime(3)"`
	FailingSyncs      *string    `gorm:"type:text"`
	SonarLastSeen     *time.Time `gorm:"type:datetime(3)"`
	PmLastSeen        *time.Time `gorm:"type:datetime(3)"`
	VcsLastSeen       *time.Time `gorm:"type:datetime(3)"`
	AiLastSeen        *time.Time `gorm:"type:datetime(3)"`
	DevopsLastSeen    *time.Time `gorm:"type:datetime(3)"`
}

func (teamLevel20261203) TableName() string { return "team_levels" }

func (*addTeamLevels) Up(basicRes context.BasicRes) errors.Error {
	return migrationhelper.AutoMigrateTables(basicRes, &teamLevel20261203{})
}

func (*addTeamLevels) Version() uint64 { return 20261203120000 }

func (*addTeamLevels) Name() string { return "add team_levels for the team scorecard" }
