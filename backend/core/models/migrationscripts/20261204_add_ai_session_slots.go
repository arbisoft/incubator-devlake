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
	"github.com/apache/incubator-devlake/core/models/migrationscripts/archived"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/migrationhelper"
)

var _ plugin.MigrationScript = (*addAiSessionSlots)(nil)

// addAiSessionSlots adds the per-session 5-minute slot rows. The schema is frozen here.
type addAiSessionSlots struct{}

type aiSessionSlot20261204 struct {
	archived.DomainEntity
	Provider            string `gorm:"type:varchar(100)"`
	WorkspaceKey        string `gorm:"type:varchar(255);index:idx_ai_session_slots_session,priority:1"`
	SourceConnectionId  uint64
	UserKey             string    `gorm:"type:varchar(255)"`
	UserEmail           string    `gorm:"type:varchar(255)"`
	SessionId           string    `gorm:"type:varchar(128);index:idx_ai_session_slots_session,priority:2"`
	SlotStart           time.Time `gorm:"type:datetime(3);index:idx_ai_session_slots_slot;index:idx_ai_session_slots_session,priority:3"`
	FirstEventAt        time.Time `gorm:"type:datetime(3)"`
	LastEventAt         time.Time `gorm:"type:datetime(3)"`
	RepositoryUrl       *string   `gorm:"type:varchar(255)"`
	Active              bool
	Headless            bool
	PromptCount         int32  `gorm:"type:int;not null;default:0"`
	ApiRequestCount     int32  `gorm:"type:int;not null;default:0"`
	ToolCallCount       int32  `gorm:"type:int;not null;default:0"`
	InputTokens         int64  `gorm:"not null;default:0"`
	OutputTokens        int64  `gorm:"not null;default:0"`
	CacheReadTokens     int64  `gorm:"not null;default:0"`
	CacheCreationTokens int64  `gorm:"not null;default:0"`
	EstimatedCostUsd    string `gorm:"type:decimal(20,8);not null"`
	EditCalls           int32  `gorm:"type:int;not null;default:0"`
	ResearchCalls       int32  `gorm:"type:int;not null;default:0"`
	ShellGitCalls       int32  `gorm:"type:int;not null;default:0"`
	ShellTestCalls      int32  `gorm:"type:int;not null;default:0"`
	ShellBuildCalls     int32  `gorm:"type:int;not null;default:0"`
	ShellOtherCalls     int32  `gorm:"type:int;not null;default:0"`
	SubagentCalls       int32  `gorm:"type:int;not null;default:0"`
	SkillUses           int32  `gorm:"type:int;not null;default:0"`
	TicketReadCalls     int32  `gorm:"type:int;not null;default:0"`
	TicketWriteCalls    int32  `gorm:"type:int;not null;default:0"`
	GitHostMcpCalls     int32  `gorm:"type:int;not null;default:0"`
	BrowserMcpCalls     int32  `gorm:"type:int;not null;default:0"`
	OtherMcpCalls       int32  `gorm:"type:int;not null;default:0"`
	OtherToolCalls      int32  `gorm:"type:int;not null;default:0"`
	CommitCount         int32  `gorm:"type:int;not null;default:0"`
	OtherEventCount     int32  `gorm:"type:int;not null;default:0"`
}

func (aiSessionSlot20261204) TableName() string { return "ai_session_slots" }

func (*addAiSessionSlots) Up(basicRes context.BasicRes) errors.Error {
	return migrationhelper.AutoMigrateTables(basicRes, &aiSessionSlot20261204{})
}

func (*addAiSessionSlots) Version() uint64 { return 20261204120000 }

func (*addAiSessionSlots) Name() string { return "add AI session slots table" }
