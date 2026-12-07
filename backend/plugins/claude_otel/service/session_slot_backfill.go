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
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/plugins/claude_otel/models"
)

const (
	sessionSlotBackfillName = "session_slots"
	sessionSlotBackfillPage = 30 * time.Minute
	// sessionSlotBackfillWindow matches raw batch retention, which bounds the work on every instance.
	sessionSlotBackfillWindow     = rawBatchRetention
	sessionSlotBackfillRetryDelay = time.Minute
)

const sessionSlotBackfillEventFilter = "session_id <> '' AND organization_id <> '' AND event_timestamp >= ? AND event_timestamp < ?"

// backfillSessionSlots fills ai_session_slots once from the stored events, one page per call, and reports whether it changed state.
func (c *rawConverter) backfillSessionSlots() (bool, errors.Error) {
	now := c.now().UTC()
	if now.Before(c.nextBackfillAt) {
		return false, nil
	}
	changed, err := c.stepSessionSlotBackfill(now)
	if err != nil {
		c.nextBackfillAt = now.Add(sessionSlotBackfillRetryDelay)
		return false, errors.Default.Wrap(err, "Claude Code OTel session slot backfill")
	}
	return changed, nil
}

func (c *rawConverter) stepSessionSlotBackfill(now time.Time) (bool, error) {
	state := &models.OtelBackfillState{}
	if err := c.db.First(state, dal.Where("name = ?", sessionSlotBackfillName)); err != nil {
		if !c.db.IsErrorNotFound(err) {
			return false, fmt.Errorf("read backfill state: %w", err)
		}
		return true, c.startSessionSlotBackfill(now)
	}
	if state.FinishedAt != nil {
		return false, nil
	}
	cursor, until := state.CursorAt.UTC(), state.UntilAt.UTC()
	next, err := c.firstSlotEventAt(cursor, until)
	if err != nil {
		return false, err
	}
	if next == nil {
		return true, c.finishSessionSlotBackfill(state, now)
	}
	pageStart := sessionSlotStart(*next)
	return true, c.backfillSessionSlotPage(pageStart, minTime(pageStart.Add(sessionSlotBackfillPage), until), now)
}

// firstSlotEventAt is the timestamp of the earliest slot-eligible event in [from, to), or nil.
func (c *rawConverter) firstSlotEventAt(from, to time.Time) (*time.Time, error) {
	event := &models.OtelEvent{}
	err := c.db.First(event,
		dal.Select("event_timestamp"),
		dal.Where(sessionSlotBackfillEventFilter, from, to),
		dal.Orderby("event_timestamp ASC"),
		dal.Limit(1),
	)
	if err != nil {
		if c.db.IsErrorNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("find next event to backfill: %w", err)
	}
	at := event.EventTimestamp.UTC()
	return &at, nil
}

func (c *rawConverter) startSessionSlotBackfill(now time.Time) error {
	until := sessionSlotStart(now).Add(sessionSlotLength)
	earliest, err := c.firstSlotEventAt(until.Add(-sessionSlotBackfillWindow), until)
	if err != nil {
		return err
	}
	state := &models.OtelBackfillState{Name: sessionSlotBackfillName, CursorAt: until, UntilAt: until, StartedAt: now, UpdatedAt: now}
	if earliest == nil {
		state.FinishedAt = &now
	} else {
		state.CursorAt = sessionSlotStart(*earliest)
	}
	if err := c.db.CreateIfNotExist(state); err != nil {
		return fmt.Errorf("create backfill state: %w", err)
	}
	if earliest == nil {
		c.logInfo("Claude Code OTel session slot backfill had nothing to fill")
	} else {
		c.logInfo("Claude Code OTel session slot backfill started: %s to %s", state.CursorAt.Format(time.RFC3339), until.Format(time.RFC3339))
	}
	return nil
}

func (c *rawConverter) finishSessionSlotBackfill(state *models.OtelBackfillState, now time.Time) error {
	err := c.db.UpdateColumns(&models.OtelBackfillState{},
		[]dal.DalSet{
			{ColumnName: "finished_at", Value: now},
			{ColumnName: "cursor_at", Value: state.UntilAt},
			{ColumnName: "updated_at", Value: now},
		},
		dal.Where("name = ?", sessionSlotBackfillName),
	)
	if err != nil {
		return fmt.Errorf("finish backfill state: %w", err)
	}
	c.logInfo("Claude Code OTel session slot backfill finished: %d slots in %s", state.RowsWritten, now.Sub(state.StartedAt).Round(time.Second))
	return nil
}

// backfillSessionSlotPage rebuilds the slots of [pageStart, pageEnd) from stored events and moves the cursor, holding the converter lease.
func (c *rawConverter) backfillSessionSlotPage(pageStart, pageEnd, now time.Time) (err error) {
	tx := c.db.Begin()
	defer func() {
		if err != nil {
			c.rollback(tx)
		}
	}()
	if err = tx.First(&models.OtelConverterLease{},
		dal.Where("name = ? AND owner = ? AND lease_until > ?", converterLeaseName, c.workerID, now),
		dal.Lock(true, false),
	); err != nil {
		if tx.IsErrorNotFound(err) {
			return fmt.Errorf("converter lease lost")
		}
		return fmt.Errorf("verify converter lease: %w", err)
	}
	var events []*models.OtelEvent
	if err = tx.All(&events, sessionSlotEventColumns, dal.Where(sessionSlotBackfillEventFilter, pageStart, pageEnd)); err != nil {
		return fmt.Errorf("load events to backfill: %w", err)
	}
	rows := buildSessionSlots(events)
	if err = tx.Delete(&ai.AiSessionSlot{}, dal.Where("slot_start >= ? AND slot_start < ?", pageStart, pageEnd)); err != nil {
		return fmt.Errorf("clear Claude Code session slots: %w", err)
	}
	if err = createInBatches(tx, rows, "write Claude Code session slots"); err != nil {
		return err
	}
	if err = tx.UpdateColumns(&models.OtelBackfillState{},
		[]dal.DalSet{
			{ColumnName: "cursor_at", Value: pageEnd},
			{ColumnName: "rows_written", Value: dal.Expr("rows_written + ?", len(rows))},
			{ColumnName: "updated_at", Value: now},
		},
		dal.Where("name = ?", sessionSlotBackfillName),
	); err != nil {
		return fmt.Errorf("advance backfill cursor: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit session slot backfill page: %w", err)
	}
	return nil
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func (c *rawConverter) logInfo(format string, args ...interface{}) {
	if c.logger != nil {
		c.logger.Info(format, args...)
	}
}
