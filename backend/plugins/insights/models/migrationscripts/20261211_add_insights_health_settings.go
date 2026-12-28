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
	"encoding/json"

	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/migrationscripts/archived"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/migrationhelper"
)

var _ plugin.MigrationScript = (*addInsightsHealthSettings)(nil)

type addInsightsHealthSettings struct{}

type healthSetting20261211 struct {
	Kind      string          `gorm:"primaryKey;type:varchar(32)"`
	Key       string          `gorm:"primaryKey;type:varchar(128)"`
	Value     json.RawMessage `gorm:"type:json"`
	UpdatedBy string          `gorm:"type:varchar(255)"`
	archived.NoPKModel
}

func (healthSetting20261211) TableName() string { return "_tool_insights_health_settings" }

func (*addInsightsHealthSettings) Up(basicRes context.BasicRes) errors.Error {
	return migrationhelper.AutoMigrateTables(basicRes, &healthSetting20261211{})
}

func (*addInsightsHealthSettings) Version() uint64 { return 20261211100000 }

func (*addInsightsHealthSettings) Name() string { return "add insights health settings table" }
