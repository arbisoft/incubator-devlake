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

package e2e

import (
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/plugins/claude_otel/models"
	"github.com/apache/incubator-devlake/plugins/claude_otel/service"
	"github.com/stretchr/testify/require"
	collectorlogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	commonv1 "go.opentelemetry.io/proto/otlp/common/v1"
	logsv1 "go.opentelemetry.io/proto/otlp/logs/v1"
)

const (
	slotsSession      = "sess-slots-1"
	slotsOtherSession = "sess-slots-2"
	slotsCommit       = "89abcdef0123456789abcdef0123456789abcdef"
)

func (w *world) insertSlotRecords(records ...*logsv1.LogRecord) {
	w.insertLogRequest(&collectorlogs.ExportLogsServiceRequest{ResourceLogs: []*logsv1.ResourceLogs{clientLogResource(records...)}})
	w.drainNow()
}

func slotToolResult(session string, at time.Time, sequence int64, tool string, extra ...*commonv1.KeyValue) *logsv1.LogRecord {
	return sessionRecord(a1, session, "p-slots-1", "tool_result", at, sequence, append([]*commonv1.KeyValue{strAttr("tool_name", tool), strAttr("success", "true")}, extra...)...)
}

// slotsSetup stores a session over two 5-minute slots and a second session with only a startup event, and returns the first slot's start.
func slotsSetup(t *testing.T) (*world, time.Time) {
	w := newWorld(t)
	w.connection("alpha", orgR, w.day(-5))
	slot := w.day(-2).Add(9 * time.Hour)
	s := time.Second
	w.insertSlotRecords(
		sessionRecord(a1, slotsSession, "p-slots-1", "user_prompt", slot.Add(2*time.Minute), 1, intAttr("prompt_length", 10)),
		sessionRecord(a1, slotsSession, "p-slots-1", "api_request", slot.Add(2*time.Minute+5*s), 2, strAttr("query_source", "repl_main_thread"), strAttr("model", "claude-sonnet-5-5"),
			intAttr("input_tokens", 10), intAttr("output_tokens", 5), intAttr("cache_read_tokens", 200), intAttr("cache_creation_tokens", 3000), strAttr("cost_usd", "0.25")),
		slotToolResult(slotsSession, slot.Add(2*time.Minute+10*s), 3, "Bash", strAttr("tool_parameters", `{"bash_program":"go","bash_subcommand":"test"}`)),
		slotToolResult(slotsSession, slot.Add(2*time.Minute+20*s), 4, "mcp_tool", strAttr("mcp_server.name", "plane"), strAttr("tool_parameters", `{"mcp_tool_name":"create_work_item"}`)),
		sessionRecord(a1, slotsSession, "p-slots-1", "hook_execution_complete", slot.Add(3*time.Minute), 5, strAttr("num_hooks", "1"), strAttr("num_blocking", "0"), strAttr("num_non_blocking_error", "0"), strAttr("total_duration_ms", "10")),
		sessionRecord(a1, slotsOtherSession, "", "plugin_loaded", slot.Add(time.Minute), 1),
	)
	w.insertSlotRecords(
		sessionRecord(a1, slotsSession, "p-slots-1", "api_request", slot.Add(6*time.Minute), 6, strAttr("query_source", "repl_main_thread"), strAttr("model", "claude-sonnet-5-5"),
			intAttr("input_tokens", 1), intAttr("output_tokens", 1), intAttr("cache_read_tokens", 1), intAttr("cache_creation_tokens", 1), strAttr("cost_usd", "5.0")),
		slotToolResult(slotsSession, slot.Add(6*time.Minute+10*s), 7, "Bash", strAttr("vcs.ref.head.revision", slotsCommit)),
	)
	return w, slot
}

func slotRows(w *world) []ai.AiSessionSlot {
	return snapshot[ai.AiSessionSlot](w, "session_id, slot_start", "workspace_key = ?", orgR)
}

func TestSessionSlotsLiveRollup(t *testing.T) {
	w, slot := slotsSetup(t)
	rows := slotRows(w)
	require.Len(t, rows, 3)

	first, second, startup := rows[0], rows[1], rows[2]
	require.Equal(t, slotsSession, first.SessionId)
	require.True(t, first.SlotStart.Equal(slot), "slot_start = %s", first.SlotStart)
	require.True(t, first.FirstEventAt.Equal(slot.Add(2*time.Minute)), "first_event_at = %s", first.FirstEventAt)
	require.True(t, first.LastEventAt.Equal(slot.Add(3*time.Minute)), "last_event_at = %s", first.LastEventAt)
	require.True(t, first.Active)
	require.False(t, first.Headless)
	require.Equal(t, a1.logUserKey(), first.UserKey)
	require.Equal(t, a1.email(), first.UserEmail)
	require.EqualValues(t, []int32{1, 1, 2, 1, 1, 1, 0, 0}, []int32{first.PromptCount, first.ApiRequestCount, first.ToolCallCount, first.ShellTestCalls, first.TicketWriteCalls, first.OtherEventCount, first.CommitCount, first.SkillUses})
	require.EqualValues(t, []int64{10, 5, 200, 3000}, []int64{first.InputTokens, first.OutputTokens, first.CacheReadTokens, first.CacheCreationTokens})
	require.Equal(t, "0.25000000", first.EstimatedCostUsd)

	require.Equal(t, slotsSession, second.SessionId)
	require.True(t, second.SlotStart.Equal(slot.Add(5*time.Minute)), "slot_start = %s", second.SlotStart)
	require.True(t, second.Active)
	require.EqualValues(t, []int32{0, 1, 1, 0, 0, 0, 1}, []int32{second.PromptCount, second.ApiRequestCount, second.ToolCallCount, second.ShellTestCalls, second.TicketWriteCalls, second.OtherEventCount, second.CommitCount})
	require.EqualValues(t, 1, second.ShellOtherCalls)
	require.Equal(t, "5.00000000", second.EstimatedCostUsd)

	require.Equal(t, slotsOtherSession, startup.SessionId)
	require.False(t, startup.Active)
	require.EqualValues(t, 1, startup.OtherEventCount)
	require.Zero(t, startup.ToolCallCount)
}

func TestSessionSlotsRebuildIsIdempotent(t *testing.T) {
	w, slot := slotsSetup(t)
	before := slotRows(w)
	require.Len(t, before, 3)

	_, err := service.CreateOtelReplay(e2eUser, &service.OtelReplayInput{OtelReplayRange: w.replayDates(-2, -2)})
	require.NoError(t, err)
	w.drainNow()

	require.Equal(t, before, slotRows(w))
	require.EqualValues(t, 3, w.count(&ai.AiSessionSlot{}, "workspace_key = ? AND slot_start >= ?", orgR, slot))
	w.requireLogReplayCompleted(2)
}

func TestSessionSlotsLateEventRebuildsOnlyItsSlot(t *testing.T) {
	w, slot := slotsSetup(t)
	var before []ai.AiSessionSlot
	require.NoError(t, w.tester.Dal.All(&before, dal.From(&ai.AiSessionSlot{}), dal.Where("workspace_key = ?", orgR), dal.Orderby("session_id, slot_start")))
	require.Len(t, before, 3)

	time.Sleep(1100 * time.Millisecond)
	w.insertSlotRecords(slotToolResult(slotsSession, slot.Add(3*time.Minute+30*time.Second), 8, "Edit"))

	var after []ai.AiSessionSlot
	require.NoError(t, w.tester.Dal.All(&after, dal.From(&ai.AiSessionSlot{}), dal.Where("workspace_key = ?", orgR), dal.Orderby("session_id, slot_start")))
	require.Len(t, after, 3)
	require.EqualValues(t, before[0].ToolCallCount+1, after[0].ToolCallCount)
	require.EqualValues(t, 1, after[0].EditCalls)
	require.True(t, after[0].LastEventAt.Equal(slot.Add(3*time.Minute+30*time.Second)), "last_event_at = %s", after[0].LastEventAt)
	require.True(t, after[0].UpdatedAt.After(before[0].UpdatedAt))
	require.Equal(t, before[1], after[1])
	require.Equal(t, before[2], after[2])
}

const slotsLaterSession = "sess-slots-3"

// simulateUpgrade removes the slot rows, and the backfill state unless keepState, as if the events predate the slots table.
func simulateUpgrade(w *world, keepState bool) {
	require.NoError(w.t, w.tester.Dal.Delete(&ai.AiSessionSlot{}, dal.Where("1 = 1")))
	if !keepState {
		require.NoError(w.t, w.tester.Dal.Delete(&models.OtelBackfillState{}, dal.Where("1 = 1")))
	}
}

func backfillState(w *world) models.OtelBackfillState {
	rows := snapshot[models.OtelBackfillState](w, "name", "name = ?", "session_slots")
	require.Len(w.t, rows, 1)
	return rows[0]
}

// slotsUpgradeSetup is slotsSetup plus a session on an earlier day.
func slotsUpgradeSetup(t *testing.T) (*world, []ai.AiSessionSlot) {
	w, _ := slotsSetup(t)
	w.insertSlotRecords(slotToolResult(slotsLaterSession, w.day(-4).Add(14*time.Hour+7*time.Minute), 1, "Edit"))
	rows := slotRows(w)
	require.Len(t, rows, 4)
	return w, rows
}

func TestSessionSlotBackfillMatchesLiveFill(t *testing.T) {
	w, want := slotsUpgradeSetup(t)
	simulateUpgrade(w, false)
	require.Zero(t, w.count(&ai.AiSessionSlot{}, "1 = 1"))

	w.drainNow()

	require.Equal(t, want, slotRows(w))
	state := backfillState(w)
	require.NotNil(t, state.FinishedAt)
	require.EqualValues(t, len(want), state.RowsWritten)
}

func TestSessionSlotBackfillStaysInWindow(t *testing.T) {
	w := newWorld(t)
	w.connection("alpha", orgR, w.day(-120))
	old, recent := w.day(-100).Add(9*time.Hour), w.day(-10).Add(9*time.Hour)
	w.insertSlotRecords(
		slotToolResult(slotsSession, old, 1, "Edit"),
		slotToolResult(slotsOtherSession, recent, 1, "Edit"),
	)
	require.EqualValues(t, 2, w.count(&ai.AiSessionSlot{}, "1 = 1"))
	want := snapshot[ai.AiSessionSlot](w, "session_id, slot_start", "session_id = ?", slotsOtherSession)
	require.Len(t, want, 1)
	simulateUpgrade(w, false)

	w.drainNow()

	require.Equal(t, want, slotRows(w))
	require.EqualValues(t, 1, backfillState(w).RowsWritten)
}

func TestSessionSlotBackfillRunsOnce(t *testing.T) {
	w, _ := slotsUpgradeSetup(t)
	simulateUpgrade(w, false)
	w.drainNow()
	require.NotNil(t, backfillState(w).FinishedAt)

	simulateUpgrade(w, true)
	w.drainNow()

	require.Zero(t, w.count(&ai.AiSessionSlot{}, "1 = 1"))
}

func TestSessionSlotBackfillResumes(t *testing.T) {
	w, want := slotsUpgradeSetup(t)
	simulateUpgrade(w, false)

	now := time.Now().UTC()
	for step := 0; step < 2; step++ {
		changed, err := w.drainer.PollOnce(now)
		require.NoError(t, err)
		require.True(t, changed)
	}
	state := backfillState(w)
	require.Nil(t, state.FinishedAt)
	require.Less(t, w.count(&ai.AiSessionSlot{}, "1 = 1"), int64(len(want)))

	require.NoError(t, service.NewConverterDrainer().Drain(now.Add(time.Minute)))

	require.Equal(t, want, slotRows(w))
	require.NotNil(t, backfillState(w).FinishedAt)
}

func TestSessionSlotBackfillFreshDatabaseFinishesAtOnce(t *testing.T) {
	w := newWorld(t)

	w.drainNow()

	state := backfillState(w)
	require.NotNil(t, state.FinishedAt)
	require.Zero(t, state.RowsWritten)
	require.Zero(t, w.count(&ai.AiSessionSlot{}, "1 = 1"))
}
