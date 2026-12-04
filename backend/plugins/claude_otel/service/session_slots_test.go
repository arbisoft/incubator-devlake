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
	"encoding/json"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/plugins/claude_otel/models"
	"github.com/stretchr/testify/require"
)

// withStoredToolParameters sets tool_parameters the way stored events hold it: parsed into an object.
func withStoredToolParameters(parameters string) func(*models.OtelEvent) {
	return func(e *models.OtelEvent) {
		e.Attributes = json.RawMessage(`{"` + toolParametersAttribute + `":` + parameters + `}`)
	}
}

func TestBuildSessionSlots(t *testing.T) {
	const org, other = testOrganizationID, "11111111-2222-3333-4444-555555555555"
	base := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	sequence := int64(0)
	event := func(name, session, organization string, at time.Time, attributes map[string]string, mutate func(*models.OtelEvent)) *models.OtelEvent {
		sequence++
		e := otelEventWith(name, "p1", at, sequence, attributes)
		e.SessionId, e.OrganizationId, e.UserKey, e.ConnectionId = session, organization, "user-1", 7
		if mutate != nil {
			mutate(e)
		}
		return e
	}
	in := func(name string, at time.Time, attributes map[string]string, mutate func(*models.OtelEvent)) *models.OtelEvent {
		return event(name, "s1", org, at, attributes, mutate)
	}
	toolResult := func(at time.Time, tool string, attributes map[string]string, mutate func(*models.OtelEvent)) *models.OtelEvent {
		return in(eventToolResult, at, attributes, func(e *models.OtelEvent) {
			e.ToolName = tool
			if mutate != nil {
				mutate(e)
			}
		})
	}
	tests := []struct {
		name   string
		events []*models.OtelEvent
		check  func(t *testing.T, rows []*ai.AiSessionSlot)
	}{
		{"slot boundaries", []*models.OtelEvent{
			in(eventUserPrompt, base, nil, nil),
			in(eventAPIRequest, base.Add(4*time.Minute+59*time.Second+999*time.Millisecond), nil, nil),
			in(eventAPIRequest, base.Add(5*time.Minute), nil, nil),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.Len(t, rows, 2)
			require.Equal(t, base, rows[0].SlotStart)
			require.Equal(t, base.Add(5*time.Minute), rows[1].SlotStart)
			require.Equal(t, base, rows[0].FirstEventAt)
			require.Equal(t, base.Add(4*time.Minute+59*time.Second+999*time.Millisecond), rows[0].LastEventAt)
			require.EqualValues(t, 1, rows[0].PromptCount)
			require.EqualValues(t, 1, rows[0].ApiRequestCount)
			require.EqualValues(t, 1, rows[1].ApiRequestCount)
			require.Equal(t, ai.CanonicalKey{Kind: ai.IDKindSessionSlot, Provider: aiProviderClaude, WorkspaceKey: org, Grain: []string{"s1", ai.TimeGrain(base)}}.ID(), rows[0].Id)
			require.Equal(t, "user-1", rows[0].UserKey)
			require.EqualValues(t, 7, rows[0].SourceConnectionId)
		}},
		{"agent-only slot is active", []*models.OtelEvent{
			in(eventAPIRequest, base, nil, nil),
			toolResult(base.Add(time.Second), "Edit", nil, nil),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.Len(t, rows, 1)
			require.True(t, rows[0].Active)
			require.EqualValues(t, 0, rows[0].PromptCount)
			require.EqualValues(t, 1, rows[0].ToolCallCount)
			require.EqualValues(t, 1, rows[0].EditCalls)
		}},
		{"startup-only slot is inactive", []*models.OtelEvent{
			in(eventHookExecutionComplete, base, nil, nil),
			in("plugin_loaded", base.Add(time.Second), nil, nil),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.Len(t, rows, 1)
			require.False(t, rows[0].Active)
			require.EqualValues(t, 2, rows[0].OtherEventCount)
			require.EqualValues(t, "0.00000000", rows[0].EstimatedCostUsd)
		}},
		{"headless by terminal type", []*models.OtelEvent{
			in(eventAPIRequest, base, nil, func(e *models.OtelEvent) { e.TerminalType = "non-interactive" }),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.True(t, rows[0].Headless)
		}},
		{"headless by sdk query source", []*models.OtelEvent{
			in(eventAPIRequest, base, nil, func(e *models.OtelEvent) { e.QuerySource = "sdk" }),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.True(t, rows[0].Headless)
		}},
		{"interactive is not headless", []*models.OtelEvent{
			in(eventAPIRequest, base, nil, func(e *models.OtelEvent) { e.TerminalType, e.QuerySource = "iTerm.app", "repl_main_thread" }),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.False(t, rows[0].Headless)
		}},
		{"cost and tokens sum", []*models.OtelEvent{
			in(eventAPIRequest, base, nil, func(e *models.OtelEvent) {
				e.CostUsd, e.InputTokens, e.OutputTokens, e.CacheReadTokens, e.CacheCreationTokens = strPtr("0.25"), 1, 2, 3, 4
			}),
			in(eventAPIRequest, base.Add(time.Second), nil, func(e *models.OtelEvent) {
				e.CostUsd, e.InputTokens, e.OutputTokens, e.CacheReadTokens, e.CacheCreationTokens = strPtr("5.0"), 10, 20, 30, 40
			}),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.Equal(t, "5.25000000", rows[0].EstimatedCostUsd)
			require.EqualValues(t, 2, rows[0].ApiRequestCount)
			require.EqualValues(t, []int64{11, 22, 33, 44}, []int64{rows[0].InputTokens, rows[0].OutputTokens, rows[0].CacheReadTokens, rows[0].CacheCreationTokens})
		}},
		{"same commit twice counts once", []*models.OtelEvent{
			toolResult(base, "Bash", map[string]string{headRevisionAttribute: "0123456789ABCDEF0123456789abcdef01234567"}, nil),
			toolResult(base.Add(time.Second), "Bash", map[string]string{headRevisionAttribute: "0123456789abcdef0123456789abcdef01234567"}, nil),
			toolResult(base.Add(2*time.Second), "Bash", map[string]string{headRevisionAttribute: "not-a-sha"}, nil),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.EqualValues(t, 1, rows[0].CommitCount)
		}},
		{"namespaced skill merges", []*models.OtelEvent{
			in(eventSkillActivated, base, nil, func(e *models.OtelEvent) { e.SkillName = "review" }),
			toolResult(base.Add(time.Second), skillToolName, nil, func(e *models.OtelEvent) { e.SkillName = "plugin:review" }),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.EqualValues(t, 1, rows[0].SkillUses)
			require.EqualValues(t, 0, rows[0].OtherToolCalls)
			require.EqualValues(t, 1, rows[0].OtherEventCount)
		}},
		{"repository last seen wins", []*models.OtelEvent{
			in(eventAPIRequest, base, map[string]string{repositoryURLAttribute: "https://github.com/acme/one"}, nil),
			in(eventAPIRequest, base.Add(time.Second), map[string]string{repositoryURLAttribute: "https://github.com/acme/two"}, nil),
			in(eventAPIRequest, base.Add(2*time.Second), nil, nil),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.NotNil(t, rows[0].RepositoryUrl)
			require.Equal(t, "https://github.com/acme/two", *rows[0].RepositoryUrl)
		}},
		{"no session or organization means no row", []*models.OtelEvent{
			event(eventAPIRequest, "", org, base, nil, nil),
			event(eventAPIRequest, "s1", "", base, nil, nil),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.Empty(t, rows)
		}},
		{"bash go test", []*models.OtelEvent{
			toolResult(base, "Bash", nil, withStoredToolParameters(`{"bash_program":"go","bash_subcommand":"test"}`)),
			toolResult(base.Add(time.Second), "Bash", map[string]string{toolParametersAttribute: `not json`}, nil),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.EqualValues(t, 2, rows[0].ToolCallCount)
			require.EqualValues(t, 1, rows[0].ShellTestCalls)
			require.EqualValues(t, 1, rows[0].ShellOtherCalls)
		}},
		{"mcp tool result", []*models.OtelEvent{
			toolResult(base, "mcp_tool", nil, func(e *models.OtelEvent) {
				e.McpServerName = "plane"
				withStoredToolParameters(`{"mcp_tool_name":"create_work_item"}`)(e)
			}),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.EqualValues(t, 1, rows[0].TicketWriteCalls)
		}},
		{"two sessions are ordered", []*models.OtelEvent{
			event(eventAPIRequest, "s2", org, base, nil, nil),
			event(eventAPIRequest, "s1", org, base.Add(10*time.Minute), nil, nil),
			event(eventAPIRequest, "s1", org, base, nil, nil),
			event(eventAPIRequest, "s0", other, base, nil, nil),
		}, func(t *testing.T, rows []*ai.AiSessionSlot) {
			require.Len(t, rows, 4)
			got := make([]string, 0, len(rows))
			for _, row := range rows {
				got = append(got, row.WorkspaceKey+"/"+row.SessionId+"/"+row.SlotStart.Format("15:04"))
			}
			require.Equal(t, []string{org + "/s1/09:00", org + "/s1/09:10", org + "/s2/09:00", other + "/s0/09:00"}, got)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.check(t, buildSessionSlots(test.events))
		})
	}
}
