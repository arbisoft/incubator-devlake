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

	"github.com/apache/incubator-devlake/core/models/common"
)

// Kinds of scoring setting a HealthSetting row can hold.
const (
	HealthKindAxisWeight    = "axis_weight"
	HealthKindMetricWeight  = "metric_weight"
	HealthKindMetricEnabled = "metric_enabled"
	HealthKindMetricAnchors = "metric_anchors"
	HealthKindMetricMinN    = "metric_min_n"
	HealthKindGateThreshold = "gate_threshold"
)

// Keys of the gate thresholds.
const (
	ThresholdTeamSize           = "team_size"
	ThresholdBatchPrsPerDeploy  = "batch_prs_per_deploy"
	ThresholdLowActivityCommits = "low_activity_commits"
	ThresholdLowActivityPrs     = "low_activity_prs"
)

// HealthSetting is one stored override of a scoring default.
type HealthSetting struct {
	Kind      string          `gorm:"primaryKey;type:varchar(32)"`
	Key       string          `gorm:"primaryKey;type:varchar(128)"`
	Value     json.RawMessage `gorm:"type:json"`
	UpdatedBy string          `gorm:"type:varchar(255)"`
	common.NoPKModel
}

func (HealthSetting) TableName() string { return "_tool_insights_health_settings" }
