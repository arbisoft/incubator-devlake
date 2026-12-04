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
	"net/http"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/claude_otel/models"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const (
	ingestionStatusContractVersion  = 1
	ingestionStatusRecentBatchLimit = 100
	permanentErrorWindow            = 24 * time.Hour
	healthDegradedBacklogAge        = 5 * time.Minute
	healthUnhealthyBacklogAge       = 30 * time.Minute
	healthUnhealthyPermanentErrors  = 5
	maxDecodedPayloadBytes          = 16 << 20
)

const (
	ingestionHealthHealthy   = "healthy"
	ingestionHealthDegraded  = "degraded"
	ingestionHealthUnhealthy = "unhealthy"
)

type OtelIngestionStatus struct {
	ContractVersion       int                         `json:"contractVersion"`
	State                 string                      `json:"state"`
	Reasons               []string                    `json:"reasons"`
	BatchCounts           map[string]int64            `json:"batchCounts"`
	OldestNonterminal     *OtelOldestNonterminalBatch `json:"oldestNonterminal,omitempty"`
	ConverterLease        *OtelConverterLeaseStatus   `json:"converterLease,omitempty"`
	ActiveReplay          *OtelActiveReplay           `json:"activeReplay,omitempty"`
	RecentPermanentErrors int64                       `json:"recentPermanentErrors"`
	PermanentErrorReasons []OtelPermanentErrorReason  `json:"permanentErrorReasons"`
	RecentBatches         []OtelMetricBatchSummary    `json:"recentBatches"`
	// Logs reports the raw log queue, which produces events and ai_prompts. The fields
	// above report the raw metric queue; State and Reasons cover both.
	Logs *OtelQueueStatus `json:"logs"`
	// SessionSlotBackfill is the one-time ai_session_slots backfill; it is progress, not health.
	SessionSlotBackfill *OtelBackfillStatus `json:"sessionSlotBackfill,omitempty"`
}

const (
	backfillStateRunning  = "running"
	backfillStateFinished = "finished"
)

// OtelBackfillStatus is the progress of a one-time backfill.
type OtelBackfillStatus struct {
	State       string     `json:"state"` // running or finished
	Cursor      time.Time  `json:"cursor"`
	Until       time.Time  `json:"until"`
	StartedAt   time.Time  `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	RowsWritten int64      `json:"rowsWritten"`
}

// OtelQueueStatus is one raw batch queue's backlog and recent quarantines. Log batches
// requeued by a replay are counted under replay_pending and are not part of the backlog.
type OtelQueueStatus struct {
	BatchCounts           map[string]int64            `json:"batchCounts"`
	OldestNonterminal     *OtelOldestNonterminalBatch `json:"oldestNonterminal,omitempty"`
	RecentPermanentErrors int64                       `json:"recentPermanentErrors"`
	PermanentErrorReasons []OtelPermanentErrorReason  `json:"permanentErrorReasons"`
}

type OtelOldestNonterminalBatch struct {
	ReceivedAt time.Time `json:"receivedAt"`
	AgeSeconds int64     `json:"ageSeconds"`
}

type OtelConverterLeaseStatus struct {
	LeaseUntil time.Time `json:"leaseUntil"`
	UpdatedAt  time.Time `json:"updatedAt"`
	AgeSeconds int64     `json:"ageSeconds"`
	// Active is computed server-side because leaseUntil is a server timestamp; comparing
	// it against the browser clock produces false readings under any clock skew larger
	// than converterLeaseDuration.
	Active bool `json:"active"`
}

type OtelPermanentErrorReason struct {
	Code  string `json:"code"`
	Count int64  `json:"count"`
}

// OtelMetricBatchSummary intentionally excludes payload bytes and decoded telemetry.
type OtelMetricBatchSummary struct {
	ID                  uint64     `json:"id"`
	ReceivedAt          time.Time  `json:"receivedAt"`
	Status              string     `json:"status"`
	ResourceCount       int        `json:"resourceCount"`
	DatapointCount      int        `json:"datapointCount"`
	ProcessingErrorCode *string    `json:"processingErrorCode,omitempty"`
	ProcessedAt         *time.Time `json:"processedAt,omitempty"`
}

type ingestionStatusCount struct {
	Status string
	Count  int64
}

type oldestNonterminalBatch struct {
	ReceivedAt *time.Time
}

type permanentErrorReason struct {
	Code  *string
	Count int64
}

// GetOtelIngestionStatus exposes raw-queue health without requiring Prometheus or
// exposing accepted telemetry. Thresholds are versioned by ContractVersion.
func GetOtelIngestionStatus() (*OtelIngestionStatus, errors.Error) {
	now := time.Now().UTC()
	metrics, err := otelQueueStatus(&models.OtelMetricBatch{}, now)
	if err != nil {
		return nil, err
	}
	logs, err := otelQueueStatus(&models.OtelLogBatch{}, now)
	if err != nil {
		return nil, err
	}
	lease, err := otelConverterLeaseStatus(now)
	if err != nil {
		return nil, err
	}
	backfill, err := otelSessionSlotBackfillStatus()
	if err != nil {
		return nil, err
	}
	activeReplay, err := activeOtelReplay(now)
	if err != nil {
		return nil, err
	}
	recentBatches, err := ListOtelMetricBatchSummaries(ingestionStatusRecentBatchLimit)
	if err != nil {
		return nil, err
	}
	state, healthReasons := classifyOtelIngestionHealth(metrics.OldestNonterminal, metrics.RecentPermanentErrors)
	logState, logReasons := classifyOtelIngestionHealth(logs.OldestNonterminal, logs.RecentPermanentErrors)
	state = worseOtelIngestionHealth(state, logState)
	for _, reason := range logReasons {
		healthReasons = append(healthReasons, "log queue: "+reason)
	}
	return &OtelIngestionStatus{
		ContractVersion:       ingestionStatusContractVersion,
		State:                 state,
		Reasons:               healthReasons,
		BatchCounts:           metrics.BatchCounts,
		OldestNonterminal:     metrics.OldestNonterminal,
		ConverterLease:        lease,
		SessionSlotBackfill:   backfill,
		ActiveReplay:          activeReplay,
		RecentPermanentErrors: metrics.RecentPermanentErrors,
		PermanentErrorReasons: metrics.PermanentErrorReasons,
		RecentBatches:         recentBatches,
		Logs:                  logs,
	}, nil
}

// otelQueueStatus reads the backlog and recent quarantines of one raw batch table.
func otelQueueStatus(table dal.Tabler, now time.Time) (*OtelQueueStatus, errors.Error) {
	counts, err := otelBatchCounts(table)
	if err != nil {
		return nil, err
	}
	oldest, err := otelOldestNonterminal(table, now)
	if err != nil {
		return nil, err
	}
	permanentCount, reasons, err := otelRecentPermanentErrors(table, now)
	if err != nil {
		return nil, err
	}
	return &OtelQueueStatus{
		BatchCounts:           counts,
		OldestNonterminal:     oldest,
		RecentPermanentErrors: permanentCount,
		PermanentErrorReasons: reasons,
	}, nil
}

func otelBatchCounts(table dal.Tabler) (map[string]int64, errors.Error) {
	counts := make(map[string]int64, 6)
	for _, status := range []string{
		models.OtelBatchStatusPending,
		models.OtelBatchStatusProcessing,
		models.OtelBatchStatusProcessed,
		models.OtelBatchStatusRetryableError,
		models.OtelBatchStatusPermanentError,
	} {
		counts[status] = 0
	}
	if _, isLogBatch := table.(*models.OtelLogBatch); isLogBatch {
		counts[models.OtelBatchStatusReplayPending] = 0
	}
	rows := make([]ingestionStatusCount, 0)
	if err := db.All(&rows,
		dal.From(table),
		dal.Select("status, COUNT(*) AS count"),
		dal.Groupby("status"),
	); err != nil {
		return nil, errors.Default.Wrap(err, "failed to count Claude Code OTel raw batches")
	}
	for _, row := range rows {
		counts[row.Status] = row.Count
	}
	return counts, nil
}

func otelOldestNonterminal(table dal.Tabler, now time.Time) (*OtelOldestNonterminalBatch, errors.Error) {
	rows := make([]oldestNonterminalBatch, 0, 1)
	if err := db.All(&rows,
		dal.From(table),
		dal.Select("MIN(received_at) AS received_at"),
		dal.Where("status IN ?", nonterminalBatchStatuses),
	); err != nil {
		return nil, errors.Default.Wrap(err, "failed to find oldest Claude Code OTel raw batch")
	}
	if len(rows) == 0 || rows[0].ReceivedAt == nil {
		return nil, nil
	}
	row := rows[0]
	return &OtelOldestNonterminalBatch{
		ReceivedAt: *row.ReceivedAt,
		AgeSeconds: int64(maxDuration(now.Sub(*row.ReceivedAt), 0).Seconds()),
	}, nil
}

func otelConverterLeaseStatus(now time.Time) (*OtelConverterLeaseStatus, errors.Error) {
	lease := &models.OtelConverterLease{}
	if err := db.First(lease, dal.Where("name = ?", converterLeaseName)); err != nil {
		if db.IsErrorNotFound(err) {
			return nil, nil
		}
		return nil, errors.Default.Wrap(err, "failed to read Claude Code OTel converter lease")
	}
	return &OtelConverterLeaseStatus{
		LeaseUntil: lease.LeaseUntil,
		UpdatedAt:  lease.UpdatedAt,
		AgeSeconds: int64(maxDuration(now.Sub(lease.UpdatedAt), 0).Seconds()),
		Active:     lease.LeaseUntil.After(now),
	}, nil
}

func otelSessionSlotBackfillStatus() (*OtelBackfillStatus, errors.Error) {
	state := &models.OtelBackfillState{}
	if err := db.First(state, dal.Where("name = ?", sessionSlotBackfillName)); err != nil {
		if db.IsErrorNotFound(err) {
			return nil, nil
		}
		return nil, errors.Default.Wrap(err, "failed to read Claude Code OTel session slot backfill state")
	}
	status := &OtelBackfillStatus{
		State:       backfillStateRunning,
		Cursor:      state.CursorAt,
		Until:       state.UntilAt,
		StartedAt:   state.StartedAt,
		FinishedAt:  state.FinishedAt,
		RowsWritten: state.RowsWritten,
	}
	if state.FinishedAt != nil {
		status.State = backfillStateFinished
	}
	return status, nil
}

func otelRecentPermanentErrors(table dal.Tabler, now time.Time) (int64, []OtelPermanentErrorReason, errors.Error) {
	// COALESCE covers permanent_error rows quarantined before recordFailure started setting
	// processed_at on write; those rows have NULL, and processed_at >= ? alone is never true
	// for NULL, which would silently zero out this count for pre-existing rows.
	where := dal.Where("status = ? AND COALESCE(processed_at, received_at) >= ?", models.OtelBatchStatusPermanentError, now.Add(-permanentErrorWindow))
	count, err := db.Count(dal.From(table), where)
	if err != nil {
		return 0, nil, errors.Default.Wrap(err, "failed to count recent Claude Code OTel permanent errors")
	}
	rows := make([]permanentErrorReason, 0)
	if err := db.All(&rows,
		dal.From(table),
		dal.Select("processing_error_code AS code, COUNT(*) AS count"),
		where,
		dal.Groupby("processing_error_code"),
		dal.Orderby("count DESC, processing_error_code ASC"),
	); err != nil {
		return 0, nil, errors.Default.Wrap(err, "failed to group Claude Code OTel permanent errors")
	}
	reasons := make([]OtelPermanentErrorReason, 0, len(rows))
	for _, row := range rows {
		code := "unknown"
		if row.Code != nil && *row.Code != "" {
			code = *row.Code
		}
		reasons = append(reasons, OtelPermanentErrorReason{Code: code, Count: row.Count})
	}
	return count, reasons, nil
}

func ListOtelMetricBatchSummaries(limit int) ([]OtelMetricBatchSummary, errors.Error) {
	if limit <= 0 || limit > ingestionStatusRecentBatchLimit {
		limit = ingestionStatusRecentBatchLimit
	}
	batches := make([]OtelMetricBatchSummary, 0, limit)
	if err := db.All(&batches,
		dal.From(&models.OtelMetricBatch{}),
		dal.Select("id, received_at, status, resource_count, datapoint_count, processing_error_code, processed_at"),
		dal.Orderby("received_at DESC, id DESC"),
		dal.Limit(limit),
	); err != nil {
		return nil, errors.Default.Wrap(err, "failed to list Claude Code OTel raw batches")
	}
	return batches, nil
}

// DecodeOtelMetricBatchPayload renders one explicitly requested stored protobuf. It is
// deliberately separate from status/list calls so normal operational polling cannot
// fetch telemetry content.
func DecodeOtelMetricBatchPayload(id uint64) ([]byte, errors.Error) {
	batch := &models.OtelMetricBatch{}
	if err := db.First(batch, dal.Select("id, payload_proto, payload_schema_version"), dal.Where("id = ?", id)); err != nil {
		if db.IsErrorNotFound(err) {
			return nil, errors.NotFound.New("Claude Code OTel raw batch not found")
		}
		return nil, errors.Default.Wrap(err, "failed to read Claude Code OTel raw batch")
	}
	return decodeOtelMetricBatchPayload(batch)
}

func decodeOtelMetricBatchPayload(batch *models.OtelMetricBatch) ([]byte, errors.Error) {
	request, decodeErr := decodeOtelMetricBatchRequest(batch)
	if decodeErr != nil {
		return nil, decodeErr
	}
	payload, marshalErr := protojson.MarshalOptions{UseProtoNames: true}.Marshal(request)
	if marshalErr != nil {
		return nil, errors.Default.Wrap(marshalErr, "failed to decode Claude Code OTel payload")
	}
	if len(payload) > maxDecodedPayloadBytes {
		return nil, errors.HttpStatus(http.StatusRequestEntityTooLarge).New("decoded Claude Code OTel payload is too large")
	}
	return payload, nil
}

// decodableSchemaVersions lists every payload_schema_version this build can still decode.
// Raw batches are retained for 90 days and remain replayable for that whole window, so a
// version bump must add the new version here while keeping the previous one decodable for
// at least 90 more days rather than replacing it outright. Keyed by literal, not by
// otelPayloadSchemaVersion: keying it off the constant would make a version bump silently
// drop the previous version from this set in the same diff, with no compiler error and
// nothing for a reviewer to catch.
var decodableSchemaVersions = map[int]struct{}{
	1: {},
}

// decodeOtelMetricBatchRequest is the schema-aware boundary for every stored OTLP payload
// consumer. Raw bytes remain authoritative; rendering and replay must agree on what they can
// safely interpret.
func decodeOtelMetricBatchRequest(batch *models.OtelMetricBatch) (*collectormetrics.ExportMetricsServiceRequest, errors.Error) {
	if batch == nil {
		return nil, errors.BadInput.New("Claude Code OTel raw batch is required")
	}
	if _, decodable := decodableSchemaVersions[batch.PayloadSchemaVersion]; !decodable {
		return nil, errors.BadInput.New(fmt.Sprintf("unsupported Claude Code OTel payload schema version %d", batch.PayloadSchemaVersion))
	}
	request := &collectormetrics.ExportMetricsServiceRequest{}
	if err := proto.Unmarshal(batch.PayloadProto, request); err != nil {
		return nil, errors.BadInput.New("stored Claude Code OTel payload is invalid")
	}
	return request, nil
}

func classifyOtelIngestionHealth(oldest *OtelOldestNonterminalBatch, permanentErrors int64) (string, []string) {
	state := ingestionHealthHealthy
	reasons := make([]string, 0, 2)
	if oldest != nil {
		switch {
		case oldest.AgeSeconds >= int64(healthUnhealthyBacklogAge.Seconds()):
			state = ingestionHealthUnhealthy
			reasons = append(reasons, "raw backlog is older than 30 minutes")
		case oldest.AgeSeconds >= int64(healthDegradedBacklogAge.Seconds()):
			state = ingestionHealthDegraded
			reasons = append(reasons, "raw backlog is older than 5 minutes")
		}
	}
	if permanentErrors >= healthUnhealthyPermanentErrors {
		state = ingestionHealthUnhealthy
		reasons = append(reasons, "five or more permanent errors occurred in the last 24 hours")
	} else if permanentErrors > 0 {
		if state == ingestionHealthHealthy {
			state = ingestionHealthDegraded
		}
		reasons = append(reasons, "permanent errors occurred in the last 24 hours")
	}
	return state, reasons
}

// otelIngestionHealthRank orders health states from best to worst.
var otelIngestionHealthRank = map[string]int{
	ingestionHealthHealthy:   0,
	ingestionHealthDegraded:  1,
	ingestionHealthUnhealthy: 2,
}

func worseOtelIngestionHealth(left, right string) string {
	if otelIngestionHealthRank[right] > otelIngestionHealthRank[left] {
		return right
	}
	return left
}

func maxDuration(value, minimum time.Duration) time.Duration {
	if value < minimum {
		return minimum
	}
	return value
}
