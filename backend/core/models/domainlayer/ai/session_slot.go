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

package ai

import (
	"time"

	"github.com/apache/incubator-devlake/core/models/domainlayer"
)

// AiSessionSlot is one row per Claude Code session per 5-minute UTC slot, built from stored events; no retention, like ai_prompts.
type AiSessionSlot struct {
	domainlayer.DomainEntity
	Provider           string    `gorm:"type:varchar(100)" json:"provider"`
	WorkspaceKey       string    `gorm:"type:varchar(255);index:idx_ai_session_slots_session,priority:1" json:"workspaceKey"`
	SourceConnectionId uint64    `json:"sourceConnectionId"`
	UserKey            string    `gorm:"type:varchar(255)" json:"userKey"`
	UserEmail          string    `gorm:"type:varchar(255)" json:"userEmail"`
	SessionId          string    `gorm:"type:varchar(128);index:idx_ai_session_slots_session,priority:2" json:"sessionId"`
	SlotStart          time.Time `gorm:"type:datetime(3);index:idx_ai_session_slots_slot;index:idx_ai_session_slots_session,priority:3" json:"slotStart"`
	FirstEventAt       time.Time `gorm:"type:datetime(3)" json:"firstEventAt"`
	LastEventAt        time.Time `gorm:"type:datetime(3)" json:"lastEventAt"`
	// RepositoryUrl is normalized like ai_prompts.repository_url, last seen in the slot.
	RepositoryUrl *string `gorm:"type:varchar(255)" json:"repositoryUrl,omitempty"`
	// Active is set when the slot has a user prompt, model request or tool result.
	Active              bool   `json:"active"`
	Headless            bool   `json:"headless"`
	PromptCount         int32  `gorm:"type:int;not null;default:0" json:"promptCount"`
	ApiRequestCount     int32  `gorm:"type:int;not null;default:0" json:"apiRequestCount"`
	ToolCallCount       int32  `gorm:"type:int;not null;default:0" json:"toolCallCount"`
	InputTokens         int64  `gorm:"not null;default:0" json:"inputTokens"`
	OutputTokens        int64  `gorm:"not null;default:0" json:"outputTokens"`
	CacheReadTokens     int64  `gorm:"not null;default:0" json:"cacheReadTokens"`
	CacheCreationTokens int64  `gorm:"not null;default:0" json:"cacheCreationTokens"`
	EstimatedCostUsd    string `gorm:"type:decimal(20,8);not null" json:"estimatedCostUsd"`
	EditCalls           int32  `gorm:"type:int;not null;default:0" json:"editCalls"`
	ResearchCalls       int32  `gorm:"type:int;not null;default:0" json:"researchCalls"`
	ShellGitCalls       int32  `gorm:"type:int;not null;default:0" json:"shellGitCalls"`
	ShellTestCalls      int32  `gorm:"type:int;not null;default:0" json:"shellTestCalls"`
	ShellBuildCalls     int32  `gorm:"type:int;not null;default:0" json:"shellBuildCalls"`
	ShellOtherCalls     int32  `gorm:"type:int;not null;default:0" json:"shellOtherCalls"`
	SubagentCalls       int32  `gorm:"type:int;not null;default:0" json:"subagentCalls"`
	SkillUses           int32  `gorm:"type:int;not null;default:0" json:"skillUses"`
	TicketReadCalls     int32  `gorm:"type:int;not null;default:0" json:"ticketReadCalls"`
	TicketWriteCalls    int32  `gorm:"type:int;not null;default:0" json:"ticketWriteCalls"`
	GitHostMcpCalls     int32  `gorm:"type:int;not null;default:0" json:"gitHostMcpCalls"`
	BrowserMcpCalls     int32  `gorm:"type:int;not null;default:0" json:"browserMcpCalls"`
	OtherMcpCalls       int32  `gorm:"type:int;not null;default:0" json:"otherMcpCalls"`
	OtherToolCalls      int32  `gorm:"type:int;not null;default:0" json:"otherToolCalls"`
	CommitCount         int32  `gorm:"type:int;not null;default:0" json:"commitCount"`
	OtherEventCount     int32  `gorm:"type:int;not null;default:0" json:"otherEventCount"`
}

func (AiSessionSlot) TableName() string { return "ai_session_slots" }
