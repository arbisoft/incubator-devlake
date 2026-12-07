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

package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/plugins/claude_otel/models"
)

const sessionSlotLength = 5 * time.Minute

// terminalTypeNonInteractive is the terminal.type of headless (-p) sessions.
const terminalTypeNonInteractive = "non-interactive"

// sessionSlotAttributeEvents are the events whose attributes a slot reads.
var sessionSlotAttributeEvents = []string{eventUserPrompt, eventAPIRequest, eventToolResult, eventSkillActivated}

// sessionSlotEventColumns are the event columns a slot reads; attributes are loaded only for the events that use them.
var sessionSlotEventColumns = dal.Select("event_key, connection_id, organization_id, user_key, user_email, session_id, event_name, event_sequence, event_timestamp, " +
	"terminal_type, query_source, tool_name, skill_name, mcp_server_name, cost_usd, input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, " +
	"CASE WHEN event_name IN ('" + strings.Join(sessionSlotAttributeEvents, "', '") + "') THEN attributes END AS attributes")

// sessionSlotCounters maps each tool activityKind to the slot counter it adds to; the skill kind has none.
var sessionSlotCounters = map[activityKind]func(*ai.AiSessionSlot) *int32{
	activityEdit:        func(s *ai.AiSessionSlot) *int32 { return &s.EditCalls },
	activityResearch:    func(s *ai.AiSessionSlot) *int32 { return &s.ResearchCalls },
	activityShellGit:    func(s *ai.AiSessionSlot) *int32 { return &s.ShellGitCalls },
	activityShellTest:   func(s *ai.AiSessionSlot) *int32 { return &s.ShellTestCalls },
	activityShellBuild:  func(s *ai.AiSessionSlot) *int32 { return &s.ShellBuildCalls },
	activityShellOther:  func(s *ai.AiSessionSlot) *int32 { return &s.ShellOtherCalls },
	activitySubagent:    func(s *ai.AiSessionSlot) *int32 { return &s.SubagentCalls },
	activityTicketRead:  func(s *ai.AiSessionSlot) *int32 { return &s.TicketReadCalls },
	activityTicketWrite: func(s *ai.AiSessionSlot) *int32 { return &s.TicketWriteCalls },
	activityGitHostMCP:  func(s *ai.AiSessionSlot) *int32 { return &s.GitHostMcpCalls },
	activityBrowserMCP:  func(s *ai.AiSessionSlot) *int32 { return &s.BrowserMcpCalls },
	activityOtherMCP:    func(s *ai.AiSessionSlot) *int32 { return &s.OtherMcpCalls },
	activityOtherTool:   func(s *ai.AiSessionSlot) *int32 { return &s.OtherToolCalls },
}

// sessionSlotStart is the UTC 5-minute slot an instant falls in.
func sessionSlotStart(at time.Time) time.Time { return at.UTC().Truncate(sessionSlotLength) }

type sessionSlotKey struct {
	organization string
	session      string
	slot         time.Time
}

// slotBuilder accumulates the slot row and the distinct values that need a set.
type slotBuilder struct {
	row     *ai.AiSessionSlot
	commits map[string]struct{}
	skills  *skillCollector
}

// buildSessionSlots returns one row per (organization, session, slot) of the events, ordered by workspace key, session and slot.
func buildSessionSlots(events []*models.OtelEvent) []*ai.AiSessionSlot {
	ordered := make([]*models.OtelEvent, 0, len(events))
	for _, event := range events {
		if event.SessionId != "" && event.OrganizationId != "" {
			ordered = append(ordered, event)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		return lessEventOrder(ordered[i].EventTimestamp, int64Value(ordered[i].EventSequence), ordered[j].EventTimestamp, int64Value(ordered[j].EventSequence))
	})
	builders := make(map[sessionSlotKey]*slotBuilder)
	for _, event := range ordered {
		key := sessionSlotKey{event.OrganizationId, event.SessionId, sessionSlotStart(event.EventTimestamp)}
		builder := builders[key]
		if builder == nil {
			builder = newSlotBuilder(key)
			builders[key] = builder
		}
		builder.apply(event)
	}
	rows := make([]*ai.AiSessionSlot, 0, len(builders))
	for _, builder := range builders {
		builder.row.CommitCount = int32(len(builder.commits))
		builder.skills.mergeNamespaced()
		builder.row.SkillUses = int32(len(builder.skills.order))
		rows = append(rows, builder.row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].WorkspaceKey != rows[j].WorkspaceKey {
			return rows[i].WorkspaceKey < rows[j].WorkspaceKey
		}
		if rows[i].SessionId != rows[j].SessionId {
			return rows[i].SessionId < rows[j].SessionId
		}
		return rows[i].SlotStart.Before(rows[j].SlotStart)
	})
	return rows
}

func newSlotBuilder(key sessionSlotKey) *slotBuilder {
	return &slotBuilder{
		row: &ai.AiSessionSlot{
			DomainEntity:     domainlayer.NewDomainEntity(ai.CanonicalKey{Kind: ai.IDKindSessionSlot, Provider: aiProviderClaude, WorkspaceKey: key.organization, Grain: []string{key.session, ai.TimeGrain(key.slot)}}.ID()),
			Provider:         aiProviderClaude,
			WorkspaceKey:     key.organization,
			SessionId:        key.session,
			SlotStart:        key.slot,
			EstimatedCostUsd: "0.00000000",
		},
		commits: make(map[string]struct{}),
		skills:  newSkillCollector(key.organization, ""),
	}
}

// apply adds one event, in event order, to the slot.
func (b *slotBuilder) apply(event *models.OtelEvent) {
	row := b.row
	if row.FirstEventAt.IsZero() || event.EventTimestamp.Before(row.FirstEventAt) {
		row.FirstEventAt = event.EventTimestamp
	}
	if event.EventTimestamp.After(row.LastEventAt) {
		row.LastEventAt = event.EventTimestamp
	}
	if event.UserKey != "" {
		row.UserKey, row.SourceConnectionId = event.UserKey, event.ConnectionId
	}
	if email := stringValue(event.UserEmail); email != "" {
		row.UserEmail = email
	}
	if event.TerminalType == terminalTypeNonInteractive || event.QuerySource == sdkQuerySource {
		row.Headless = true
	}
	attributes := eventAttributes(event)
	if url := repositoryURL(attributes); url != nil {
		row.RepositoryUrl = url
	}
	switch event.EventName {
	case eventUserPrompt:
		row.Active = true
		row.PromptCount++
	case eventAPIRequest:
		row.Active = true
		b.applyAPIRequest(event)
	case eventToolResult:
		row.Active = true
		b.applyToolResult(event, attributes)
	default:
		row.OtherEventCount++
		if event.EventName == eventSkillActivated {
			b.skills.add(event.SkillName, ai.SkillDetectedViaActivation, "", "", "", event.EventTimestamp)
		}
	}
}

func (b *slotBuilder) applyAPIRequest(event *models.OtelEvent) {
	row := b.row
	row.ApiRequestCount++
	row.InputTokens += event.InputTokens
	row.OutputTokens += event.OutputTokens
	row.CacheReadTokens += event.CacheReadTokens
	row.CacheCreationTokens += event.CacheCreationTokens
	if event.CostUsd != nil {
		if total, err := addDecimal(row.EstimatedCostUsd, *event.CostUsd, 8); err == nil {
			row.EstimatedCostUsd = total
		}
	}
}

func (b *slotBuilder) applyToolResult(event *models.OtelEvent, attributes map[string]interface{}) {
	b.row.ToolCallCount++
	kind := classifyToolCall(toolCall{
		toolName:       event.ToolName,
		mcpServerName:  event.McpServerName,
		mcpToolName:    toolParameterString(attributes, "mcp_tool_name"),
		bashProgram:    toolParameterString(attributes, bashProgramParameter),
		bashSubcommand: toolParameterString(attributes, bashSubcommandParameter),
	})
	if counter, ok := sessionSlotCounters[kind]; ok {
		*counter(b.row)++
	}
	if kind == activitySkill {
		b.skills.add(event.SkillName, ai.SkillDetectedViaSkillTool, "", "", "", event.EventTimestamp)
	}
	sha := strings.ToLower(strings.TrimSpace(eventString(attributes, headRevisionAttribute)))
	if commitShaPattern.MatchString(sha) {
		b.commits[sha] = struct{}{}
	}
}

// toolParameterString reads one field of tool_parameters, which events store parsed; an unparsed value reads as empty.
func toolParameterString(attributes map[string]interface{}, key string) string {
	parameters, _ := attributes[toolParametersAttribute].(map[string]interface{})
	value, _ := parameters[key].(string)
	return value
}

// rebuildSessionSlots rereads the stored events of the slots a batch touched and replaces those slots' rows.
func rebuildSessionSlots(tx dal.Transaction, workspaceKey string, target *sessionTarget) error {
	touched := make([]time.Time, 0, len(target.slots))
	for slot := range target.slots {
		touched = append(touched, slot)
	}
	sort.Slice(touched, func(i, j int) bool { return touched[i].Before(touched[j]) })
	earliest, latest := touched[0], touched[len(touched)-1]
	loaded := make([]*models.OtelEvent, 0)
	if err := tx.All(&loaded, sessionSlotEventColumns, dal.Where("session_id = ? AND organization_id = ? AND event_timestamp >= ? AND event_timestamp < ?",
		target.sessionID, workspaceKey, earliest, latest.Add(sessionSlotLength))); err != nil {
		return fmt.Errorf("load Claude Code session slot events: %w", err)
	}
	events := make([]*models.OtelEvent, 0, len(loaded))
	for _, event := range loaded {
		if _, ok := target.slots[sessionSlotStart(event.EventTimestamp)]; ok {
			events = append(events, event)
		}
	}
	if err := tx.Delete(&ai.AiSessionSlot{}, dal.Where("workspace_key = ? AND session_id = ? AND slot_start IN ?", workspaceKey, target.sessionID, touched)); err != nil {
		return fmt.Errorf("clear Claude Code session slots: %w", err)
	}
	return createInBatches(tx, buildSessionSlots(events), "write Claude Code session slots")
}
