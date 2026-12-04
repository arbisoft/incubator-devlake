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
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/migrationhelper"
)

var _ plugin.MigrationScript = (*addClaudeCodeOtelBackfillStates)(nil)

type addClaudeCodeOtelBackfillStates struct{}

type otelBackfillState20261204 struct {
	Name        string     `gorm:"type:varchar(64);primaryKey"`
	Cursor      time.Time  `gorm:"type:datetime(3)"`
	Until       time.Time  `gorm:"type:datetime(3)"`
	StartedAt   time.Time  `gorm:"type:datetime(3)"`
	FinishedAt  *time.Time `gorm:"type:datetime(3)"`
	RowsWritten int64      `gorm:"not null;default:0"`
	UpdatedAt   time.Time  `gorm:"type:datetime(3)"`
}

func (otelBackfillState20261204) TableName() string {
	return "_tool_claude_code_otel_backfill_states"
}

func (script *addClaudeCodeOtelBackfillStates) Up(basicRes context.BasicRes) errors.Error {
	return migrationhelper.AutoMigrateTables(basicRes, &otelBackfillState20261204{})
}

func (*addClaudeCodeOtelBackfillStates) Version() uint64 { return 20261204120000 }

func (*addClaudeCodeOtelBackfillStates) Name() string {
	return "add claude code otel backfill states table"
}
