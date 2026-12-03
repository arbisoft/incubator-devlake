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

package models

import (
	"time"

	"github.com/apache/incubator-devlake/core/models/common"
)

// TeamLevel is the scorecard level of one team (a DevLake project). There is exactly one row per project:
// the daily evaluation updates it in place and never adds history rows.
type TeamLevel struct {
	common.Model
	ProjectName       string     `gorm:"type:varchar(255);not null;uniqueIndex"`
	Level             int        `gorm:"not null"`
	PreviousLevel     int        `gorm:"not null;default:0"` // the level before the last change
	LevelChangedAt    time.Time  `gorm:"type:datetime(3);not null"`
	MissingCategories string     `gorm:"type:varchar(255)"` // comma-separated category keys that are not live
	LastEvaluatedAt   *time.Time `gorm:"type:datetime(3)"`
	FailingSyncs      *string    `gorm:"type:text"` // nil or empty when every sync is healthy
	SonarLastSeen     *time.Time `gorm:"type:datetime(3)"`
	PmLastSeen        *time.Time `gorm:"type:datetime(3)"`
	VcsLastSeen       *time.Time `gorm:"type:datetime(3)"`
	AiLastSeen        *time.Time `gorm:"type:datetime(3)"`
	DevopsLastSeen    *time.Time `gorm:"type:datetime(3)"`
}

// TableName returns the team levels table name.
func (TeamLevel) TableName() string {
	return "team_levels"
}
