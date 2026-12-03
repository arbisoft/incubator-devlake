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

package scorecard

import (
	"time"
)

// Response is the team scorecard: every team's level, and the two settings the certificate shows.
type Response struct {
	ProductName string `json:"productName" example:"DevLake"`                   // PRODUCT_NAME; empty when unset
	PublicURL   string `json:"publicUrl" example:"https://devlake.example.com"` // MAIL_LINK_BASE_URL; empty when unset
	Teams       []Team `json:"teams"`
}

// Team is one team's row, sorted by project name. Times are RFC 3339; null when not set.
type Team struct {
	ProjectName       string     `json:"projectName"`
	Level             int        `json:"level" example:"1"`
	PreviousLevel     int        `json:"previousLevel" example:"0"`
	LevelChangedAt    time.Time  `json:"levelChangedAt"`
	LastEvaluatedAt   *time.Time `json:"lastEvaluatedAt"`
	MissingCategories []string   `json:"missingCategories" example:"sonar"` // not live: last seen more than 15 days ago, or never
	AtRiskCategories  []string   `json:"atRiskCategories" example:"ai"`     // last seen 15 to 18 days ago; the level holds
	FailingSyncs      string     `json:"failingSyncs"`                      // empty when every sync is healthy
	LastSeen          LastSeen   `json:"lastSeen"`
}

// LastSeen is the newest data date of each category; null when the category never had data.
type LastSeen struct {
	Sonar  *time.Time `json:"sonar"`
	PM     *time.Time `json:"pm"`
	VCS    *time.Time `json:"vcs"`
	AI     *time.Time `json:"ai"`
	DevOps *time.Time `json:"devops"`
}
