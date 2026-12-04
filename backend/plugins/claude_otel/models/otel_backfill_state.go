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

import "time"

const OtelBackfillStateTable = "_tool_claude_code_otel_backfill_states"

// OtelBackfillState is the progress of one one-time backfill the converter runs after an upgrade.
type OtelBackfillState struct {
	Name        string     `gorm:"type:varchar(64);primaryKey"`
	CursorAt    time.Time  `gorm:"type:datetime(3)"`
	UntilAt     time.Time  `gorm:"type:datetime(3)"`
	StartedAt   time.Time  `gorm:"type:datetime(3)"`
	FinishedAt  *time.Time `gorm:"type:datetime(3)"`
	RowsWritten int64      `gorm:"not null;default:0"`
	UpdatedAt   time.Time  `gorm:"type:datetime(3)"`
}

func (OtelBackfillState) TableName() string {
	return OtelBackfillStateTable
}
