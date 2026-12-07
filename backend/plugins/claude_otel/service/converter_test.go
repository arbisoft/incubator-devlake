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
	stdErrors "errors"
	"fmt"
	"math/big"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/apache/incubator-devlake/core/dal"
	devlakeerrors "github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	dalmocks "github.com/apache/incubator-devlake/mocks/core/dal"
	"github.com/apache/incubator-devlake/plugins/claude_otel/models"
	"github.com/stretchr/testify/mock"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonv1 "go.opentelemetry.io/proto/otlp/common/v1"
	metricsv1 "go.opentelemetry.io/proto/otlp/metrics/v1"
	resourcev1 "go.opentelemetry.io/proto/otlp/resource/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const testOrganizationID = "0d0e7a3b-52f1-4c7e-9a51-3f6f2f7c1b9e"

func TestPrepareUpdatesUsesTypedIdentityAndSeparateFactGrains(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: observedAt.Add(-time.Hour)}}})

	prepared, err := newRawConverter(database, nil).prepareUpdates(newConverterRequest(observedAt, testOrganizationID))
	if err != nil {
		t.Fatalf("prepareUpdates() error = %v", err)
	}
	updates := make(map[hourlyFact]factUpdate)
	for _, update := range prepared.updates {
		if update.identity.key != "acct:user_012pKEfgvvBR2CYw6KjnyAW2" || update.hour != observedAt.Truncate(time.Hour) {
			t.Fatalf("update identity/hour = %q/%s", update.identity.key, update.hour)
		}
		updates[update.fact] = update
	}
	if len(prepared.updates) != 3 || len(updates) != 3 {
		t.Fatalf("prepareUpdates() updates = %#v, want one update per fact grain", prepared.updates)
	}
	if model := updates[hourlyModelUsageFact]; model.model != "claude-sonnet-4-20250514" || model.query != "main" || model.column != "input_tokens" {
		t.Fatalf("model update = %#v", model)
	}
	if tool := updates[hourlyToolUsageFact]; tool.tool != "Edit" || tool.language != "go" || tool.column != "accepted_count" {
		t.Fatalf("tool update = %#v", tool)
	}
}

func TestClassifyConversionErrorUnwrapsPermanentErrors(t *testing.T) {
	err := fmt.Errorf("context: %w", permanentConversionError(errorInvalidOrganization, "invalid stored organization"))
	code, permanent, _ := classifyConversionError(err)
	if code != errorInvalidOrganization || !permanent {
		t.Fatalf("classifyConversionError() = %q, %t; want %q, true", code, permanent, errorInvalidOrganization)
	}
}

func TestCheckOrganizationBindingRejectsInvalidStoredOrganization(t *testing.T) {
	invalidOrganization := "not-a-uuid"
	preparer := &batchPreparer{pendingBindings: make(map[uint64]string)}
	err := preparer.checkOrganizationBinding(
		&models.OtelConnection{OrganizationId: &invalidOrganization},
		testOrganizationID,
		make(map[uint64]string),
	)
	code, permanent, _ := classifyConversionError(err)
	if code != errorInvalidOrganization || !permanent {
		t.Fatalf("checkOrganizationBinding() = %v; want permanent invalid organization", err)
	}
}

func TestDailyTargetsRetainFallbackIdentityWithoutAccountID(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	targets := dailyTargets([]factUpdate{{
		organizationID: testOrganizationID,
		identity:       developerIdentity{key: "email:developer@example.com"},
		hour:           observedAt,
	}})
	if len(targets) != 1 || targets[0].userAccountID != nil || targets[0].userKey != "email:developer@example.com" {
		t.Fatalf("dailyTargets() = %#v; want fallback target with nil account ID", targets)
	}
}

func TestAddDecimalRejectsInvalidPersistedValue(t *testing.T) {
	if _, err := addDecimal("not-a-number", "1.00000000", 8); err == nil {
		t.Fatal("addDecimal() error = nil; want invalid persisted decimal error")
	}
}

func TestRunRetentionBacksOffAfterFailure(t *testing.T) {
	database := dalmocks.NewDal(t)
	converter := newRawConverter(database, nil)
	now := time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)
	converter.now = func() time.Time { return now }
	// The retention lookup plucks ids with From, Where, Orderby and Limit clauses.
	database.On("Pluck", "id", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(devlakeerrors.Default.New("retention lookup failed")).Once()

	if err := converter.runRetention(); err == nil {
		t.Fatal("runRetention() error = nil; want lookup failure")
	}
	if !converter.nextRetentionAt.Equal(now.Add(retentionInterval)) {
		t.Fatalf("nextRetentionAt = %s; want %s", converter.nextRetentionAt, now.Add(retentionInterval))
	}
	if err := converter.runRetention(); err != nil {
		t.Fatalf("runRetention() during backoff = %v; want nil", err)
	}
}

func TestRecordPermanentFailureMarksTerminalTime(t *testing.T) {
	database := dalmocks.NewDal(t)
	converter := newRawConverter(database, nil)
	now := time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)
	converter.now = func() time.Time { return now }
	database.EXPECT().UpdateColumns(mock.Anything, mock.Anything, mock.Anything).Run(
		func(_ interface{}, sets []dal.DalSet, _ ...dal.Clause) {
			for _, set := range sets {
				if set.ColumnName != "processed_at" {
					continue
				}
				if actual, ok := set.Value.(time.Time); ok && actual.Equal(now) {
					return
				}
			}
			t.Fatalf("recordBatchFailure() did not record terminal processed_at: %#v", sets)
		},
	).Return(nil).Once()

	err := converter.recordBatchFailure(&batchLease{table: &models.OtelMetricBatch{}, id: 12, attempts: 1, owner: "worker"}, permanentConversionError(errorInvalidPayload, "invalid payload"))
	if err != nil {
		t.Fatalf("recordBatchFailure() error = %v", err)
	}
}

func TestPrepareUpdatesRejectsMalformedSupportedMetric(t *testing.T) {
	observedAt := time.Now().UTC()
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{CreatedAt: observedAt.Add(-time.Hour)}}})
	request := newConverterRequest(observedAt, testOrganizationID)
	metric := request.ResourceMetrics[0].ScopeMetrics[0].Metrics[1]
	metric.GetSum().DataPoints[0].Attributes = []*commonv1.KeyValue{
		stringAttribute(devlakeTeamAttribute, "platform"),
		stringAttribute("user.account_id", "user_012pKEfgvvBR2CYw6KjnyAW2"),
		stringAttribute(organizationIDAttribute, testOrganizationID),
		stringAttribute("type", "input"),
	}

	_, err := newRawConverter(database, nil).prepareUpdates(request)
	if conversionErr, ok := err.(*conversionError); !ok || !conversionErr.permanent || conversionErr.code != errorInvalidDimension {
		t.Fatalf("prepareUpdates() error = %v, want whole-batch permanent invalid_dimension", err)
	}
}

func TestPrepareUpdatesReadsAttributionDimensions(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: observedAt.Add(-time.Hour)}}})
	longSkill := strings.Repeat("s", 70)
	request := newConverterRequest(observedAt, testOrganizationID)
	metrics := request.ResourceMetrics[0].ScopeMetrics[0].Metrics
	appendAttributes := func(metric *metricsv1.Metric, attributes ...*commonv1.KeyValue) {
		point := metric.GetSum().DataPoints[0]
		point.Attributes = append(point.Attributes, attributes...)
	}
	appendAttributes(metrics[1], stringAttribute("effort", "high"), stringAttribute("agent.name", "general-purpose"), stringAttribute("skill.name", longSkill))
	appendAttributes(metrics[2], stringAttribute("source", "config"))
	appendAttributes(metrics[0], stringAttribute("effort", "high"))

	prepared, err := newRawConverter(database, nil).prepareUpdates(request)
	if err != nil {
		t.Fatalf("prepareUpdates() error = %v", err)
	}
	byMetric := func(updates []factUpdate, metric string) factUpdate {
		for _, update := range updates {
			if update.metric == metric {
				return update
			}
		}
		t.Fatalf("no update for metric %s", metric)
		return factUpdate{}
	}
	token := byMetric(prepared.updates, metricTokenUsage)
	if token.effort != "high" || token.agent != "general-purpose" || token.skill != longSkill[:64] {
		t.Fatalf("token effort/agent/skill = %q/%q/%q, want high/general-purpose/%q", token.effort, token.agent, token.skill, longSkill[:64])
	}
	decision := byMetric(prepared.updates, metricToolDecision)
	if decision.decisionSource != "config" || decision.effort != "" || decision.agent != "" || decision.skill != "" {
		t.Fatalf("decision source/effort/agent/skill = %q/%q/%q/%q, want config and empty others", decision.decisionSource, decision.effort, decision.agent, decision.skill)
	}
	activity := byMetric(prepared.updates, metricSessionCount)
	if activity.effort != "" || activity.agent != "" || activity.skill != "" || activity.decisionSource != "" {
		t.Fatalf("activity attribution = %q/%q/%q/%q, want all empty", activity.effort, activity.agent, activity.skill, activity.decisionSource)
	}

	untouched, err := newRawConverter(database, nil).prepareUpdates(newConverterRequest(observedAt, testOrganizationID))
	if err != nil {
		t.Fatalf("prepareUpdates() error = %v", err)
	}
	if token := byMetric(untouched.updates, metricTokenUsage); token.effort != "" {
		t.Fatalf("token effort = %q, want empty when the attribute is absent", token.effort)
	}
}

func TestPrepareUpdatesRecordsSessionStarts(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: observedAt.Add(-time.Hour)}}})
	sessionUUID := "5d0c2a4e-6f1b-4c3a-9e7d-2b8f1a6c4e90"
	testCases := []struct {
		name          string
		sessionID     string
		startType     string
		wantSessionID string
	}{
		{name: "session with resume start", sessionID: sessionUUID, startType: "resume", wantSessionID: sessionUUID},
		{name: "missing session id", startType: "fresh"},
		{name: "overlong session id is dropped", sessionID: strings.Repeat("a", eventIDColumnLength+1), startType: "fresh"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			request := newConverterRequest(observedAt, testOrganizationID)
			metrics := request.ResourceMetrics[0].ScopeMetrics[0].Metrics
			point := metrics[0].GetSum().DataPoints[0]
			point.Attributes = append(point.Attributes, stringAttribute("start_type", testCase.startType))
			if testCase.sessionID != "" {
				point.Attributes = append(point.Attributes, stringAttribute("session.id", testCase.sessionID))
			}
			prepared, err := newRawConverter(database, nil).prepareUpdates(request)
			if err != nil {
				t.Fatalf("prepareUpdates() error = %v", err)
			}
			byMetric := func(metric string) factUpdate {
				for _, update := range prepared.updates {
					if update.metric == metric {
						return update
					}
				}
				t.Fatalf("no update for metric %s", metric)
				return factUpdate{}
			}
			session := byMetric(metricSessionCount)
			if session.metric != metricSessionCount || session.sessionID != testCase.wantSessionID || session.startType != testCase.startType {
				t.Fatalf("session update = %s/%q/%q, want %s/%q/%q", session.metric, session.sessionID, session.startType, metricSessionCount, testCase.wantSessionID, testCase.startType)
			}
			facts := pointFacts(session)
			if len(facts) != 2 || facts[1].fact != hourlySessionStartFact || facts[1].column != "start_count" {
				t.Fatalf("pointFacts(session) = %d facts, want the activity fact then a start_count session start", len(facts))
			}
			if token := pointFacts(byMetric(metricTokenUsage)); len(token) != 1 {
				t.Fatalf("pointFacts(token) = %d facts, want 1", len(token))
			}
		})
	}
}

func TestPrepareUpdatesSkipsOnlyResourceGroupsWithAttributionFailures(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: observedAt.Add(-time.Hour)}}})
	request := newConverterRequest(observedAt, testOrganizationID)
	unknownTeam := proto.Clone(request.ResourceMetrics[0]).(*metricsv1.ResourceMetrics)
	for _, metric := range unknownTeam.ScopeMetrics[0].Metrics {
		for _, point := range metric.GetSum().DataPoints {
			point.Attributes[0] = stringAttribute(devlakeTeamAttribute, "deleted-team")
		}
	}
	request.ResourceMetrics = append([]*metricsv1.ResourceMetrics{unknownTeam}, request.ResourceMetrics...)

	prepared, err := newRawConverter(database, nil).prepareUpdates(request)
	if err != nil {
		t.Fatalf("prepareUpdates() error = %v", err)
	}
	if len(prepared.updates) != 3 || prepared.skipped[skippedResource] != 1 {
		t.Fatalf("prepareUpdates() updates=%d skipped=%d, want 3 valid updates and 1 skipped resource", len(prepared.updates), prepared.skipped[skippedResource])
	}
	for _, update := range prepared.updates {
		if update.connection.TeamSlug != "platform" {
			t.Fatalf("update team = %q, want only the valid resource", update.connection.TeamSlug)
		}
	}
	if code := prepared.diagnosticCode(); code == nil || *code != string(diagnosticResourcesSkipped) || prepared.diagnostic() == nil {
		t.Fatalf("diagnostic = %v/%v, want bounded resources_skipped diagnostic", code, prepared.diagnostic())
	}
}

func TestPrepareUpdatesSkipsUntrustedProjectAttributionWithoutDroppingOtherResources(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: observedAt.Add(-time.Hour)}}})
	request := newConverterRequest(observedAt, testOrganizationID)
	invalidResource := proto.Clone(request.ResourceMetrics[0]).(*metricsv1.ResourceMetrics)
	invalidResource.ScopeMetrics[0].Metrics[0].GetSum().DataPoints[0].Attributes = append(
		invalidResource.ScopeMetrics[0].Metrics[0].GetSum().DataPoints[0].Attributes,
		stringAttribute(devlakeProjectAttribute, "spoofed-project"),
	)
	request.ResourceMetrics = append([]*metricsv1.ResourceMetrics{invalidResource}, request.ResourceMetrics...)

	prepared, err := newRawConverter(database, nil).prepareUpdates(request)
	if err != nil {
		t.Fatalf("prepareUpdates() error = %v", err)
	}
	if len(prepared.updates) != 3 || prepared.skipped[skippedResource] != 1 {
		t.Fatalf("prepareUpdates() updates=%d skipped=%d, want 3 valid updates and 1 skipped resource", len(prepared.updates), prepared.skipped[skippedResource])
	}
}

func TestMetricSeriesHashIncludesInstrumentationScope(t *testing.T) {
	point := &metricsv1.NumberDataPoint{StartTimeUnixNano: 1, Attributes: []*commonv1.KeyValue{stringAttribute("model", "claude-sonnet")}}
	metric := &metricsv1.Metric{Name: metricTokenUsage}
	resourceAttributes := []*commonv1.KeyValue{stringAttribute("service.name", "claude-code")}
	first := metricSeriesHash(1, &commonv1.InstrumentationScope{Name: "claude-code", Version: "1"}, metric, resourceAttributes, point)
	second := metricSeriesHash(1, &commonv1.InstrumentationScope{Name: "claude-code", Version: "2"}, metric, resourceAttributes, point)
	if string(first) == string(second) {
		t.Fatal("metricSeriesHash() merged distinct instrumentation scopes")
	}
}

func TestMetricFactRepository(t *testing.T) {
	attrs := func(value string) []*commonv1.KeyValue {
		if value == "" {
			return nil
		}
		return []*commonv1.KeyValue{stringAttribute(repositoryURLAttribute, value)}
	}
	tests := []struct {
		name, point, resource, want string
	}{
		{"point attribute wins over resource", "https://github.com/org/alpha", "https://github.com/org/beta", "https://github.com/org/alpha"},
		{"resource used when the point has none", "", "https://github.com/org/beta", "https://github.com/org/beta"},
		{"missing", "", "", ""},
		{"non-URL value", "not a repository", "", ""},
		{"URL too long to store", "https://github.com/org/" + strings.Repeat("a", 256-len("https://github.com/org/")), "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := metricRepositoryURL(attrs(tt.point), attrs(tt.resource)); got != tt.want {
				t.Fatalf("metricRepositoryURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRepositoryKey(t *testing.T) {
	empty, alpha := repositoryKey(""), repositoryKey("https://github.com/org/alpha")
	if len(empty) != 16 || len(alpha) != 16 {
		t.Fatalf("repositoryKey() lengths = %d, %d, want 16", len(empty), len(alpha))
	}
	if string(empty) == string(alpha) {
		t.Fatal("repositoryKey() gave the same key for '' and a URL")
	}
	if string(alpha) != string(repositoryKey("https://github.com/org/alpha")) {
		t.Fatal("repositoryKey() is not stable for one URL")
	}
	if want := "d41d8cd98f00b204e9800998ecf8427e"; fmt.Sprintf("%x", empty) != want {
		t.Fatalf("repositoryKey(\"\") = %x, want %s", empty, want)
	}
}

func TestMetricSeriesHashIgnoresRepositoryAttributes(t *testing.T) {
	scope := &commonv1.InstrumentationScope{Name: "claude-code", Version: "1"}
	metric := &metricsv1.Metric{Name: metricTokenUsage}
	hash := func(repositoryURL, repositoryName, terminal string) []byte {
		point := &metricsv1.NumberDataPoint{StartTimeUnixNano: 1, Attributes: []*commonv1.KeyValue{
			stringAttribute("model", "claude-sonnet"),
			stringAttribute("terminal.type", terminal),
			stringAttribute(repositoryURLAttribute, repositoryURL),
			stringAttribute("vcs.repository.name", repositoryName),
		}}
		resourceAttributes := []*commonv1.KeyValue{
			stringAttribute("service.name", "claude-code"),
			stringAttribute(repositoryURLAttribute, repositoryURL),
		}
		return metricSeriesHash(1, scope, metric, resourceAttributes, point)
	}
	first := hash("https://github.com/org/repo", "repo", "vscode")
	if string(first) != string(hash("git@github.com:org/repo.git", "Repo", "vscode")) {
		t.Fatal("metricSeriesHash() re-keyed a series when only vcs.* attributes changed")
	}
	if string(first) == string(hash("https://github.com/org/repo", "repo", "iTerm.app")) {
		t.Fatal("metricSeriesHash() merged counters with different terminal.type")
	}
}

func TestReplayRejectsCumulativeTelemetryWithoutMutatingDay(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	request := newConverterRequest(observedAt, testOrganizationID)
	metrics := request.ResourceMetrics[0].ScopeMetrics[0].Metrics
	metrics[len(metrics)-1].GetSum().AggregationTemporality = metricsv1.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE
	payload, err := proto.Marshal(request)
	if err != nil {
		t.Fatalf("proto.Marshal() error = %v", err)
	}
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: observedAt.Add(-time.Hour)}}})
	converter := newRawConverter(database, nil)
	existing := &hourlyAggregate{value: big.NewRat(99, 1)}
	aggregates := map[string]*hourlyAggregate{"existing": existing}
	processed, skippedErr, replayErr := converter.replayBatch(
		&models.OtelMetricBatch{PayloadProto: payload, PayloadSchemaVersion: otelPayloadSchemaVersion, Status: models.OtelBatchStatusProcessed},
		observedAt.Truncate(24*time.Hour),
		observedAt.Truncate(24*time.Hour).Add(24*time.Hour),
		aggregates,
	)
	if processed || skippedErr != nil || replayErr == nil {
		t.Fatalf("replayBatch() = %t, %v, %v; want cumulative replay abort", processed, skippedErr, replayErr)
	}
	if len(aggregates) != 1 || aggregates["existing"] != existing || existing.value.RatString() != "99" {
		t.Fatalf("replayBatch() mutated aggregates before rejecting cumulative telemetry: %#v", aggregates)
	}
}

func TestReplayBatchAbortsForUnreadableProcessedPayload(t *testing.T) {
	processed, skippedErr, replayErr := newRawConverter(nil, nil).replayBatch(
		&models.OtelMetricBatch{Model: common.Model{ID: 42}, PayloadProto: []byte("not protobuf"), PayloadSchemaVersion: otelPayloadSchemaVersion, Status: models.OtelBatchStatusProcessed},
		time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC),
		make(map[string]*hourlyAggregate),
	)
	if processed || skippedErr != nil || replayErr == nil {
		t.Fatalf("replayBatch() = %t, %v, %v; want processed decode abort", processed, skippedErr, replayErr)
	}
	code, permanent, _ := classifyConversionError(replayErr)
	if code != errorInvalidPayload || !permanent {
		t.Fatalf("decode abort = %s permanent=%t; want %s permanent", code, permanent, errorInvalidPayload)
	}

	t.Run("unsupported schema", func(t *testing.T) {
		existing := &hourlyAggregate{value: big.NewRat(99, 1)}
		aggregates := map[string]*hourlyAggregate{"existing": existing}
		processed, skippedErr, replayErr := newRawConverter(nil, nil).replayBatch(
			&models.OtelMetricBatch{Model: common.Model{ID: 43}, PayloadProto: []byte("validity is irrelevant before schema validation"), PayloadSchemaVersion: otelPayloadSchemaVersion + 1, Status: models.OtelBatchStatusProcessed},
			time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC),
			aggregates,
		)
		if processed || skippedErr != nil || replayErr == nil {
			t.Fatalf("replayBatch() = %t, %v, %v; want unsupported-schema abort", processed, skippedErr, replayErr)
		}
		if len(aggregates) != 1 || aggregates["existing"] != existing || existing.value.RatString() != "99" {
			t.Fatalf("replayBatch() mutated aggregates before rejecting unsupported schema: %#v", aggregates)
		}
	})
}

func TestReplayBatchSkipsUnreadablePermanentErrorPayload(t *testing.T) {
	processed, skippedErr, replayErr := newRawConverter(nil, nil).replayBatch(
		&models.OtelMetricBatch{Model: common.Model{ID: 42}, PayloadProto: []byte("not protobuf"), PayloadSchemaVersion: otelPayloadSchemaVersion, Status: models.OtelBatchStatusPermanentError},
		time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC),
		make(map[string]*hourlyAggregate),
	)
	if processed || skippedErr == nil || replayErr != nil {
		t.Fatalf("replayBatch() = %t, %v, %v; want permanently quarantined decode skip", processed, skippedErr, replayErr)
	}
	diagnostics := replayDiagnostics{}
	diagnostics.add(42, skippedErr)
	message := diagnostics.message()
	if message == nil ||
		!strings.Contains(*message, "batch=42 code=invalid_payload reason=stored payload could not be decoded detail=") ||
		strings.Contains(*message, "not protobuf") {
		t.Fatalf("replay diagnostic = %v; want bounded safe batch/code/reason/detail with no payload content", message)
	}
}

func TestTruncateBoundsDiagnosticDetail(t *testing.T) {
	if got := truncate("short", 120); got != "short" {
		t.Fatalf("truncate() = %q, want unchanged string under the limit", got)
	}
	long := strings.Repeat("x", 200)
	if got := truncate(long, replayDiagnosticDetailLimit); len([]rune(got)) != replayDiagnosticDetailLimit {
		t.Fatalf("truncate() length = %d, want %d", len([]rune(got)), replayDiagnosticDetailLimit)
	}
}

func TestReplayBatchAbortsOnRetryablePreparationFailure(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	request := newConverterRequest(observedAt, testOrganizationID)
	payload, err := proto.Marshal(request)
	if err != nil {
		t.Fatalf("proto.Marshal() error = %v", err)
	}
	database := dalmocks.NewDal(t)
	database.EXPECT().All(mock.AnythingOfType("*[]*models.OtelConnection"), mock.Anything).Return(devlakeerrors.Default.New("database unavailable"))

	processed, skippedErr, replayErr := newRawConverter(database, nil).replayBatch(
		&models.OtelMetricBatch{PayloadProto: payload, PayloadSchemaVersion: otelPayloadSchemaVersion, Status: models.OtelBatchStatusProcessed},
		observedAt.Truncate(24*time.Hour),
		observedAt.Truncate(24*time.Hour).Add(24*time.Hour),
		make(map[string]*hourlyAggregate),
	)
	if processed || skippedErr != nil || replayErr == nil {
		t.Fatalf("replayBatch() = %t, %v, %v; want retryable preparation abort", processed, skippedErr, replayErr)
	}
	_, permanent, _ := classifyConversionError(replayErr)
	if permanent {
		t.Fatalf("replay preparation error = %v; want retryable", replayErr)
	}
}

func TestReplayRejectsCurrentUTCDate(t *testing.T) {
	now := time.Date(2026, 9, 15, 10, 0, 0, 0, time.UTC)
	converter := newRawConverter(nil, nil)
	converter.now = func() time.Time { return now }
	request := &models.OtelReplayRequest{
		RangeStart: now.Truncate(24 * time.Hour),
		RangeEnd:   now.Truncate(24 * time.Hour).Add(24 * time.Hour),
	}
	if err := converter.validateReplayRange(request); err == nil {
		t.Fatal("validateReplayRange() error = nil, want current UTC day rejection")
	}
}

func TestReplayDeltaBatchesRebuildStableHourlyAggregates(t *testing.T) {
	firstObservedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	secondObservedAt := firstObservedAt.Add(time.Hour)
	first := newConverterRequest(firstObservedAt, testOrganizationID)
	second := newConverterRequest(secondObservedAt, testOrganizationID)
	second.ResourceMetrics[0].ScopeMetrics[0].Metrics[1].GetSum().DataPoints[0].Value = &metricsv1.NumberDataPoint_AsInt{AsInt: 20}

	marshalBatch := func(request *collectormetrics.ExportMetricsServiceRequest) *models.OtelMetricBatch {
		payload, err := proto.Marshal(request)
		if err != nil {
			t.Fatalf("proto.Marshal() error = %v", err)
		}
		return &models.OtelMetricBatch{PayloadProto: payload, PayloadSchemaVersion: otelPayloadSchemaVersion, Status: models.OtelBatchStatusProcessed}
	}
	batches := []*models.OtelMetricBatch{marshalBatch(first), marshalBatch(second)}
	rebuild := func() map[string]*hourlyAggregate {
		aggregates := make(map[string]*hourlyAggregate)
		database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: firstObservedAt.Add(-time.Hour)}}})
		converter := newRawConverter(database, nil)
		for _, batch := range batches {
			processed, skippedErr, err := converter.replayBatch(batch, firstObservedAt.Truncate(24*time.Hour), firstObservedAt.Truncate(24*time.Hour).Add(24*time.Hour), aggregates)
			if err != nil || skippedErr != nil || !processed {
				t.Fatalf("replayBatch() = %t, %v, %v", processed, skippedErr, err)
			}
		}
		return aggregates
	}

	firstRebuild := rebuild()
	secondRebuild := rebuild()
	for _, rebuild := range []map[string]*hourlyAggregate{firstRebuild, secondRebuild} {
		var total big.Rat
		for _, aggregate := range rebuild {
			if aggregate.update.fact == hourlyModelUsageFact && aggregate.update.column == "input_tokens" {
				total.Add(&total, aggregate.value)
			}
		}
		if total.RatString() != "30" {
			t.Fatalf("replayed input token total = %s, want 30", total.RatString())
		}
	}
}

func TestReplayKeepsRowsThatDifferOnlyByAttribution(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	const (
		modelUsage = "model usage"
		toolUsage  = "tool usage"
		sessions   = "session count"
	)
	testCases := []struct {
		name      string
		target    string
		attribute string
		values    [2]string
	}{
		{name: "effort", target: modelUsage, attribute: "effort", values: [2]string{"high", "low"}},
		{name: "agent name", target: modelUsage, attribute: "agent.name", values: [2]string{"planner", "reviewer"}},
		{name: "skill name", target: modelUsage, attribute: "skill.name", values: [2]string{"commit", "deploy"}},
		{name: "decision source", target: toolUsage, attribute: "source", values: [2]string{"config", "user_temporary"}},
		{name: "session id", target: sessions, attribute: "session.id", values: [2]string{"sess-1", "sess-2"}},
		{name: "start type", target: sessions, attribute: "start_type", values: [2]string{"fresh", "resume"}},
	}
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: observedAt.Add(-time.Hour)}}})
	dayStart := observedAt.Truncate(24 * time.Hour)
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			aggregates := make(map[string]*hourlyAggregate)
			for _, value := range testCase.values {
				request := newConverterRequest(observedAt, testOrganizationID)
				metrics := request.ResourceMetrics[0].ScopeMetrics[0].Metrics
				var point *metricsv1.NumberDataPoint
				switch testCase.target {
				case modelUsage:
					point = metrics[1].GetSum().DataPoints[0]
				case toolUsage:
					point = metrics[2].GetSum().DataPoints[0]
				default:
					point = metrics[0].GetSum().DataPoints[0]
				}
				point.Attributes = append(point.Attributes, stringAttribute(testCase.attribute, value))
				payload, err := proto.Marshal(request)
				if err != nil {
					t.Fatalf("proto.Marshal() error = %v", err)
				}
				batch := &models.OtelMetricBatch{PayloadProto: payload, PayloadSchemaVersion: otelPayloadSchemaVersion, Status: models.OtelBatchStatusProcessed}
				processed, skippedErr, err := newRawConverter(database, nil).replayBatch(batch, dayStart, dayStart.Add(24*time.Hour), aggregates)
				if err != nil || skippedErr != nil || !processed {
					t.Fatalf("replayBatch() = %t, %v, %v", processed, skippedErr, err)
				}
			}

			got := make(map[string]string)
			for _, aggregate := range aggregates {
				update := aggregate.update
				switch {
				case testCase.target == modelUsage && update.fact == hourlyModelUsageFact && update.column == "input_tokens":
					got[update.effort+"/"+update.agent+"/"+update.skill] = aggregate.value.RatString()
				case testCase.target == toolUsage && update.fact == hourlyToolUsageFact && update.column == "accepted_count":
					got[update.decisionSource] = aggregate.value.RatString()
				case testCase.target == sessions && update.fact == hourlySessionStartFact && update.column == "start_count":
					got[update.sessionID+"/"+update.startType] = aggregate.value.RatString()
				}
			}
			wantValue := map[string]string{modelUsage: "10", toolUsage: "2", sessions: "1"}[testCase.target]
			if len(got) != 2 {
				t.Fatalf("%s aggregates = %v, want two rows that differ only by %s", testCase.target, got, testCase.attribute)
			}
			for key, value := range got {
				if value != wantValue {
					t.Fatalf("%s aggregate %q = %s, want %s", testCase.target, key, value, wantValue)
				}
			}
		})
	}
}

func TestReplayAggregatesSessionStarts(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	request := newConverterRequest(observedAt, testOrganizationID)
	sum := request.ResourceMetrics[0].ScopeMetrics[0].Metrics[0].GetSum()
	second := proto.Clone(sum.DataPoints[0]).(*metricsv1.NumberDataPoint)
	point := sum.DataPoints[0]
	point.Attributes = append(point.Attributes, stringAttribute("start_type", "resume"), stringAttribute("session.id", "sess-1"))
	second.Attributes = append(second.Attributes, stringAttribute("start_type", "fresh"), stringAttribute("session.id", "sess-2"))
	sum.DataPoints = append(sum.DataPoints, second)
	payload, err := proto.Marshal(request)
	if err != nil {
		t.Fatalf("proto.Marshal() error = %v", err)
	}
	batch := &models.OtelMetricBatch{PayloadProto: payload, PayloadSchemaVersion: otelPayloadSchemaVersion, Status: models.OtelBatchStatusProcessed}
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: observedAt.Add(-time.Hour)}}})
	aggregates := make(map[string]*hourlyAggregate)
	dayStart := observedAt.Truncate(24 * time.Hour)
	processed, skippedErr, err := newRawConverter(database, nil).replayBatch(batch, dayStart, dayStart.Add(24*time.Hour), aggregates)
	if err != nil || skippedErr != nil || !processed {
		t.Fatalf("replayBatch() = %t, %v, %v", processed, skippedErr, err)
	}

	got := make(map[string]string)
	activityAggregates := 0
	for _, aggregate := range aggregates {
		update := aggregate.update
		if update.fact == hourlyActivityFact && update.column == "session_count" {
			activityAggregates++
			got["session_count"] = aggregate.value.RatString()
		}
		if update.fact == hourlySessionStartFact && update.column == "start_count" {
			got["start_count/"+update.sessionID+"/"+update.startType] = aggregate.value.RatString()
		}
	}
	want := map[string]string{"session_count": "2", "start_count/sess-1/resume": "1", "start_count/sess-2/fresh": "1"}
	if activityAggregates != 1 || !reflect.DeepEqual(got, want) {
		t.Fatalf("session aggregates = %v (%d activity), want %v with one activity aggregate", got, activityAggregates, want)
	}
}

func TestCounterDeltaUsesExactCumulativeIncreaseResetAndOrder(t *testing.T) {
	testCases := []struct {
		name         string
		stored       string
		current      string
		timeNanos    uint64
		wantIncrease string
		wantCode     conversionErrorCode
	}{
		{name: "exact decimal increase", stored: "0.092484000", current: "0.192484", timeNanos: 30, wantIncrease: "0.100000000"},
		{name: "lower value is a reset", stored: "10", current: "3", timeNanos: 30, wantIncrease: "3.000000000"},
		{name: "out of order sample", stored: "10", current: "12", timeNanos: 20, wantCode: errorOutOfOrderCumulative},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			transaction := dalmocks.NewTransaction(t)
			stored := testCase.stored
			transaction.EXPECT().First(mock.AnythingOfType("*models.OtelMetricSeriesState"), mock.Anything, mock.Anything).Run(
				func(state interface{}, _ ...dal.Clause) {
					*state.(*models.OtelMetricSeriesState) = models.OtelMetricSeriesState{LastTimeUnixNano: 20, LastNumberValue: &stored}
				},
			).Return(nil)
			transaction.EXPECT().IsErrorNotFound(nil).Return(false).Maybe()
			if testCase.wantCode == "" {
				transaction.EXPECT().CreateOrUpdate(mock.AnythingOfType("*models.OtelMetricSeriesState")).Return(nil)
			}
			current, _ := new(big.Rat).SetString(testCase.current)

			increase, err := newRawConverter(nil, nil).counterDelta(transaction, factUpdate{
				connection:  &models.OtelConnection{},
				metric:      metricCostUsage,
				value:       metricNumber{value: current},
				temporality: metricsv1.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
				timeNanos:   testCase.timeNanos,
				seriesHash:  make([]byte, 32),
			})
			if testCase.wantCode != "" {
				if conversionErr, ok := err.(*conversionError); !ok || conversionErr.code != testCase.wantCode || !conversionErr.permanent {
					t.Fatalf("counterDelta() error = %v, want permanent %s", err, testCase.wantCode)
				}
				return
			}
			if err != nil || increase.decimalString() != testCase.wantIncrease {
				t.Fatalf("counterDelta() = %v, %v; want %s", increase.value, err, testCase.wantIncrease)
			}
		})
	}
}

func TestRealShapedClaudeCodeExportIsAcceptedAndConverted(t *testing.T) {
	payload, err := os.ReadFile("testdata/claude_code_delta_metrics.json")
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	request := &collectormetrics.ExportMetricsServiceRequest{}
	if err := protojson.Unmarshal(payload, request); err != nil {
		t.Fatalf("protojson.Unmarshal() error = %v", err)
	}
	_, datapointCount, validationErr := validateOtelMetricsRequest(request)
	if validationErr != nil {
		t.Fatalf("validateOtelMetricsRequest() error = %v", validationErr)
	}
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform"}})

	prepared, err := newRawConverter(database, nil).prepareUpdates(request)
	if err != nil {
		t.Fatalf("prepareUpdates() error = %v", err)
	}
	if len(prepared.updates) != datapointCount || prepared.skipped[skippedResource] != 0 {
		t.Fatalf("prepareUpdates() updates=%d skipped=%d, want every supported datapoint (%d)", len(prepared.updates), prepared.skipped[skippedResource], datapointCount)
	}
	for _, update := range prepared.updates {
		if update.temporality != metricsv1.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA || update.organizationID != testOrganizationID {
			t.Fatalf("%s temporality/organization = %s/%q", update.metric, update.temporality, update.organizationID)
		}
		if update.fact == hourlyModelUsageFact && (update.effort != "high" || update.agent != "general-purpose" || update.skill != "build") {
			t.Fatalf("%s effort/agent/skill = %q/%q/%q, want high/general-purpose/build", update.metric, update.effort, update.agent, update.skill)
		}
		if update.metric == metricToolDecision && update.decisionSource == "" {
			t.Fatalf("%s decision source is empty, want the source attribute", update.metric)
		}
		if update.metric == metricSessionCount && (update.sessionID != "5d0c2a4e-6f1b-4c3a-9e7d-2b8f1a6c4e90" || update.startType != "fresh") {
			t.Fatalf("%s session/start type = %q/%q, want the exported session and fresh", update.metric, update.sessionID, update.startType)
		}
	}
}

func TestResolveConnectionUsesEventTimeAcrossRevokedAndRecreatedTeam(t *testing.T) {
	revokedAt := time.Date(2026, 9, 14, 12, 0, 0, 0, time.UTC)
	revoked := &models.OtelConnection{Model: common.Model{ID: 1, CreatedAt: revokedAt.Add(-24 * time.Hour)}, TeamSlug: "platform", RevokedAt: &revokedAt}
	recreated := &models.OtelConnection{Model: common.Model{ID: 2, CreatedAt: revokedAt.Add(time.Hour)}, TeamSlug: "platform"}
	database := dalmocks.NewDal(t)
	database.EXPECT().All(mock.AnythingOfType("*[]*models.OtelConnection"), mock.Anything).Run(
		func(connections interface{}, _ ...dal.Clause) {
			*connections.(*[]*models.OtelConnection) = []*models.OtelConnection{revoked, recreated}
		},
	).Return(nil).Once()
	preparer := &batchPreparer{converter: newRawConverter(database, nil), connections: make(map[string][]*models.OtelConnection)}

	testCases := []struct {
		name       string
		observedAt time.Time
		wantID     uint64
	}{
		{name: "delayed telemetry before revocation", observedAt: revokedAt.Add(-time.Minute), wantID: revoked.ID},
		{name: "telemetry after recreation", observedAt: revokedAt.Add(2 * time.Hour), wantID: recreated.ID},
		{name: "telemetry between revocation and recreation", observedAt: revokedAt.Add(time.Minute)},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			connection, err := preparer.resolveConnection("platform", testCase.observedAt)
			if testCase.wantID == 0 {
				if conversionErr, ok := err.(*conversionError); !ok || conversionErr.code != errorConnectionNotFound {
					t.Fatalf("resolveConnection() error = %v, want connection_not_found", err)
				}
				return
			}
			if err != nil || connection.ID != testCase.wantID {
				t.Fatalf("resolveConnection() = %#v, %v; want connection %d", connection, err, testCase.wantID)
			}
		})
	}
}

func TestAcquireLeaseRejectsSecondConverterWhileLeaseIsHeld(t *testing.T) {
	database := dalmocks.NewDal(t)
	transaction := dalmocks.NewTransaction(t)
	database.EXPECT().Begin().Return(transaction)
	transaction.EXPECT().CreateIfNotExist(mock.AnythingOfType("*models.OtelConverterLease")).Return(nil)
	transaction.EXPECT().UpdateColumns(mock.AnythingOfType("*models.OtelConverterLease"), mock.Anything, mock.Anything).Return(nil)
	transaction.EXPECT().First(mock.AnythingOfType("*models.OtelConverterLease"), mock.Anything, mock.Anything).Run(
		func(lease interface{}, _ ...dal.Clause) {
			lease.(*models.OtelConverterLease).Owner = "first-converter"
		},
	).Return(nil)
	transaction.EXPECT().Commit().Return(nil)

	leader, err := newRawConverter(database, nil).acquireLease()
	if err != nil || leader {
		t.Fatalf("acquireLease() = %v, %v; want the second converter to stand by", leader, err)
	}
}

// TestCommitReplayAbortsWhenConverterLeaseWasTakenOver guards the fix for a real race: a
// replay's own request-row lease used to be the only thing commitReplay checked, so a replay
// that outlived the global converterLeaseDuration could still commit its delete-and-replace
// after another replica had already taken over the global lease and started live-converting
// the same range. commitReplay must now also fence on the global lease, inside the same
// transaction, and must never reach replaceReplayRange's deletes once that fence trips.
func TestCommitReplayAbortsWhenConverterLeaseWasTakenOver(t *testing.T) {
	now := time.Date(2026, 9, 15, 10, 0, 0, 0, time.UTC)
	leaseOwner := "replay-lease-owner"
	requestLeaseUntil := now.Add(time.Minute)

	database := dalmocks.NewDal(t)
	transaction := dalmocks.NewTransaction(t)
	database.EXPECT().Begin().Return(transaction)
	transaction.EXPECT().First(mock.AnythingOfType("*models.OtelReplayRequest"), mock.Anything, mock.Anything, mock.Anything).Run(
		func(request interface{}, _ ...dal.Clause) {
			*request.(*models.OtelReplayRequest) = models.OtelReplayRequest{
				Model:      common.Model{ID: 1},
				Status:     models.OtelReplayRequestStatusProcessing,
				LeaseOwner: &leaseOwner,
				LeaseUntil: &requestLeaseUntil,
			}
		},
	).Return(nil)
	// Simulates a second replica having taken over the global converter lease while this
	// replay was still running, the exact scenario a long replay used to be blind to.
	transaction.EXPECT().First(mock.AnythingOfType("*models.OtelConverterLease"), mock.Anything, mock.Anything).Run(
		func(lease interface{}, _ ...dal.Clause) {
			lease.(*models.OtelConverterLease).Owner = "second-converter"
			lease.(*models.OtelConverterLease).LeaseUntil = now.Add(time.Minute)
		},
	).Return(nil)
	transaction.EXPECT().Rollback().Return(nil)
	// No Delete/Exec/UpdateColumns expectations are registered on the transaction: if
	// commitReplay reached replaceReplayRange despite the lost lease, the mock would fail on
	// the first unexpected call, so this also proves the delete-and-replace never ran.

	converter := newRawConverter(database, nil)
	converter.workerID = "first-converter"
	converter.now = func() time.Time { return now }
	aggregates := map[string]*hourlyAggregate{
		"key": {update: factUpdate{connection: &models.OtelConnection{}, fact: hourlyActivityFact}, value: big.NewRat(1, 1)},
	}

	err := converter.commitReplayDay(1, leaseOwner, now.Truncate(24*time.Hour), aggregates, 1, 0, nil)
	if !stdErrors.Is(err, errReplayLeaseLost) {
		t.Fatalf("commitReplay() error = %v, want errReplayLeaseLost", err)
	}
}

func TestCommitReplayDayExtendsBothLeasesAtCommit(t *testing.T) {
	t0 := time.Date(2026, 9, 15, 10, 0, 0, 0, time.UTC)
	slowNow := t0.Add(31 * time.Second)
	wantLeaseUntil := slowNow.Add(converterLeaseDuration)
	leaseOwner := "replay-lease-owner"
	requestLeaseUntil := t0.Add(30 * time.Second)

	database := dalmocks.NewDal(t)
	transaction := dalmocks.NewTransaction(t)
	database.EXPECT().Begin().Return(transaction)
	transaction.EXPECT().First(mock.AnythingOfType("*models.OtelReplayRequest"), mock.Anything, mock.Anything, mock.Anything).Run(
		func(request interface{}, _ ...dal.Clause) {
			*request.(*models.OtelReplayRequest) = models.OtelReplayRequest{
				Model:      common.Model{ID: 1},
				Status:     models.OtelReplayRequestStatusProcessing,
				LeaseOwner: &leaseOwner,
				LeaseUntil: &requestLeaseUntil,
			}
		},
	).Return(nil)
	transaction.EXPECT().First(mock.AnythingOfType("*models.OtelConverterLease"), mock.Anything, mock.Anything).Run(
		func(lease interface{}, _ ...dal.Clause) {
			lease.(*models.OtelConverterLease).Owner = "first-converter"
			lease.(*models.OtelConverterLease).LeaseUntil = requestLeaseUntil
		},
	).Return(nil)
	// Empty aggregates leave only the range deletes: four hourly facts, the canonical activity, two canonical facts.
	transaction.EXPECT().Delete(mock.Anything, mock.Anything).Return(nil).Times(6)
	transaction.EXPECT().Delete(mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	setsHave := func(want map[string]time.Time) interface{} {
		return mock.MatchedBy(func(sets []dal.DalSet) bool {
			for column, value := range want {
				found := false
				for _, set := range sets {
					if got, ok := set.Value.(time.Time); set.ColumnName == column && ok && got.Equal(value) {
						found = true
					}
				}
				if !found {
					return false
				}
			}
			return true
		})
	}
	transaction.EXPECT().UpdateColumns(mock.AnythingOfType("*models.OtelReplayRequest"), setsHave(map[string]time.Time{"lease_until": wantLeaseUntil}), mock.Anything).Return(nil).Once()
	transaction.EXPECT().UpdateColumns(mock.AnythingOfType("*models.OtelConverterLease"), setsHave(map[string]time.Time{"lease_until": wantLeaseUntil, "updated_at": slowNow}), mock.Anything).Return(nil).Once()
	transaction.EXPECT().Commit().Return(nil).Once()

	converter := newRawConverter(database, nil)
	converter.workerID = "first-converter"
	converter.now = func() time.Time { return slowNow }

	err := converter.commitReplayDay(1, leaseOwner, t0.Truncate(24*time.Hour), map[string]*hourlyAggregate{}, 1, 0, nil)
	if err != nil {
		t.Fatalf("commitReplayDay() error = %v, want nil", err)
	}
}

func TestAdvanceQueuesRunsLogsWhenMetricsFail(t *testing.T) {
	logsRan := false
	advanced, err := advanceQueues(
		func() (bool, devlakeerrors.Error) { return false, devlakeerrors.Default.New("metric claim failed") },
		func() (bool, devlakeerrors.Error) { logsRan = true; return true, nil },
	)
	if !logsRan || !advanced {
		t.Fatalf("advanceQueues() logs ran=%t advanced=%t; want the log batch converted despite the metric failure", logsRan, advanced)
	}
	if err == nil || !strings.Contains(err.Error(), "metric claim failed") {
		t.Fatalf("advanceQueues() error = %v; want the metric failure reported", err)
	}
}

func TestAdvanceQueuesCombinesBothFailures(t *testing.T) {
	advanced, err := advanceQueues(
		func() (bool, devlakeerrors.Error) { return false, devlakeerrors.Default.New("metric claim failed") },
		func() (bool, devlakeerrors.Error) { return false, devlakeerrors.Default.New("log claim failed") },
	)
	if advanced || err == nil || !strings.Contains(err.Error(), "metric claim failed") || !strings.Contains(err.Error(), "log claim failed") {
		t.Fatalf("advanceQueues() = %t, %v; want no progress and both failures", advanced, err)
	}
}

func TestConvertRoundRunsQueuesWhenReplayFails(t *testing.T) {
	queuesRun := 0
	queue := func() (bool, devlakeerrors.Error) { queuesRun++; return true, nil }
	advanced, err := convertRound(
		func() (bool, devlakeerrors.Error) { return false, devlakeerrors.Default.New("replay claim failed") },
		queue, queue,
	)
	if queuesRun != 2 || !advanced {
		t.Fatalf("convertRound() queues run=%d advanced=%t; want metrics and logs converted despite the replay failure", queuesRun, advanced)
	}
	if err == nil || !strings.Contains(err.Error(), "replay claim failed") {
		t.Fatalf("convertRound() error = %v; want the replay failure reported", err)
	}
}

func TestConvertRoundCombinesReplayAndQueueFailures(t *testing.T) {
	_, err := convertRound(
		func() (bool, devlakeerrors.Error) {
			return true, devlakeerrors.Default.New("replay result not recorded")
		},
		func() (bool, devlakeerrors.Error) { return false, devlakeerrors.Default.New("metric claim failed") },
		func() (bool, devlakeerrors.Error) { return false, nil },
	)
	if err == nil || !strings.Contains(err.Error(), "replay result not recorded") || !strings.Contains(err.Error(), "metric claim failed") {
		t.Fatalf("convertRound() error = %v; want both failures", err)
	}
}

func TestConvertRoundEndsAfterACompletedReplay(t *testing.T) {
	advanced, err := convertRound(
		func() (bool, devlakeerrors.Error) { return true, nil },
		func() (bool, devlakeerrors.Error) {
			t.Fatal("a queue ran in the round of a completed replay")
			return false, nil
		},
	)
	if !advanced || err != nil {
		t.Fatalf("convertRound() = %t, %v; want a completed replay to end the round", advanced, err)
	}
}

func TestConvertRoundRunsQueuesWithoutReplay(t *testing.T) {
	queuesRun := 0
	advanced, err := convertRound(
		func() (bool, devlakeerrors.Error) { return false, nil },
		func() (bool, devlakeerrors.Error) { queuesRun++; return false, nil },
		func() (bool, devlakeerrors.Error) { queuesRun++; return true, nil },
	)
	if queuesRun != 2 || !advanced || err != nil {
		t.Fatalf("convertRound() queues run=%d = %t, %v; want both queues run and progress reported", queuesRun, advanced, err)
	}
}

func TestPollUntilIdleKeepsConvertingWhileAQueueAdvances(t *testing.T) {
	failure := devlakeerrors.Default.New("metric claim failed")
	rounds := []struct {
		processed bool
		err       devlakeerrors.Error
	}{
		{true, failure}, // metrics failed, logs converted a batch
		{true, failure},
		{false, failure}, // log backlog drained; the failure ends this run
		{true, nil},      // must not be reached
	}
	calls := 0
	converter := newRawConverter(nil, nil)
	converter.pollUntilIdle(func() (bool, devlakeerrors.Error) {
		round := rounds[calls]
		calls++
		return round.processed, round.err
	})
	if calls != 3 || !converter.pollErrorLogged {
		t.Fatalf("pollUntilIdle() rounds=%d error logged=%t; want 3 rounds and the failure logged", calls, converter.pollErrorLogged)
	}
}

func TestClaimNextWaitsBehindRetryDelayedHeadBatch(t *testing.T) {
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	nextAttemptAt := now.Add(time.Minute)
	database := dalmocks.NewDal(t)
	expectClaimHead(database, &rawBatchHead{Status: models.OtelBatchStatusRetryableError, NextAttemptAt: &nextAttemptAt})
	converter := newRawConverter(database, nil)
	converter.now = func() time.Time { return now }

	batch, _, err := converter.claimNext()
	if err != nil || batch != nil {
		t.Fatalf("claimNext() = %#v, %v; want no claim while the head batch waits for retry", batch, err)
	}
}

// expectClaimHead answers the claim head query with head, or with no row when head is nil.
func expectClaimHead(database *dalmocks.Dal, head *rawBatchHead) *dalmocks.Dal_All_Call {
	return database.EXPECT().All(mock.AnythingOfType("*[]*service.rawBatchHead"), mock.Anything, mock.Anything, mock.Anything).Run(
		func(heads interface{}, _ ...dal.Clause) {
			if head != nil {
				*heads.(*[]*rawBatchHead) = []*rawBatchHead{head}
			}
		},
	).Return(nil)
}

// The claim head query must look up each nonterminal status on its own, so MySQL can use
// the (status, received_at) claim index, and must still pick the earliest batch across
// all of them, since a later batch must never overtake an earlier one.
func TestClaimHeadQueryLooksUpEachStatusThenPicksEarliest(t *testing.T) {
	database := dalmocks.NewDal(t)
	var clauses []dal.Clause
	database.EXPECT().All(mock.AnythingOfType("*[]*service.rawBatchHead"), mock.Anything, mock.Anything, mock.Anything).Run(
		func(_ interface{}, query ...dal.Clause) { clauses = query },
	).Return(nil).Once()

	head, err := newRawConverter(database, nil).claimHead(&models.OtelLogBatch{}, nonterminalBatchStatuses, time.Now())
	if err != nil || head != nil {
		t.Fatalf("claimHead() = %#v, %v; want no head from an empty queue", head, err)
	}
	from := clauses[0].Data.(dal.DalClause)
	branch := "(SELECT id, status, attempt_count, next_attempt_at, lease_until, received_at FROM " + (&models.OtelLogBatch{}).TableName() +
		" WHERE status = ? ORDER BY received_at ASC, id ASC LIMIT 1)"
	if strings.Count(from.Expr, branch) != len(nonterminalBatchStatuses) || strings.Count(from.Expr, " UNION ALL ") != len(nonterminalBatchStatuses)-1 {
		t.Fatalf("claim head query = %s, want one indexed lookup per nonterminal status", from.Expr)
	}
	for i, status := range nonterminalBatchStatuses {
		if from.Params[i] != status {
			t.Fatalf("claim head params = %v, want %v", from.Params, nonterminalBatchStatuses)
		}
	}
	if clauses[1].Data != "received_at ASC, id ASC" || clauses[2].Data != 1 {
		t.Fatalf("claim head order and limit = %v, %v; want the earliest received batch", clauses[1].Data, clauses[2].Data)
	}
}

func TestDailyTargetsAggregateTeamsIntoOneOrganizationCandidate(t *testing.T) {
	accountID := "user_012pKEfgvvBR2CYw6KjnyAW2"
	hour := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	targets := dailyTargets([]factUpdate{
		{connection: &models.OtelConnection{TeamSlug: "backend"}, organizationID: testOrganizationID, identity: developerIdentity{key: "acct:" + accountID, accountID: &accountID}, hour: hour},
		{connection: &models.OtelConnection{TeamSlug: "frontend"}, organizationID: testOrganizationID, identity: developerIdentity{key: "acct:" + accountID, accountID: &accountID}, hour: hour.Add(time.Hour)},
	})
	if len(targets) != 1 {
		t.Fatalf("daily targets = %d, want one organization-wide candidate", len(targets))
	}
	if targets[0].workspaceKey != testOrganizationID || targets[0].userKey != "acct:"+accountID {
		t.Fatalf("daily target = %#v", targets[0])
	}
}

// newConnectionLookup serves team connections by the team_slug lookup parameter.
func newConnectionLookup(t *testing.T, connections map[string]*models.OtelConnection) *dalmocks.Dal {
	database := dalmocks.NewDal(t)
	database.EXPECT().All(mock.AnythingOfType("*[]*models.OtelConnection"), mock.Anything).Run(
		func(result interface{}, clauses ...dal.Clause) {
			teamSlug := clauses[0].Data.(dal.DalClause).Params[0].(string)
			if connection := connections[teamSlug]; connection != nil {
				*result.(*[]*models.OtelConnection) = []*models.OtelConnection{connection}
			}
		},
	).Return(nil)
	return database
}

func TestPrepareUpdatesSkipsOnlyPointsWithOversizedIdentity(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	request := newConverterRequest(observedAt, testOrganizationID)
	toolDecision := request.GetResourceMetrics()[0].GetScopeMetrics()[0].GetMetrics()[2].GetSum().GetDataPoints()[0]
	setPointAttribute(toolDecision, "user.email", strings.Repeat("e", identityColumnLength+1))
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: observedAt.Add(-time.Hour)}}})

	prepared, err := newRawConverter(database, nil).prepareUpdates(request)
	if err != nil {
		t.Fatalf("prepareUpdates() error = %v, want only the oversized point skipped", err)
	}
	if len(prepared.updates) != 2 || prepared.skipped[skippedDataPoint] != 1 || prepared.skipped[skippedResource] != 0 {
		t.Fatalf("prepareUpdates() updates=%d skipped points=%d groups=%d, want 2, 1 and 0", len(prepared.updates), prepared.skipped[skippedDataPoint], prepared.skipped[skippedResource])
	}
	for _, update := range prepared.updates {
		if update.fact == hourlyToolUsageFact {
			t.Fatalf("tool decision with an oversized email was converted: %#v", update)
		}
	}
	if code := prepared.diagnosticCode(); code == nil || *code != string(diagnosticRecordsSkipped) {
		t.Fatalf("diagnosticCode() = %v, want %s", code, diagnosticRecordsSkipped)
	}
	if message := prepared.diagnostic(); message == nil || !strings.Contains(*message, "1 data point(s)") || !strings.Contains(*message, string(errorValueTooLong)) {
		t.Fatalf("diagnostic() = %v, want one %s data point", message, errorValueTooLong)
	}
}

func TestPrepareUpdatesTruncatesDimensionsToTheirColumns(t *testing.T) {
	observedAt := time.Date(2026, 9, 14, 10, 15, 0, 0, time.UTC)
	request := newConverterRequest(observedAt, testOrganizationID)
	metrics := request.GetResourceMetrics()[0].GetScopeMetrics()[0].GetMetrics()
	tokenUsage := metrics[1].GetSum().GetDataPoints()[0]
	setPointAttribute(tokenUsage, "model", strings.Repeat("é", 300))
	setPointAttribute(tokenUsage, "query_source", strings.Repeat("q", 100))
	toolDecision := metrics[2].GetSum().GetDataPoints()[0]
	setPointAttribute(toolDecision, "tool_name", strings.Repeat("t", 150))
	setPointAttribute(toolDecision, "language", strings.Repeat("l", 150))
	database := newConnectionLookup(t, map[string]*models.OtelConnection{"platform": {TeamSlug: "platform", Model: common.Model{ID: 7, CreatedAt: observedAt.Add(-time.Hour)}}})

	prepared, err := newRawConverter(database, nil).prepareUpdates(request)
	if err != nil || len(prepared.updates) != 3 || prepared.skipped[skippedDataPoint] != 0 {
		t.Fatalf("prepareUpdates() = %v, %v; want every point converted", prepared, err)
	}
	for _, update := range prepared.updates {
		switch update.fact {
		case hourlyModelUsageFact:
			if update.model != strings.Repeat("é", modelDimensionLength) || len(update.query) != querySourceDimensionLength {
				t.Fatalf("model/query_source = %d/%d characters, want %d/%d", utf8.RuneCountInString(update.model), len(update.query), modelDimensionLength, querySourceDimensionLength)
			}
		case hourlyToolUsageFact:
			if len(update.tool) != toolDimensionLength || len(update.language) != toolDimensionLength {
				t.Fatalf("tool_name/language = %d/%d characters, want %d", len(update.tool), len(update.language), toolDimensionLength)
			}
		}
	}
}

// setPointAttribute replaces a data point's string attribute.
func setPointAttribute(point *metricsv1.NumberDataPoint, key, value string) {
	point.Attributes = append(withoutAttributes(point.GetAttributes(), map[string]struct{}{key: {}}), stringAttribute(key, value))
}

func newConverterRequest(observedAt time.Time, organizationID string) *collectormetrics.ExportMetricsServiceRequest {
	pointAttributes := []*commonv1.KeyValue{
		stringAttribute(devlakeTeamAttribute, "platform"),
		stringAttribute("user.account_id", "user_012pKEfgvvBR2CYw6KjnyAW2"),
		stringAttribute("user.account_uuid", "aaaa1111-1111-4111-8111-111111111111"),
		stringAttribute("user.email", "Developer@example.com"),
		stringAttribute(organizationIDAttribute, organizationID),
		stringAttribute("model", "claude-sonnet-4-20250514"),
		stringAttribute("query_source", "main"),
		stringAttribute("tool_name", "Edit"),
		stringAttribute("decision", "accept"),
		stringAttribute("language", "go"),
	}
	point := func(value int64, extra ...*commonv1.KeyValue) *metricsv1.NumberDataPoint {
		return &metricsv1.NumberDataPoint{Attributes: append(append([]*commonv1.KeyValue{}, pointAttributes...), extra...), TimeUnixNano: uint64(observedAt.UnixNano()), Value: &metricsv1.NumberDataPoint_AsInt{AsInt: value}}
	}
	sum := func(name string, datapoint *metricsv1.NumberDataPoint) *metricsv1.Metric {
		return &metricsv1.Metric{Name: name, Data: &metricsv1.Metric_Sum{Sum: &metricsv1.Sum{
			AggregationTemporality: metricsv1.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA,
			DataPoints:             []*metricsv1.NumberDataPoint{datapoint},
		}}}
	}
	return &collectormetrics.ExportMetricsServiceRequest{ResourceMetrics: []*metricsv1.ResourceMetrics{{
		Resource: &resourcev1.Resource{Attributes: []*commonv1.KeyValue{stringAttribute("service.name", "claude-code")}},
		ScopeMetrics: []*metricsv1.ScopeMetrics{{Metrics: []*metricsv1.Metric{
			sum(metricSessionCount, point(1)),
			sum(metricTokenUsage, point(10, stringAttribute("type", "input"))),
			sum(metricToolDecision, point(2)),
		}}},
	}}}
}

// claimNextReplayBounds runs one claim attempt and returns the last two params (kind, midnight) of the find and update clauses.
func claimNextReplayBounds(t *testing.T, now time.Time) (find, update []interface{}) {
	t.Helper()
	lastTwo := func(clauses []dal.Clause) []interface{} {
		params := whereOf(clauses).Params
		return params[len(params)-2:]
	}
	database := dalmocks.NewDal(t)
	database.On("First", mock.AnythingOfType("*models.OtelReplayRequest"), mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		clauses := clauseArgs(args, 1)
		if strings.Contains(whereOf(clauses).Expr, "range_end <= ?") {
			find = lastTwo(clauses)
		}
		args.Get(0).(*models.OtelReplayRequest).ID = 5
	}).Return(nil).Once()
	database.On("UpdateColumns", mock.AnythingOfType("*models.OtelReplayRequest"), mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		update = lastTwo(clauseArgs(args, 2))
	}).Return(nil).Once()
	database.On("First", mock.AnythingOfType("*models.OtelReplayRequest"), mock.Anything).Return(devlakeerrors.NotFound.New("none")).Once()
	database.On("IsErrorNotFound", mock.Anything).Return(true).Once()
	converter := newRawConverter(database, nil)
	converter.now = func() time.Time { return now }

	if _, _, found, err := converter.claimNextReplay(); err != nil || found {
		t.Fatalf("claimNextReplay() = %v, %v; want no claim after the verify miss", found, err)
	}
	return find, update
}

func TestClaimNextReplaySkipsRequestsEndingAfterMidnight(t *testing.T) {
	now := time.Date(2026, 10, 19, 10, 30, 0, 0, time.UTC)
	midnight := now.Truncate(24 * time.Hour)
	find, update := claimNextReplayBounds(t, now)
	want := []interface{}{models.OtelReplayKindLogs, midnight}
	if !reflect.DeepEqual(find, want) || !reflect.DeepEqual(update, want) {
		t.Fatalf("kind and range_end bounds = find %v, update %v; want %v on both", find, update, want)
	}
}

func TestClaimNextReplayClaimsLogRequestsBeforeMidnight(t *testing.T) {
	now := time.Date(2026, 10, 19, 10, 30, 0, 0, time.UTC)
	database := dalmocks.NewDal(t)
	var findExpr string
	var findParams []interface{}
	onFirst := func(args mock.Arguments) {
		clause := whereOf(clauseArgs(args, 1))
		if strings.Contains(clause.Expr, "range_end <= ?") {
			findExpr, findParams = clause.Expr, clause.Params
			*args.Get(0).(*models.OtelReplayRequest) = models.OtelReplayRequest{Model: common.Model{ID: 6}, Kind: models.OtelReplayKindLogs, RangeEnd: now.Add(24 * time.Hour)}
			return
		}
		request := args.Get(0).(*models.OtelReplayRequest)
		request.Status = models.OtelReplayRequestStatusProcessing
	}
	database.On("First", mock.AnythingOfType("*models.OtelReplayRequest"), mock.Anything, mock.Anything).Run(onFirst).Return(nil).Once()
	database.On("First", mock.AnythingOfType("*models.OtelReplayRequest"), mock.Anything).Run(onFirst).Return(nil).Once()
	database.On("UpdateColumns", mock.AnythingOfType("*models.OtelReplayRequest"), mock.Anything, mock.Anything).Return(nil).Once()
	converter := newRawConverter(database, nil)
	converter.now = func() time.Time { return now }

	request, _, found, err := converter.claimNextReplay()
	if err != nil || !found || request.ID != 6 {
		t.Fatalf("claimNextReplay() = %+v, %v, %v; want the logs request 6 claimed", request, found, err)
	}
	if !strings.Contains(findExpr, "(kind = ? OR range_end <= ?)") || findParams[len(findParams)-2] != models.OtelReplayKindLogs {
		t.Fatalf("find clause = %q %v; want the midnight bound waived for logs", findExpr, findParams)
	}
}

func TestBindConnectionOrganizationsRejectsAConnectionReboundSincePreparation(t *testing.T) {
	stored := rebindNewOrganization
	tx := dalmocks.NewTransaction(t)
	expectOtelConnectionLock(t, tx, models.OtelConnection{Model: common.Model{ID: 7}, OrganizationId: &stored})

	err := bindConnectionOrganizations(tx, map[uint64]string{7: rebindOldOrganization})
	if err == nil {
		t.Fatalf("bindConnectionOrganizations() = nil; want a retryable %s", errorOrganizationMismatch)
	}
	if code, permanent, _ := classifyConversionError(err); code != errorOrganizationMismatch || permanent {
		t.Fatalf("bindConnectionOrganizations() = %v (code %s, permanent %t); want a retryable %s", err, code, permanent, errorOrganizationMismatch)
	}
}

func TestBindConnectionOrganizationsBindsAnUnboundConnection(t *testing.T) {
	tx := dalmocks.NewTransaction(t)
	expectOtelConnectionLock(t, tx, models.OtelConnection{Model: common.Model{ID: 7}})
	var where dal.DalClause
	var columns map[string]interface{}
	tx.EXPECT().UpdateColumns(mock.AnythingOfType("*models.OtelConnection"), mock.Anything, mock.Anything).Run(func(_ interface{}, sets []dal.DalSet, clauses ...dal.Clause) {
		columns = columnSets(sets)
		where = whereOf(clauses)
	}).Return(nil).Once()

	if err := bindConnectionOrganizations(tx, map[uint64]string{7: rebindOldOrganization}); err != nil {
		t.Fatalf("bindConnectionOrganizations() error = %v", err)
	}
	if columns["organization_id"] != rebindOldOrganization || where.Expr != "id = ? AND organization_id IS NULL" || where.Params[0] != uint64(7) {
		t.Fatalf("bind columns = %v, where = %q %v; want the organization set only while unbound", columns, where.Expr, where.Params)
	}
}

func TestBindConnectionOrganizationsLocksInIdOrder(t *testing.T) {
	tx := dalmocks.NewTransaction(t)
	var clauses []dal.Clause
	tx.On("All", mock.AnythingOfType("*[]*models.OtelConnection"), mock.Anything, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		clauses = clauseArgs(args, 1)
		organization := rebindOldOrganization
		locked := args.Get(0).(*[]*models.OtelConnection)
		for _, id := range []uint64{3, 5, 7} {
			*locked = append(*locked, &models.OtelConnection{Model: common.Model{ID: id}, OrganizationId: &organization})
		}
	}).Return(nil).Once()

	if err := bindConnectionOrganizations(tx, map[uint64]string{7: rebindOldOrganization, 3: rebindOldOrganization, 5: rebindOldOrganization}); err != nil {
		t.Fatalf("bindConnectionOrganizations() error = %v", err)
	}
	if len(clauses) != 3 {
		t.Fatalf("clauses = %#v; want where, order and lock", clauses)
	}
	where := whereOf(clauses)
	if where.Expr != "id IN ?" || !reflect.DeepEqual(where.Params, []interface{}{[]uint64{3, 5, 7}}) {
		t.Fatalf("where = %q %v; want sorted ids", where.Expr, where.Params)
	}
	if clauses[1].Type != dal.OrderbyClause || clauses[1].Data != "id ASC" {
		t.Fatalf("order clause = %#v; want id ASC", clauses[1])
	}
	if clauses[2].Type != dal.LockClause || !reflect.DeepEqual(clauses[2].Data, []bool{true, false}) {
		t.Fatalf("lock clause = %#v; want a write lock", clauses[2])
	}
}

func TestBindConnectionOrganizationsRetriesWhenAConnectionIsGone(t *testing.T) {
	tx := dalmocks.NewTransaction(t)
	expectOtelConnectionLock(t, tx)

	err := bindConnectionOrganizations(tx, map[uint64]string{7: rebindOldOrganization})
	if code, permanent, _ := classifyConversionError(err); code != errorConnectionNotFound || permanent {
		t.Fatalf("bindConnectionOrganizations() = %v (code %s, permanent %t); want a retryable %s", err, code, permanent, errorConnectionNotFound)
	}
}

func TestExpectOrganizationRejectsTwoOrganizationsForOneConnection(t *testing.T) {
	expected := map[uint64]string{}
	if err := expectOrganization(expected, 7, rebindOldOrganization); err != nil {
		t.Fatalf("first expectOrganization() error = %v", err)
	}
	if err := expectOrganization(expected, 7, rebindOldOrganization); err != nil {
		t.Fatalf("same organization rejected: %v", err)
	}
	err := expectOrganization(expected, 7, rebindNewOrganization)
	if err == nil {
		t.Fatalf("expectOrganization() = nil; want a retryable %s", errorOrganizationMismatch)
	}
	if code, permanent, _ := classifyConversionError(err); code != errorOrganizationMismatch || permanent {
		t.Fatalf("expectOrganization() = %v (code %s, permanent %t); want a retryable %s", err, code, permanent, errorOrganizationMismatch)
	}
}

func TestVerifyConverterLeaseFencesOnOwner(t *testing.T) {
	now := time.Date(2026, 9, 15, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		owner      string
		leaseUntil time.Time
		wantLost   bool
	}{
		{name: "own expired lease keeps running", owner: "first-converter", leaseUntil: now.Add(-time.Minute)},
		{name: "taken over lease stops", owner: "second-converter", leaseUntil: now.Add(time.Minute), wantLost: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			transaction := dalmocks.NewTransaction(t)
			transaction.EXPECT().First(mock.AnythingOfType("*models.OtelConverterLease"), mock.Anything, mock.Anything).Run(
				func(lease interface{}, _ ...dal.Clause) {
					lease.(*models.OtelConverterLease).Owner = tc.owner
					lease.(*models.OtelConverterLease).LeaseUntil = tc.leaseUntil
				},
			).Return(nil)
			converter := newRawConverter(dalmocks.NewDal(t), nil)
			converter.workerID = "first-converter"
			converter.now = func() time.Time { return now }

			err := converter.verifyConverterLease(transaction)
			if tc.wantLost != stdErrors.Is(err, errReplayLeaseLost) || (!tc.wantLost && err != nil) {
				t.Fatalf("verifyConverterLease() error = %v, wantLost %v", err, tc.wantLost)
			}
		})
	}
}
