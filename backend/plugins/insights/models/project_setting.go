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
	"encoding/json"
	"time"

	"github.com/apache/incubator-devlake/core/models/common"
)

type ProjectSetting struct {
	ProjectName            string          `gorm:"primaryKey;type:varchar(255)"`
	Timezone               string          `gorm:"type:varchar(64)"`
	ProductionEnvironments json.RawMessage `gorm:"type:json"`
	UpdatedBy              string          `gorm:"type:varchar(255)"`
	common.NoPKModel
}

func (ProjectSetting) TableName() string { return "_tool_insights_project_settings" }

type ProjectSettingsResponse struct {
	Project                string     `json:"project"`
	Timezone               string     `json:"timezone"`
	ProductionEnvironments []string   `json:"productionEnvironments"`
	IsDefault              bool       `json:"isDefault"`
	UpdatedBy              string     `json:"updatedBy"`
	UpdatedAt              *time.Time `json:"updatedAt"`
}
