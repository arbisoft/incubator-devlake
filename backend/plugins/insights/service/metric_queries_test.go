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
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
	mysqlDriver "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const validMetricSQL = "SELECT 1 AS n WHERE 1 IN @projects"

// validMetric is a definition that passes registry validation; mutate adjusts it.
func validMetric(key models.MetricKey, mutate ...func(*Metric)) Metric {
	metric := Metric{
		Key: key, SQL: validMetricSQL, Axis: models.AxisFlow, Label: "Label", Unit: "ratio",
		Direction: -1, Anchors: [4]float64{1, 2, 3, 4}, Weight: 1, WindowDays: 28, MinN: 1,
		Kind: models.KindWindow, Formula: "A sentence.", Source: "issues",
	}
	for _, fn := range mutate {
		fn(&metric)
	}
	return metric
}

func TestDefaultMetricsRegister(t *testing.T) {
	metrics := DefaultMetrics()
	registry, err := NewMetricRegistry(metrics...)
	require.NoError(t, err)
	keys := make([]string, 0, len(metrics))
	stored := 0
	for _, metric := range metrics {
		keys = append(keys, string(metric.Key))
		if metric.Kind == models.KindStored {
			stored++
		}
	}
	sort.Strings(keys)
	require.Equal(t, []string{
		string(models.MetricAfterhoursShare),
		string(models.MetricAgingWipShare),
		string(models.MetricAiAdoptionPct),
		string(models.MetricAiCacheHitRatio),
		string(models.MetricAiCostPerMergedPr),
		string(models.MetricAiDefectRatio),
		string(models.MetricAiEditAcceptRate),
		string(models.MetricAiLeadTimeRatio),
		string(models.MetricAiPrShare),
		string(models.MetricAiQualityDelta),
		string(models.MetricAiUnmappedRepoShare),
		string(models.MetricChangeFailureRate),
		string(models.MetricCiBeforeMergeShare),
		string(models.MetricCiCostPerPr),
		string(models.MetricCiPassRate),
		string(models.MetricCiQueueP75Min),
		string(models.MetricCiRerunRate),
		string(models.MetricCommitSpreadShare),
		string(models.MetricCriticalVulnOpen),
		string(models.MetricCycleTimeSpread),
		string(models.MetricDeployBatchLocP50),
		string(models.MetricDeployFreqPerDay),
		string(models.MetricDirectPushShare),
		string(models.MetricDueDateHitRate),
		string(models.MetricDuplicationPct),
		string(models.MetricEscapedDefectRate),
		string(models.MetricFlowEfficiencyPct),
		string(models.MetricGuardrailCoverage),
		string(models.MetricKnowledgeConcentration),
		string(models.MetricLeadTimeHP50),
		string(models.MetricMcpErrorRate),
		string(models.MetricNetFlowRatio),
		string(models.MetricPickupTimeHP50),
		string(models.MetricPipelineDurP75Min),
		string(models.MetricPrSizeLocP50),
		string(models.MetricRecoveryHP50),
		string(models.MetricReopenRate),
		string(models.MetricReviewRoundsP50),
		string(models.MetricReviewSpreadShare),
		string(models.MetricReworkRate),
		string(models.MetricRollbackRate),
		string(models.MetricRubberStampRate),
		string(models.MetricScopeChurn),
		string(models.MetricSleAttainment),
		string(models.MetricSonarBugDensity),
		string(models.MetricSprintCompletionPct),
		string(models.MetricStaleBranchShare),
		string(models.MetricStgToProdLagH),
		string(models.MetricTechDebtRatio),
		string(models.MetricTestCoveragePct),
		string(models.MetricThroughputStability),
		string(models.MetricUnreviewedMergeRate),
		string(models.MetricVelocityStability),
		string(models.MetricVulnAgeP90Days),
		string(models.MetricWipPerDev),
	}, keys)
	require.Equal(t, 5, stored)
	require.Len(t, registry.Stored(), 5)
	require.Len(t, metrics, 55)
	require.Equal(t, models.QueryID("metric.test_coverage_pct"), Metric{Key: models.MetricTestCoveragePct}.ID())
}

func TestDefaultMetricsCIAndFlowDefinitions(t *testing.T) {
	type def struct {
		axis      models.Axis
		unit      string
		direction int
		anchors   [4]float64
		weight    float64
		window    int
		minN      int64
		kind      models.Kind
		gates     []models.Gate
	}
	ci, flow := models.AxisCIHealth, models.AxisFlow
	want := map[models.MetricKey]def{
		models.MetricCiPassRate:          {ci, "ratio", 1, [4]float64{0.95, 0.90, 0.80, 0.60}, 1.0, 28, 20, models.KindWindow, nil},
		models.MetricPipelineDurP75Min:   {ci, "minutes", -1, [4]float64{10, 20, 45, 90}, 0.75, 28, 20, models.KindWindow, nil},
		models.MetricCiQueueP75Min:       {ci, "minutes", -1, [4]float64{1, 5, 15, 45}, 0.5, 28, 20, models.KindWindow, nil},
		models.MetricCiRerunRate:         {ci, "ratio", -1, [4]float64{0.02, 0.07, 0.15, 0.30}, 0.75, 28, 20, models.KindWindow, nil},
		models.MetricCiCostPerPr:         {ci, "USD", -1, [4]float64{2, 6, 15, 40}, 0.75, 28, 10, models.KindWindow, []models.Gate{models.GateAWSOnly}},
		models.MetricCiBeforeMergeShare:  {ci, "ratio", 1, [4]float64{0.99, 0.95, 0.85, 0.60}, 1.0, 28, 10, models.KindWindow, nil},
		models.MetricUnreviewedMergeRate: {ci, "ratio", -1, [4]float64{0.01, 0.03, 0.08, 0.20}, 1.0, 28, 10, models.KindWindow, nil},
		models.MetricDirectPushShare:     {ci, "ratio", -1, [4]float64{0.01, 0.05, 0.15, 0.35}, 1.0, 28, 20, models.KindWindow, nil},
		models.MetricRubberStampRate:     {ci, "ratio", -1, [4]float64{0.02, 0.08, 0.20, 0.40}, 0.75, 28, 10, models.KindWindow, nil},
		models.MetricFlowEfficiencyPct:   {flow, "percent", 1, [4]float64{60, 40, 25, 15}, 1.0, 28, 10, models.KindWindow, nil},
		models.MetricPickupTimeHP50:      {flow, "hours", -1, [4]float64{2, 8, 24, 72}, 1.0, 28, 10, models.KindWindow, nil},
		models.MetricWipPerDev:           {flow, "items", -1, [4]float64{1.5, 3.0, 5.0, 8.0}, 0.75, 0, 10, models.KindRebuilt, nil},
		models.MetricAgingWipShare:       {flow, "ratio", -1, [4]float64{0.05, 0.15, 0.30, 0.50}, 1.0, 0, 10, models.KindRebuilt, nil},
		models.MetricNetFlowRatio:        {flow, "ratio", -1, [4]float64{0.95, 1.05, 1.20, 1.50}, 1.0, 28, 10, models.KindWindow, nil},
		models.MetricStgToProdLagH:       {flow, "hours", -1, [4]float64{4, 24, 72, 240}, 0.75, 28, 5, models.KindWindow, nil},
		models.MetricReviewRoundsP50:     {flow, "count", -1, [4]float64{1.0, 2.0, 3.5, 5.0}, 1.0, 28, 10, models.KindWindow, nil},
	}
	for _, metric := range DefaultMetrics() {
		w, ok := want[metric.Key]
		if !ok {
			continue
		}
		got := def{metric.Axis, metric.Unit, metric.Direction, metric.Anchors, metric.Weight, metric.WindowDays, metric.MinN, metric.Kind, metric.Gates}
		require.Equal(t, w, got, metric.Key)
		require.NotEmpty(t, metric.Formula, metric.Key)
		require.NotEmpty(t, metric.Source, metric.Key)
		require.Empty(t, metric.Extras, metric.Key)
		delete(want, metric.Key)
	}
	require.Empty(t, want)
}

func TestChangeFailureRateFormulaNamesEveryRule(t *testing.T) {
	for _, metric := range DefaultMetrics() {
		if metric.Key != models.MetricChangeFailureRate {
			continue
		}
		for _, phrase := range []string{"cancelled", "within an hour", "revert or hotfix", "7 days"} {
			require.Contains(t, metric.Formula, phrase)
		}
		return
	}
	require.FailNow(t, "change_failure_rate is not registered")
}

func TestDefaultMetricsHaveUniqueIDs(t *testing.T) {
	seen := map[models.QueryID]struct{}{}
	for _, metric := range DefaultMetrics() {
		_, dup := seen[metric.ID()]
		require.False(t, dup, metric.ID())
		seen[metric.ID()] = struct{}{}
	}
}

func TestDefaultMetricsStoredKeepTheirDefinitions(t *testing.T) {
	want := map[models.MetricKey]struct {
		axis      models.Axis
		unit      string
		direction int
		anchors   [4]float64
		weight    float64
	}{
		models.MetricTestCoveragePct:  {models.AxisQuality, "percent", 1, [4]float64{85, 70, 50, 30}, 0.75},
		models.MetricDuplicationPct:   {models.AxisQuality, "percent", -1, [4]float64{1, 3, 5, 10}, 0.5},
		models.MetricTechDebtRatio:    {models.AxisQuality, "percent", -1, [4]float64{5, 10, 20, 40}, 0.75},
		models.MetricSonarBugDensity:  {models.AxisQuality, "bugs/1k lines", -1, [4]float64{0.5, 1.5, 4, 10}, 0.5},
		models.MetricStaleBranchShare: {models.AxisFlow, "ratio", -1, [4]float64{0.1, 0.25, 0.45, 0.7}, 0.5},
	}
	for _, metric := range DefaultMetrics() {
		w, ok := want[metric.Key]
		if !ok {
			continue
		}
		require.Equal(t, models.KindStored, metric.Kind, metric.Key)
		require.Equal(t, w.axis, metric.Axis, metric.Key)
		require.Equal(t, w.unit, metric.Unit, metric.Key)
		require.Equal(t, w.direction, metric.Direction, metric.Key)
		require.Equal(t, w.anchors, metric.Anchors, metric.Key)
		require.Equal(t, w.weight, metric.Weight, metric.Key)
		require.EqualValues(t, 1, metric.MinN, metric.Key)
		delete(want, metric.Key)
	}
	require.Empty(t, want)
}

func TestNewMetricRegistryRejectsBadDefinitions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Metric)
		reason string
	}{
		{"unknown axis", func(m *Metric) { m.Axis = "speed" }, "axis"},
		{"empty axis", func(m *Metric) { m.Axis = "" }, "axis"},
		{"direction two", func(m *Metric) { m.Direction = 2 }, "direction"},
		{"direction minus two", func(m *Metric) { m.Direction = -2 }, "direction"},
		{"higher better with falling-in-wrong-order anchors", func(m *Metric) { m.Direction = 1; m.Anchors = [4]float64{1, 2, 3, 4} }, "anchors"},
		{"lower better with rising-in-wrong-order anchors", func(m *Metric) { m.Direction = -1; m.Anchors = [4]float64{4, 3, 2, 1} }, "anchors"},
		{"anchors with a tie", func(m *Metric) { m.Direction = -1; m.Anchors = [4]float64{1, 2, 2, 4} }, "anchors"},
		{"descriptive with weight", func(m *Metric) { m.Direction = 0; m.Weight = 0.5 }, "weight"},
		{"negative weight", func(m *Metric) { m.Weight = -1 }, "weight"},
		{"negative window", func(m *Metric) { m.WindowDays = -1 }, "window"},
		{"negative min n", func(m *Metric) { m.MinN = -1 }, "min n"},
		{"no kind", func(m *Metric) { m.Kind = "" }, "kind"},
		{"unknown kind", func(m *Metric) { m.Kind = "daily" }, "kind"},
		{"unknown gate", func(m *Metric) { m.Gates = []models.Gate{"vip"} }, "gate"},
		{"duplicate extras", func(m *Metric) { m.Extras = []string{"p85_h", "p85_h"} }, "extra"},
		{"extra with capitals", func(m *Metric) { m.Extras = []string{"P85"} }, "extra"},
		{"extra starting with a digit", func(m *Metric) { m.Extras = []string{"1p"} }, "extra"},
		{"extra named value", func(m *Metric) { m.Extras = []string{"value"} }, "extra"},
		{"extra named n", func(m *Metric) { m.Extras = []string{"n"} }, "extra"},
		{"extra named numerator", func(m *Metric) { m.Extras = []string{"numerator"} }, "extra"},
		{"extra named denominator", func(m *Metric) { m.Extras = []string{"denominator"} }, "extra"},
		{"empty formula", func(m *Metric) { m.Formula = " " }, "formula"},
		{"empty source", func(m *Metric) { m.Source = "" }, "source"},
		{"empty label", func(m *Metric) { m.Label = "" }, "label"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry, err := NewMetricRegistry(validMetric("a", tc.mutate))
			require.Error(t, err)
			require.Nil(t, registry)
			require.Contains(t, err.Error(), "metric.a")
			require.Contains(t, err.Error(), tc.reason)
		})
	}
}

func TestNewMetricRegistryAcceptsDefinitions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Metric)
	}{
		{"higher is better", func(m *Metric) { m.Direction = 1; m.Anchors = [4]float64{4, 3, 2, 1} }},
		{"descriptive with zero anchors", func(m *Metric) { m.Direction = 0; m.Weight = 0; m.Anchors = [4]float64{} }},
		{"extras", func(m *Metric) { m.Extras = []string{"p85_h", "to_merge_p50_h"} }},
		{"gates", func(m *Metric) { m.Gates = models.Gates() }},
		{"every axis", func(m *Metric) { m.Axis = models.AxisAILeverage }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewMetricRegistry(validMetric("a", tc.mutate))
			require.NoError(t, err)
		})
	}
	for _, axis := range models.Axes() {
		_, err := NewMetricRegistry(validMetric("a", func(m *Metric) { m.Axis = axis }))
		require.NoError(t, err, axis)
	}
}

func TestNewMetricRegistryRejects(t *testing.T) {
	cases := []struct {
		name    string
		metrics []Metric
	}{
		{"empty key", []Metric{validMetric("")}},
		{"duplicate key", []Metric{validMetric("a"), validMetric("a")}},
		{"no projects param", []Metric{validMetric("a", func(m *Metric) { m.SQL = "SELECT 1 AS n" })}},
		{"undeclared param", []Metric{validMetric("a", func(m *Metric) { m.SQL = validMetricSQL + " AND 2 = @other" })}},
		{"negative timeout", []Metric{validMetric("a", func(m *Metric) { m.Timeout = -1 })}},
		{"timeout below one second", []Metric{validMetric("a", func(m *Metric) { m.Timeout = 500 * time.Millisecond })}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry, err := NewMetricRegistry(tc.metrics...)
			require.Error(t, err)
			require.Nil(t, registry)
		})
	}
}

func TestMetricRegistryAcceptsOptionalParams(t *testing.T) {
	sqlText := validMetricSQL + " AND NOW() < @to AND NOW() > @from AND 0 < @utc_offset_s AND 'x' REGEXP @prod_pattern"
	_, err := NewMetricRegistry(validMetric("a", func(m *Metric) { m.SQL = sqlText }))
	require.NoError(t, err)
}

func TestMetricRegistryStoredFilters(t *testing.T) {
	registry, err := NewMetricRegistry(
		validMetric("a", func(m *Metric) { m.Kind = models.KindStored }),
		validMetric("b"),
		validMetric("c", func(m *Metric) { m.Kind = models.KindStored }),
	)
	require.NoError(t, err)
	stored := registry.Stored()
	require.Len(t, stored, 2)
	require.Equal(t, models.MetricKey("a"), stored[0].Key)
	require.Equal(t, models.MetricKey("c"), stored[1].Key)
}

func TestNewMetricReaderRejectsNil(t *testing.T) {
	cases := []struct {
		name     string
		reader   *gorm.DB
		logger   log.Logger
		now      func() time.Time
		settings ProjectSettingsReader
	}{
		{"reader", nil, &recordingLogger{}, time.Now, &stubSettings{}},
		{"logger", &gorm.DB{}, nil, time.Now, &stubSettings{}},
		{"clock", &gorm.DB{}, &recordingLogger{}, nil, &stubSettings{}},
		{"settings", &gorm.DB{}, &recordingLogger{}, time.Now, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader, err := NewMetricReader(tc.reader, tc.logger, tc.now, tc.settings)
			require.Error(t, err)
			require.Nil(t, reader)
		})
	}
}

type stubSettings struct {
	mu     sync.Mutex
	stored StoredSettings
	err    errors.Error
	calls  []string
}

func (f *stubSettings) Get(project string) (StoredSettings, errors.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, project)
	return f.stored, f.err
}

// warnLogger records Info and Warn lines.
type warnLogger struct {
	recordingLogger
	warns []string
}

func (w *warnLogger) Warn(_ error, format string, a ...interface{}) {
	w.warns = append(w.warns, fmt.Sprintf(format, a...))
}

func settingsFor(zone string, envs ...string) StoredSettings {
	return StoredSettings{Settings: ProjectSettings{Timezone: zone, ProductionEnvironments: envs}}
}

// unreachableDB is a pool whose every connection attempt is refused.
func unreachableDB(t *testing.T) *gorm.DB {
	pool, err := sql.Open("mysql", "u:p@tcp(127.0.0.1:1)/none")
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	db, err := gorm.Open(mysqlDriver.New(mysqlDriver.Config{Conn: pool, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	require.NoError(t, err)
	return db
}

func TestMetricReaderRunLogsDuration(t *testing.T) {
	logger := &recordingLogger{}
	clk := &clock{now: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)}
	steps := 0
	now := func() time.Time {
		steps++
		if steps > 1 {
			clk.advance(75 * time.Millisecond)
		}
		return clk.Now()
	}
	reader, err := NewMetricReader(unreachableDB(t), logger, now, &stubSettings{})
	require.NoError(t, err)
	_, err = reader.Run(context.Background(), Metric{Key: "a", SQL: validMetricSQL}, "alpha", MetricWindow{})
	require.Error(t, err)
	require.Equal(t, []string{"insights query metric.a project=alpha took=75ms outcome=error"}, logger.recorded())
}

func TestMetricReaderRunRejectsBlankProject(t *testing.T) {
	reader, err := NewMetricReader(&gorm.DB{}, &recordingLogger{}, time.Now, &stubSettings{})
	require.NoError(t, err)
	_, err = reader.Run(context.Background(), Metric{Key: "a", SQL: validMetricSQL}, "  ", MetricWindow{})
	require.Error(t, err)
	require.Equal(t, errors.BadInput.GetHttpCode(), err.GetType().GetHttpCode())
}

func namedArgs(t *testing.T, args []interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(args))
	for _, arg := range args {
		named, ok := arg.(sql.NamedArg)
		require.True(t, ok)
		out[named.Name] = named.Value
	}
	return out
}

func TestMetricReaderBindsOnlyWhatTheSQLUses(t *testing.T) {
	from := time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		sqlText   string
		stored    StoredSettings
		want      map[string]interface{}
		wantReads int
	}{
		{"projects only", validMetricSQL, settingsFor("Asia/Karachi", "prod"), map[string]interface{}{"projects": []string{"alpha"}}, 0},
		{"window only", validMetricSQL + " AND @from < @to", settingsFor("Asia/Karachi", "prod"),
			map[string]interface{}{"projects": []string{"alpha"}, "from": from, "to": to}, 0},
		{"utc offset", validMetricSQL + " AND 0 < @utc_offset_s", settingsFor("Asia/Karachi", "prod"),
			map[string]interface{}{"projects": []string{"alpha"}, "utc_offset_s": 5 * 3600}, 1},
		{"utc offset follows the zone at the window end", validMetricSQL + " AND @to < @utc_offset_s", settingsFor("America/New_York", "prod"),
			map[string]interface{}{"projects": []string{"alpha"}, "to": to, "utc_offset_s": -5 * 3600}, 1},
		{"prod pattern", validMetricSQL + " AND 'x' REGEXP @prod_pattern", settingsFor("Asia/Karachi", "prod", "theology"),
			map[string]interface{}{"projects": []string{"alpha"}, "prod_pattern": "(^|[^a-z0-9])(?:prod|theology)"}, 1},
		{"both settings read once", validMetricSQL + " AND 0 < @utc_offset_s AND 'x' REGEXP @prod_pattern", settingsFor("Asia/Karachi", "prod"),
			map[string]interface{}{"projects": []string{"alpha"}, "utc_offset_s": 5 * 3600, "prod_pattern": "(^|[^a-z0-9])(?:prod)"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := &stubSettings{stored: tc.stored}
			reader, err := NewMetricReader(&gorm.DB{}, &warnLogger{}, time.Now, settings)
			require.NoError(t, err)
			args, err := reader.bindArgs(Metric{Key: "a", SQL: tc.sqlText}, "alpha", MetricWindow{From: from, To: to})
			require.NoError(t, err)
			require.Equal(t, tc.want, namedArgs(t, args))
			require.Len(t, settings.calls, tc.wantReads)
		})
	}
}

func TestMetricReaderFallsBackFromAnInvalidStoredZone(t *testing.T) {
	logger := &warnLogger{}
	to := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	reader, err := NewMetricReader(&gorm.DB{}, logger, time.Now, &stubSettings{stored: settingsFor("Mars/Olympus", "prod")})
	require.NoError(t, err)
	args, err := reader.bindArgs(Metric{Key: "a", SQL: validMetricSQL + " AND 0 < @utc_offset_s"}, "alpha", MetricWindow{To: to})
	require.NoError(t, err)
	require.Equal(t, 5*3600, namedArgs(t, args)["utc_offset_s"])
	require.Len(t, logger.warns, 1)
	require.Contains(t, logger.warns[0], "alpha")
	require.Contains(t, logger.warns[0], DefaultTimezone)
}

func TestMetricReaderReturnsSettingsErrors(t *testing.T) {
	settings := &stubSettings{err: errors.Default.New("settings store is down")}
	reader, err := NewMetricReader(&gorm.DB{}, &warnLogger{}, time.Now, settings)
	require.NoError(t, err)
	_, err = reader.bindArgs(Metric{Key: "a", SQL: validMetricSQL + " AND 'x' REGEXP @prod_pattern"}, "alpha", MetricWindow{})
	require.Error(t, err)
}

func TestMetricColumnsMustMatchTheContract(t *testing.T) {
	cases := []struct {
		name   string
		extras []string
		cols   []string
		ok     bool
	}{
		{"contract only", nil, []string{"value", "n", "numerator", "denominator"}, true},
		{"with extras", []string{"p85_h", "p"}, []string{"value", "n", "numerator", "denominator", "p85_h", "p"}, true},
		{"extra missing", []string{"p85_h"}, []string{"value", "n", "numerator", "denominator"}, false},
		{"undeclared extra", nil, []string{"value", "n", "numerator", "denominator", "p85_h"}, false},
		{"wrong order", nil, []string{"n", "value", "numerator", "denominator"}, false},
		{"extras out of order", []string{"a", "b"}, []string{"value", "n", "numerator", "denominator", "b", "a"}, false},
		{"missing denominator", nil, []string{"value", "n", "numerator"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkColumns(Metric{Key: "a", Extras: tc.extras}, tc.cols)
			if tc.ok {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			require.Contains(t, err.Error(), "metric.a")
			require.Contains(t, err.Error(), strings.Join(tc.cols, ","))
		})
	}
}

func fragmentFS(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys["sql/metrics/fragments/"+name+".sql"] = &fstest.MapFile{Data: []byte(body)}
	}
	return fsys
}

func TestExpandIncludes(t *testing.T) {
	fsys := fragmentFS(map[string]string{
		"one": "one AS (SELECT 1)\n",
		"two": "two AS (\n  SELECT 2\n)",
	})
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"no include", "SELECT 1", "SELECT 1"},
		{"one include", "WITH\n-- include: one\nSELECT 1", "WITH\none AS (SELECT 1)\nSELECT 1"},
		{"two includes", "WITH\n-- include: one\n,\n-- include: two\nSELECT 1", "WITH\none AS (SELECT 1)\n,\ntwo AS (\n  SELECT 2\n)\nSELECT 1"},
		{"same include twice", "-- include: one\n-- include: one", "one AS (SELECT 1)\none AS (SELECT 1)"},
		{"indented marker is a plain comment", "SELECT 1 -- include: one", "SELECT 1 -- include: one"},
		{"other comments stay", "-- note\nSELECT 1", "-- note\nSELECT 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, expandIncludes(tc.in, fsys))
		})
	}
}

func TestExpandIncludesPanicsOnBadInput(t *testing.T) {
	fsys := fragmentFS(map[string]string{
		"nested":   "-- include: one\n",
		"one":      "one AS (SELECT 1)",
		"trailing": "x AS (SELECT 1),\n",
	})
	cases := []struct {
		name string
		in   string
	}{
		{"unknown fragment", "-- include: missing"},
		{"nested include", "-- include: nested"},
		{"trailing comma", "-- include: trailing"},
		{"malformed marker", "  -- include: one"},
		{"empty name", "-- include: "},
		{"bad name", "-- include: ../one"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Panics(t, func() { expandIncludes(tc.in, fsys) })
		})
	}
}

func TestDefaultMetricsPredictabilitySustainabilityAndAIDefinitions(t *testing.T) {
	type def struct {
		axis      models.Axis
		unit      string
		direction int
		anchors   [4]float64
		weight    float64
		window    int
		minN      int64
		kind      models.Kind
		gates     []models.Gate
	}
	pred, sus, ai := models.AxisPredictability, models.AxisSustainability, models.AxisAILeverage
	scrum, team := []models.Gate{models.GateScrumOnly}, []models.Gate{models.GateTeamSize}
	zero := [4]float64{}
	want := map[models.MetricKey]def{
		models.MetricSprintCompletionPct:    {pred, "percent", 1, [4]float64{95, 85, 70, 50}, 1.0, 90, 3, models.KindWindow, scrum},
		models.MetricThroughputStability:    {pred, "ratio", 1, [4]float64{0.85, 0.70, 0.50, 0.30}, 1.0, 56, 6, models.KindWindow, nil},
		models.MetricVelocityStability:      {pred, "ratio", 1, [4]float64{0.85, 0.70, 0.50, 0.30}, 0.5, 90, 3, models.KindWindow, scrum},
		models.MetricScopeChurn:             {pred, "ratio", -1, [4]float64{0.05, 0.15, 0.30, 0.50}, 0.75, 90, 3, models.KindWindow, scrum},
		models.MetricSleAttainment:          {pred, "ratio", 1, [4]float64{0.85, 0.75, 0.60, 0.40}, 1.0, 28, 10, models.KindWindow, nil},
		models.MetricDueDateHitRate:         {pred, "ratio", 1, [4]float64{0.90, 0.80, 0.65, 0.45}, 0.75, 28, 10, models.KindWindow, nil},
		models.MetricCycleTimeSpread:        {pred, "ratio", -1, [4]float64{2, 3, 5, 8}, 1.0, 90, 20, models.KindWindow, nil},
		models.MetricKnowledgeConcentration: {sus, "ratio", -1, [4]float64{0.15, 0.30, 0.50, 0.70}, 1.0, 180, 3, models.KindWindow, team},
		models.MetricAfterhoursShare:        {sus, "ratio", -1, [4]float64{0.05, 0.12, 0.25, 0.40}, 1.0, 28, 20, models.KindWindow, nil},
		models.MetricCommitSpreadShare:      {sus, "ratio", 1, [4]float64{0.35, 0.25, 0.15, 0.08}, 1.0, 90, 20, models.KindWindow, team},
		models.MetricReviewSpreadShare:      {sus, "ratio", 1, [4]float64{0.35, 0.25, 0.15, 0.08}, 0.75, 90, 20, models.KindWindow, team},
		models.MetricGuardrailCoverage:      {models.AxisCIHealth, "ratio", 1, [4]float64{1.0, 0.75, 0.50, 0.25}, 0.75, 0, 1, models.KindRebuilt, []models.Gate{models.GateAWSOnly}},
		models.MetricAiPrShare:              {ai, "ratio", 0, zero, 0, 28, 10, models.KindWindow, nil},
		models.MetricAiAdoptionPct:          {ai, "percent", 0, zero, 0, 28, 5, models.KindWindow, nil},
		models.MetricAiEditAcceptRate:       {ai, "ratio", 1, [4]float64{0.85, 0.70, 0.55, 0.40}, 1.0, 28, 50, models.KindWindow, nil},
		models.MetricAiCostPerMergedPr:      {ai, "USD", -1, [4]float64{5, 15, 40, 100}, 0.75, 28, 10, models.KindWindow, nil},
		models.MetricAiCacheHitRatio:        {ai, "ratio", 1, [4]float64{0.97, 0.93, 0.85, 0.70}, 0.5, 28, 20, models.KindWindow, nil},
		models.MetricAiUnmappedRepoShare:    {ai, "ratio", -1, [4]float64{0.05, 0.15, 0.30, 0.50}, 0.75, 28, 20, models.KindWindow, []models.Gate{models.GateNeedsRepoURL}},
		models.MetricMcpErrorRate:           {ai, "ratio", -1, [4]float64{0.01, 0.03, 0.08, 0.20}, 0.5, 28, 50, models.KindWindow, nil},
		models.MetricAiLeadTimeRatio:        {ai, "ratio", -1, [4]float64{0.80, 1.00, 1.20, 1.50}, 1.0, 28, 10, models.KindWindow, nil},
		models.MetricAiDefectRatio:          {ai, "ratio", -1, [4]float64{0.80, 1.00, 1.25, 1.60}, 1.0, 28, 10, models.KindWindow, nil},
		models.MetricAiQualityDelta:         {ai, "ratio", -1, [4]float64{1.0, 1.25, 1.6, 2.2}, 1.0, 28, 10, models.KindWindow, nil},
	}
	for _, metric := range DefaultMetrics() {
		w, ok := want[metric.Key]
		if !ok {
			continue
		}
		got := def{metric.Axis, metric.Unit, metric.Direction, metric.Anchors, metric.Weight, metric.WindowDays, metric.MinN, metric.Kind, metric.Gates}
		require.Equal(t, w, got, metric.Key)
		require.NotEmpty(t, metric.Formula, metric.Key)
		require.NotEmpty(t, metric.Source, metric.Key)
		require.Empty(t, metric.Extras, metric.Key)
		delete(want, metric.Key)
	}
	require.Empty(t, want)
}

func TestGuardrailCoverageFormulaSaysTheOrderIsNotChecked(t *testing.T) {
	for _, metric := range DefaultMetrics() {
		if metric.Key == models.MetricGuardrailCoverage {
			require.Contains(t, metric.Formula, "order")
			return
		}
	}
	require.FailNow(t, "guardrail_coverage is not registered")
}

func TestDefaultFactsDefinitions(t *testing.T) {
	type def struct {
		window int
		extras []string
	}
	want := map[models.MetricKey]def{
		models.FactContributors:       {90, nil},
		models.FactSprintsPresent:     {90, nil},
		models.FactPrsPerDeploy:       {28, nil},
		models.FactActivity:           {28, []string{"commits", "prs", "ci", "deploys", "issues", "prompts"}},
		models.FactCiOnAws:            {0, nil},
		models.FactPromptsWithRepoURL: {28, nil},
	}
	facts := DefaultFacts()
	require.Len(t, facts, len(want))
	for _, fact := range facts {
		w, ok := want[fact.Key]
		require.True(t, ok, fact.Key)
		require.Equal(t, models.KindFact, fact.Kind, fact.Key)
		require.Equal(t, models.QueryID("fact."+string(fact.Key)), fact.ID())
		require.Equal(t, w.window, fact.WindowDays, fact.Key)
		require.Equal(t, w.extras, fact.Extras, fact.Key)
		require.Empty(t, fact.Axis, fact.Key)
		require.Zero(t, fact.Direction, fact.Key)
		require.Zero(t, fact.Weight, fact.Key)
		require.Zero(t, fact.Anchors, fact.Key)
		require.Empty(t, fact.Gates, fact.Key)
		require.Zero(t, fact.MinN, fact.Key)
		require.NotEmpty(t, fact.Label, fact.Key)
		require.NotEmpty(t, fact.Formula, fact.Key)
		if fact.Key == models.FactActivity {
			require.Equal(t, 30*time.Second, fact.Timeout, "activity runs at every window end and needs more than the default")
		} else {
			require.Zero(t, fact.Timeout, fact.Key)
		}
		require.NotEmpty(t, fact.Source, fact.Key)
		delete(want, fact.Key)
	}
	require.Empty(t, want)
}

// validFact is a definition that passes fact validation; mutate adjusts it.
func validFact(key models.MetricKey, mutate ...func(*Metric)) Metric {
	fact := Metric{
		Key: key, SQL: validMetricSQL, Label: "Label", Unit: "count", WindowDays: 28,
		Kind: models.KindFact, Formula: "A sentence.", Source: "commits",
	}
	for _, fn := range mutate {
		fn(&fact)
	}
	return fact
}

func TestNewMetricRegistryRejectsBadFacts(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Metric)
		reason string
	}{
		{"with an axis", func(m *Metric) { m.Axis = models.AxisFlow }, "axis"},
		{"with a direction", func(m *Metric) { m.Direction = 1 }, "direction"},
		{"with a weight", func(m *Metric) { m.Weight = 1 }, "weight"},
		{"with anchors", func(m *Metric) { m.Anchors = [4]float64{4, 3, 2, 1} }, "anchors"},
		{"with a gate", func(m *Metric) { m.Gates = []models.Gate{models.GateTeamSize} }, "gate"},
		{"with a min n", func(m *Metric) { m.MinN = 1 }, "min n"},
		{"negative window", func(m *Metric) { m.WindowDays = -1 }, "window"},
		{"duplicate extras", func(m *Metric) { m.Extras = []string{"a", "a"} }, "extra"},
		{"extra named value", func(m *Metric) { m.Extras = []string{"value"} }, "extra"},
		{"empty formula", func(m *Metric) { m.Formula = "" }, "formula"},
		{"empty source", func(m *Metric) { m.Source = "" }, "source"},
		{"empty label", func(m *Metric) { m.Label = "" }, "label"},
		{"negative timeout", func(m *Metric) { m.Timeout = -1 }, "timeout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry, err := NewMetricRegistry(validFact("a", tc.mutate))
			require.Error(t, err)
			require.Nil(t, registry)
			require.Contains(t, err.Error(), "fact.a")
			require.Contains(t, err.Error(), tc.reason)
		})
	}
}

func TestNewMetricRegistryAcceptsFacts(t *testing.T) {
	_, err := NewMetricRegistry(
		validFact("a"),
		validFact("b", func(m *Metric) { m.WindowDays = 0 }),
		validFact("c", func(m *Metric) { m.Extras = []string{"commits", "prs"} }),
	)
	require.NoError(t, err)
}

func TestMetricAndFactIDs(t *testing.T) {
	require.Equal(t, models.QueryID("metric.a"), validMetric("a").ID())
	require.Equal(t, models.QueryID("fact.a"), validFact("a").ID())
}

func TestMetricRegistryKeepsIDsUniqueAcrossMetricsAndFacts(t *testing.T) {
	_, err := NewMetricRegistry(validMetric("a"), validFact("a"))
	require.NoError(t, err, "a metric and a fact with one key have different ids")
	_, err = NewMetricRegistry(validFact("a"), validFact("a"))
	require.Error(t, err)

	_, err = NewMetricRegistry(append(DefaultMetrics(), DefaultFacts()...)...)
	require.NoError(t, err)
}

func TestMetricRegistryStoredExcludesFacts(t *testing.T) {
	registry, err := NewMetricRegistry(
		validMetric("a", func(m *Metric) { m.Kind = models.KindStored }),
		validFact("b"),
		validMetric("c"),
	)
	require.NoError(t, err)
	stored := registry.Stored()
	require.Len(t, stored, 1)
	require.Equal(t, models.MetricKey("a"), stored[0].Key)
}
