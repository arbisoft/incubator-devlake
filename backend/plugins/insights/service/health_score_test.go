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
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
)

func fp(v float64) *float64 { return &v }

func goodFacts() GateFacts {
	return GateFacts{
		Contributors:       fp(10),
		SprintsPresent:     fp(1),
		PrsPerDeploy:       fp(5),
		CiOnAws:            fp(1),
		PromptsWithRepoURL: fp(1),
		Activity:           Activity{Commits: 100, Prs: 50, Ci: 10, Deploys: 5, Issues: 20, Prompts: 10, Known: true},
	}
}

func okResult(v float64, n int64) MetricResult {
	return MetricResult{Row: models.MetricRow{Value: fp(v), N: n}, State: MetricStateOK, Facts: goodFacts()}
}

func testMetric(key models.MetricKey, axis models.Axis, direction int, weight float64, gates ...models.Gate) Metric {
	anchors := [4]float64{100, 80, 60, 40}
	if direction < 0 {
		anchors = [4]float64{10, 20, 30, 40}
	}
	if direction == 0 {
		anchors = [4]float64{}
	}
	return Metric{Key: key, Axis: axis, Direction: direction, Anchors: anchors, Weight: weight, Gates: gates}
}

// axisMetrics is one higher-is-better metric on each axis.
func axisMetrics() []Metric {
	metrics := make([]Metric, 0, len(models.Axes()))
	for _, axis := range models.Axes() {
		metrics = append(metrics, testMetric(models.MetricKey("m_"+string(axis)), axis, 1, 1))
	}
	return metrics
}

type results = map[models.MetricKey]MetricResult

func score(metrics []Metric, settings ScoringSettings, current, previous results) HealthScores {
	return Score(metrics, settings, current, previous, goodFacts())
}

func axisOf(t *testing.T, hs HealthScores, axis models.Axis) AxisScore {
	for _, a := range hs.Axes {
		if a.Axis == axis {
			return a
		}
	}
	require.FailNow(t, "axis missing", string(axis))
	return AxisScore{}
}

func metricOf(t *testing.T, a AxisScore, key models.MetricKey) MetricScore {
	for _, m := range a.Metrics {
		if m.Key == key {
			return m
		}
	}
	require.FailNow(t, "metric missing", string(key))
	return MetricScore{}
}

func TestAnchorScore(t *testing.T) {
	cases := []struct {
		name      string
		direction int
		anchors   [4]float64
		value     float64
		want      float64
	}{
		{"higher: beyond elite", 1, [4]float64{100, 80, 60, 40}, 150, 100},
		{"higher: at elite", 1, [4]float64{100, 80, 60, 40}, 100, 100},
		{"higher: between elite and high", 1, [4]float64{100, 80, 60, 40}, 90, 90},
		{"higher: at high", 1, [4]float64{100, 80, 60, 40}, 80, 80},
		{"higher: between high and medium", 1, [4]float64{100, 80, 60, 40}, 70, 67.5},
		{"higher: at medium", 1, [4]float64{100, 80, 60, 40}, 60, 55},
		{"higher: between medium and low", 1, [4]float64{100, 80, 60, 40}, 50, 40},
		{"higher: at low", 1, [4]float64{100, 80, 60, 40}, 40, 25},
		{"higher: below low", 1, [4]float64{100, 80, 60, 40}, 30, 12.5},
		{"higher: far below low clamps to zero", 1, [4]float64{100, 80, 60, 40}, -50, 0},
		{"lower: beyond elite", -1, [4]float64{10, 20, 30, 40}, 5, 100},
		{"lower: at elite", -1, [4]float64{10, 20, 30, 40}, 10, 100},
		{"lower: between elite and high", -1, [4]float64{10, 20, 30, 40}, 15, 90},
		{"lower: at high", -1, [4]float64{10, 20, 30, 40}, 20, 80},
		{"lower: between high and medium", -1, [4]float64{10, 20, 30, 40}, 25, 67.5},
		{"lower: at medium", -1, [4]float64{10, 20, 30, 40}, 30, 55},
		{"lower: between medium and low", -1, [4]float64{10, 20, 30, 40}, 35, 40},
		{"lower: at low", -1, [4]float64{10, 20, 30, 40}, 40, 25},
		{"lower: below low", -1, [4]float64{10, 20, 30, 40}, 45, 12.5},
		{"lower: far below low clamps to zero", -1, [4]float64{10, 20, 30, 40}, 90, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.InDelta(t, tc.want, anchorScore(tc.direction, tc.anchors, tc.value), 1e-9)
		})
	}
}

func TestBandFor(t *testing.T) {
	cases := []struct {
		score float64
		want  Band
	}{
		{100, BandElite}, {99.9, BandHigh}, {80, BandHigh}, {79.9, BandMedium}, {55, BandMedium}, {54.9, BandLow}, {0, BandLow},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.score), func(t *testing.T) { require.Equal(t, tc.want, bandFor(tc.score)) })
	}
}

func TestAxisBandUsesTheShownScore(t *testing.T) {
	metrics := []Metric{testMetric("m", models.AxisThroughput, 1, 1)}
	hs := score(metrics, DefaultScoringSettings(metrics), results{"m": okResult(79.976, 20)}, nil)
	axis := axisOf(t, hs, models.AxisThroughput)
	require.InDelta(t, 79.97, *axis.Score, 0.001)
	require.Equal(t, BandHigh, axis.Band)
}

func TestLiveness(t *testing.T) {
	cases := []struct {
		name     string
		activity Activity
		want     Liveness
	}{
		{"unknown", Activity{}, LivenessUnknown},
		{"dormant", Activity{Known: true}, LivenessDormant},
		{"in flight", Activity{Known: true, Prompts: 3, Issues: 4}, LivenessInFlightNotLanding},
		{"planning only", Activity{Known: true, Issues: 4}, LivenessPlanningOnly},
		{"shipping untracked", Activity{Known: true, Commits: 900, Prs: 90}, LivenessShippingUntracked},
		{"low", Activity{Known: true, Commits: 4, Prs: 1, Issues: 2}, LivenessLow},
		{"commits at the threshold are not low", Activity{Known: true, Commits: 5, Prs: 1, Issues: 2}, LivenessActive},
		{"prs at the threshold are not low", Activity{Known: true, Commits: 4, Prs: 2, Issues: 2}, LivenessActive},
		{"active", Activity{Known: true, Commits: 50, Prs: 20, Issues: 9}, LivenessActive},
		{"only pipelines and deploys is low", Activity{Known: true, Ci: 3, Deploys: 1}, LivenessLow},
		{"prs without commits is active", Activity{Known: true, Prs: 4, Issues: 1}, LivenessActive},
	}
	metrics := axisMetrics()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hs := Score(metrics, DefaultScoringSettings(metrics), nil, nil, GateFacts{Activity: tc.activity})
			require.Equal(t, tc.want, hs.Liveness)
		})
	}
}

func TestLivenessUsesTheLowActivityThresholds(t *testing.T) {
	metrics := axisMetrics()
	settings := DefaultScoringSettings(metrics)
	settings.Thresholds[models.ThresholdLowActivityCommits] = 50
	hs := Score(metrics, settings, nil, nil, GateFacts{Activity: Activity{Known: true, Commits: 20, Prs: 1, Issues: 1}})
	require.Equal(t, LivenessLow, hs.Liveness)
}

func TestGates(t *testing.T) {
	cases := []struct {
		name       string
		gates      []models.Gate
		mutate     func(r *MetricResult)
		minN       int64
		wantType   GateType
		wantReason string
		incomplete bool
	}{
		{name: "no gate"},
		{name: "timed out", mutate: func(r *MetricResult) { r.State = MetricStateTimedOut; r.Row.Value = nil }, wantType: GateNoData, wantReason: "timed out", incomplete: true},
		{name: "error", mutate: func(r *MetricResult) { r.State = MetricStateError; r.Err = "boom"; r.Row.Value = nil }, wantType: GateNoData, wantReason: "query failed", incomplete: true},
		{name: "dormant", mutate: func(r *MetricResult) { r.Facts.Activity = Activity{Known: true} }, wantType: GateInsufficient, wantReason: "no activity in the window"},
		{name: "dormant needs known activity", mutate: func(r *MetricResult) { r.Facts.Activity = Activity{} }, incomplete: true},
		{name: "scrum only without sprints", gates: []models.Gate{models.GateScrumOnly}, mutate: func(r *MetricResult) { r.Facts.SprintsPresent = fp(0) }, wantType: GateNA, wantReason: "no sprints"},
		{name: "scrum only with sprints", gates: []models.Gate{models.GateScrumOnly}},
		{name: "aws only off aws", gates: []models.Gate{models.GateAWSOnly}, mutate: func(r *MetricResult) { r.Facts.CiOnAws = fp(0) }, wantType: GateNA, wantReason: "CI is not on AWS"},
		{name: "team size below", gates: []models.Gate{models.GateTeamSize}, mutate: func(r *MetricResult) { r.Facts.Contributors = fp(5) }, wantType: GateNA, wantReason: "fewer than 6 contributors"},
		{name: "team size at threshold", gates: []models.Gate{models.GateTeamSize}, mutate: func(r *MetricResult) { r.Facts.Contributors = fp(6) }},
		{name: "batch below", gates: []models.Gate{models.GateBatch}, mutate: func(r *MetricResult) { r.Facts.PrsPerDeploy = fp(1.4) }, wantType: GateNA, wantReason: "fewer than 1.5 PRs per deploy"},
		{name: "batch at threshold", gates: []models.Gate{models.GateBatch}, mutate: func(r *MetricResult) { r.Facts.PrsPerDeploy = fp(1.5) }},
		{name: "batch nil is unavailable", gates: []models.Gate{models.GateBatch}, mutate: func(r *MetricResult) { r.Facts.PrsPerDeploy = nil }, wantType: GateNoData, wantReason: "gate fact unavailable", incomplete: true},
		{name: "needs repo url without prompts", gates: []models.Gate{models.GateNeedsRepoURL}, mutate: func(r *MetricResult) { r.Facts.PromptsWithRepoURL = fp(0) }, wantType: GateInsufficient, wantReason: "no prompt carries a repo URL"},
		{name: "nil value", mutate: func(r *MetricResult) { r.Row.Value = nil }, wantType: GateNoData, wantReason: "no data"},
		{name: "n below the minimum", minN: 10, mutate: func(r *MetricResult) { r.Row.N = 9 }, wantType: GateInsufficient, wantReason: "fewer than 10 samples"},
		{name: "n at the minimum", minN: 10, mutate: func(r *MetricResult) { r.Row.N = 10 }},
		{
			name: "dormant beats scrum only", gates: []models.Gate{models.GateScrumOnly},
			mutate:   func(r *MetricResult) { r.Facts.Activity = Activity{Known: true}; r.Facts.SprintsPresent = fp(0) },
			wantType: GateInsufficient, wantReason: "no activity in the window",
		},
		{
			name: "scrum only beats aws only", gates: []models.Gate{models.GateAWSOnly, models.GateScrumOnly},
			mutate:   func(r *MetricResult) { r.Facts.SprintsPresent = fp(0); r.Facts.CiOnAws = fp(0) },
			wantType: GateNA, wantReason: "no sprints",
		},
		{
			name: "aws only beats team size", gates: []models.Gate{models.GateTeamSize, models.GateAWSOnly},
			mutate:   func(r *MetricResult) { r.Facts.CiOnAws = fp(0); r.Facts.Contributors = fp(1) },
			wantType: GateNA, wantReason: "CI is not on AWS",
		},
		{
			name: "team size beats batch", gates: []models.Gate{models.GateBatch, models.GateTeamSize},
			mutate:   func(r *MetricResult) { r.Facts.Contributors = fp(1); r.Facts.PrsPerDeploy = fp(1) },
			wantType: GateNA, wantReason: "fewer than 6 contributors",
		},
		{
			name: "batch beats needs repo url", gates: []models.Gate{models.GateNeedsRepoURL, models.GateBatch},
			mutate:   func(r *MetricResult) { r.Facts.PrsPerDeploy = fp(1); r.Facts.PromptsWithRepoURL = fp(0) },
			wantType: GateNA, wantReason: "fewer than 1.5 PRs per deploy",
		},
		{
			name: "needs repo url beats nil value", gates: []models.Gate{models.GateNeedsRepoURL},
			mutate:   func(r *MetricResult) { r.Facts.PromptsWithRepoURL = fp(0); r.Row.Value = nil },
			wantType: GateInsufficient, wantReason: "no prompt carries a repo URL",
		},
		{
			name: "nil value beats a low n", minN: 10,
			mutate:   func(r *MetricResult) { r.Row.Value = nil; r.Row.N = 1 },
			wantType: GateNoData, wantReason: "no data",
		},
		{
			name: "a timeout beats dormant",
			mutate: func(r *MetricResult) {
				r.State = MetricStateTimedOut
				r.Row.Value = nil
				r.Facts.Activity = Activity{Known: true}
			},
			wantType: GateNoData, wantReason: "timed out", incomplete: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			metric := testMetric("m", models.AxisThroughput, 1, 1, tc.gates...)
			metric.MinN = tc.minN
			result := okResult(90, 20)
			if tc.mutate != nil {
				tc.mutate(&result)
			}
			hs := score([]Metric{metric}, DefaultScoringSettings([]Metric{metric}), results{"m": result}, nil)
			axis := axisOf(t, hs, models.AxisThroughput)
			got := metricOf(t, axis, "m").Current
			require.Equal(t, tc.incomplete, axis.Incomplete)
			if tc.wantType == "" {
				require.Nil(t, got.Gate)
				require.NotNil(t, got.Score)
				return
			}
			require.NotNil(t, got.Gate)
			require.Equal(t, GateOutcome{Type: tc.wantType, Reason: tc.wantReason}, *got.Gate)
			require.Nil(t, got.Score)
		})
	}
}

func TestNilGateFactIsUnavailable(t *testing.T) {
	cases := []struct {
		name   string
		gate   models.Gate
		mutate func(f *GateFacts)
	}{
		{"scrum only", models.GateScrumOnly, func(f *GateFacts) { f.SprintsPresent = nil }},
		{"aws only", models.GateAWSOnly, func(f *GateFacts) { f.CiOnAws = nil }},
		{"team size", models.GateTeamSize, func(f *GateFacts) { f.Contributors = nil }},
		{"needs repo url", models.GateNeedsRepoURL, func(f *GateFacts) { f.PromptsWithRepoURL = nil }},
		{"batch is unavailable", models.GateBatch, func(f *GateFacts) { f.PrsPerDeploy = nil }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			metric := testMetric("m", models.AxisThroughput, 1, 1, tc.gate)
			result := okResult(90, 20)
			tc.mutate(&result.Facts)
			hs := score([]Metric{metric}, DefaultScoringSettings([]Metric{metric}), results{"m": result}, nil)
			axis := axisOf(t, hs, models.AxisThroughput)
			gate := metricOf(t, axis, "m").Current.Gate
			require.Equal(t, &GateOutcome{Type: GateNoData, Reason: "gate fact unavailable"}, gate)
			require.True(t, axis.Incomplete)
		})
	}
}

func TestMissingResultIsNoData(t *testing.T) {
	metric := testMetric("m", models.AxisThroughput, 1, 1)
	hs := score([]Metric{metric}, DefaultScoringSettings([]Metric{metric}), results{}, nil)
	got := metricOf(t, axisOf(t, hs, models.AxisThroughput), "m").Current
	require.Equal(t, &GateOutcome{Type: GateNoData, Reason: "no result"}, got.Gate)
}

func TestGateEffectOnCoverage(t *testing.T) {
	cases := []struct {
		name         string
		gate         models.Gate
		mutate       func(r *MetricResult)
		wantCoverage float64
	}{
		{"na leaves the applicable weight", models.GateScrumOnly, func(r *MetricResult) { r.Facts.SprintsPresent = fp(0) }, 1},
		{"insufficient counts against it", models.GateNeedsRepoURL, func(r *MetricResult) { r.Facts.PromptsWithRepoURL = fp(0) }, 0.5},
		{"no data counts against it", "", func(r *MetricResult) { r.Row.Value = nil }, 0.5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gates []models.Gate
			if tc.gate != "" {
				gates = append(gates, tc.gate)
			}
			metrics := []Metric{testMetric("a", models.AxisThroughput, 1, 1), testMetric("b", models.AxisThroughput, 1, 1, gates...)}
			gated := okResult(90, 20)
			tc.mutate(&gated)
			hs := score(metrics, DefaultScoringSettings(metrics), results{"a": okResult(90, 20), "b": gated}, nil)
			axis := axisOf(t, hs, models.AxisThroughput)
			require.InDelta(t, tc.wantCoverage, axis.Coverage, 1e-9)
			require.False(t, axis.Suppressed)
			require.InDelta(t, 90, *axis.Score, 1e-9)
		})
	}
}

func TestResultStatesMarkTheAxisIncomplete(t *testing.T) {
	for _, state := range []MetricState{MetricStateTimedOut, MetricStateError} {
		t.Run(string(state), func(t *testing.T) {
			metrics := []Metric{testMetric("a", models.AxisThroughput, 1, 1), testMetric("b", models.AxisThroughput, 1, 1)}
			failed := MetricResult{State: state, Err: "boom", Facts: goodFacts()}
			hs := score(metrics, DefaultScoringSettings(metrics), results{"a": okResult(90, 20), "b": failed}, nil)
			axis := axisOf(t, hs, models.AxisThroughput)
			require.True(t, axis.Incomplete)
			got := metricOf(t, axis, "b").Current
			require.Equal(t, state, got.State)
			require.Equal(t, "boom", got.Err)
			require.InDelta(t, 0.5, axis.Coverage, 1e-9)

			clean := score(metrics, DefaultScoringSettings(metrics), results{"a": okResult(90, 20), "b": okResult(90, 20)}, nil)
			require.False(t, axisOf(t, clean, models.AxisThroughput).Incomplete)
		})
	}
}

func TestPreviousPeriodFailureMarksTheAxisIncomplete(t *testing.T) {
	metrics := []Metric{testMetric("a", models.AxisThroughput, 1, 1)}
	previous := results{"a": {State: MetricStateTimedOut, Facts: goodFacts()}}
	hs := score(metrics, DefaultScoringSettings(metrics), results{"a": okResult(90, 20)}, previous)
	require.True(t, axisOf(t, hs, models.AxisThroughput).Incomplete)
}

func TestAxisSuppression(t *testing.T) {
	cases := []struct {
		name       string
		scoredW    float64
		gatedW     float64
		suppressed bool
		reason     string
	}{
		{"49 percent coverage", 49, 51, true, "coverage 49% < 50% of applicable weight"},
		{"50 percent coverage", 50, 50, false, ""},
		{"nothing scored", 0, 0, true, "no metric scores"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var metrics []Metric
			current := results{}
			if tc.scoredW > 0 {
				metrics = append(metrics, testMetric("a", models.AxisThroughput, 1, tc.scoredW))
				current["a"] = okResult(90, 20)
			}
			if tc.gatedW > 0 {
				metrics = append(metrics, testMetric("b", models.AxisThroughput, 1, tc.gatedW))
				gated := okResult(90, 20)
				gated.Row.Value = nil
				current["b"] = gated
			}
			if len(metrics) == 0 {
				metrics = append(metrics, testMetric("a", models.AxisThroughput, 1, 1))
				gated := okResult(90, 20)
				gated.Row.Value = nil
				current["a"] = gated
			}
			hs := score(metrics, DefaultScoringSettings(metrics), current, nil)
			axis := axisOf(t, hs, models.AxisThroughput)
			require.Equal(t, tc.suppressed, axis.Suppressed)
			require.Equal(t, tc.reason, axis.SuppressedReason)
			if tc.suppressed {
				require.Nil(t, axis.Score)
				require.Nil(t, axis.Change)
			} else {
				require.NotNil(t, axis.Score)
			}
		})
	}
}

func TestOverallNeedsFiveAxes(t *testing.T) {
	metrics := axisMetrics()
	axes := models.Axes()
	cases := []struct {
		name   string
		scored int
		reason string
	}{
		{"four axes", 4, "4 of 8 axes scored"},
		{"five axes", 5, ""},
		{"eight axes", 8, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := results{}
			for _, axis := range axes[:tc.scored] {
				current[models.MetricKey("m_"+string(axis))] = okResult(100, 20)
			}
			hs := score(metrics, DefaultScoringSettings(metrics), current, nil)
			require.Equal(t, tc.scored, hs.Overall.AxesScored)
			require.Equal(t, tc.reason, hs.Overall.SuppressedReason)
			if tc.reason == "" {
				require.InDelta(t, 100, *hs.Overall.Score, 1e-9)
			} else {
				require.Nil(t, hs.Overall.Score)
			}
		})
	}
}

func eightAxisResults(values map[models.Axis]float64) results {
	out := results{}
	for axis, v := range values {
		out[models.MetricKey("m_"+string(axis))] = okResult(v, 20)
	}
	return out
}

var sampleValues = map[models.Axis]float64{
	models.AxisThroughput: 100, models.AxisStability: 90, models.AxisQuality: 80, models.AxisCIHealth: 70,
	models.AxisFlow: 60, models.AxisPredictability: 50, models.AxisSustainability: 40, models.AxisAILeverage: 100,
}

func TestOverallIsTheAxisWeightedMean(t *testing.T) {
	metrics := axisMetrics()
	hs := score(metrics, DefaultScoringSettings(metrics), eightAxisResults(sampleValues), nil)
	want := (100 + 1.25*90 + 1.25*80 + 67.5 + 55 + 0.75*40 + 25 + 100) / 8.25
	require.InDelta(t, want, *hs.Overall.Score, 1e-9)
	require.Equal(t, 8, hs.Overall.AxesScored)
	require.Equal(t, BandElite, axisOf(t, hs, models.AxisThroughput).Band)
	require.Equal(t, BandLow, axisOf(t, hs, models.AxisSustainability).Band)
}

func TestChangeCountsOnlyMetricsScoredInBothPeriods(t *testing.T) {
	metrics := []Metric{
		testMetric("a", models.AxisThroughput, 1, 1),
		testMetric("b", models.AxisThroughput, 1, 1),
		testMetric("c", models.AxisThroughput, 1, 1),
	}
	current := results{"a": okResult(100, 20), "b": okResult(60, 20), "c": okResult(40, 20)}
	missing := okResult(0, 20)
	missing.Row.Value = nil
	previous := results{"a": okResult(80, 20), "b": okResult(50, 20), "c": missing}
	hs := score(metrics, DefaultScoringSettings(metrics), current, previous)
	axis := axisOf(t, hs, models.AxisThroughput)
	require.Equal(t, []models.MetricKey{"a", "b"}, axis.ComparableMetrics)
	require.InDelta(t, (100+55)/2.0-(80+40)/2.0, *axis.Change, 1e-9)
	require.InDelta(t, (100+55+25)/3.0, *axis.Score, 1e-9)
	require.InDelta(t, (80+40)/2.0, *axis.PreviousScore, 1e-9)
}

func TestChangeIsNilWithoutAComparablePeriod(t *testing.T) {
	metrics := []Metric{testMetric("a", models.AxisThroughput, 1, 1)}
	hs := score(metrics, DefaultScoringSettings(metrics), results{"a": okResult(100, 20)}, nil)
	axis := axisOf(t, hs, models.AxisThroughput)
	require.Nil(t, axis.Change)
	require.Nil(t, axis.PreviousScore)
	require.Empty(t, axis.ComparableMetrics)
}

func TestOverallChangeIsTheAxisWeightedMeanOfAxisChanges(t *testing.T) {
	metrics := axisMetrics()
	previous := map[models.Axis]float64{}
	for axis, v := range sampleValues {
		previous[axis] = v
	}
	previous[models.AxisThroughput] = 80
	previous[models.AxisStability] = 90 - 8
	hs := score(metrics, DefaultScoringSettings(metrics), eightAxisResults(sampleValues), eightAxisResults(previous))
	// throughput 100 vs 80 scores +20; stability 90 vs 82 scores +8
	require.InDelta(t, (1*20+1.25*8)/8.25, *hs.Overall.Change, 1e-9)
}

func TestOverallChangeIsNilWhenNoAxisHasAChange(t *testing.T) {
	metrics := axisMetrics()
	hs := score(metrics, DefaultScoringSettings(metrics), eightAxisResults(sampleValues), nil)
	require.Nil(t, hs.Overall.Change)
}

func TestDisabledMetricsAndAxes(t *testing.T) {
	t.Run("a disabled metric is left out of the axis", func(t *testing.T) {
		metrics := []Metric{testMetric("a", models.AxisThroughput, 1, 1), testMetric("b", models.AxisThroughput, 1, 1)}
		settings := DefaultScoringSettings(metrics)
		b := settings.Metrics["b"]
		b.Enabled = false
		settings.Metrics["b"] = b
		gated := okResult(0, 20)
		gated.Row.Value = nil
		hs := score(metrics, settings, results{"a": okResult(90, 20), "b": gated}, nil)
		axis := axisOf(t, hs, models.AxisThroughput)
		require.Len(t, axis.Metrics, 1)
		require.InDelta(t, 1, axis.Coverage, 1e-9)
		require.InDelta(t, 90, *axis.Score, 1e-9)
	})

	t.Run("a weight-0 axis is disabled and left out of the overall", func(t *testing.T) {
		metrics := axisMetrics()
		settings := DefaultScoringSettings(metrics)
		settings.AxisWeights[models.AxisAILeverage] = 0
		hs := score(metrics, settings, eightAxisResults(sampleValues), nil)
		ai := axisOf(t, hs, models.AxisAILeverage)
		require.True(t, ai.Disabled)
		require.Nil(t, ai.Score)
		require.Equal(t, 7, hs.Overall.AxesScored)
		want := (100 + 1.25*90 + 1.25*80 + 67.5 + 55 + 0.75*40 + 25) / 7.25
		require.InDelta(t, want, *hs.Overall.Score, 1e-9)
	})

	t.Run("fewer enabled axes lower the count in the reason", func(t *testing.T) {
		metrics := axisMetrics()
		settings := DefaultScoringSettings(metrics)
		settings.AxisWeights[models.AxisAILeverage] = 0
		current := eightAxisResults(sampleValues)
		delete(current, "m_throughput")
		delete(current, "m_stability")
		delete(current, "m_quality")
		hs := score(metrics, settings, current, nil)
		require.Equal(t, "4 of 7 axes scored", hs.Overall.SuppressedReason)
	})
}

func TestDescriptiveMetricsAreShownButNotScored(t *testing.T) {
	metrics := []Metric{testMetric("a", models.AxisThroughput, 1, 1), testMetric("d", models.AxisThroughput, 0, 0)}
	hs := score(metrics, DefaultScoringSettings(metrics), results{"a": okResult(90, 20), "d": okResult(7, 20)}, nil)
	axis := axisOf(t, hs, models.AxisThroughput)
	d := metricOf(t, axis, "d").Current
	require.InDelta(t, 7, *d.Value, 1e-9)
	require.Nil(t, d.Score)
	require.Nil(t, d.Gate)
	require.InDelta(t, 1, axis.Coverage, 1e-9)
	require.InDelta(t, 90, *axis.Score, 1e-9)
}

func TestOverrides(t *testing.T) {
	t.Run("an axis weight changes the overall score", func(t *testing.T) {
		metrics := axisMetrics()
		settings := DefaultScoringSettings(metrics)
		settings.AxisWeights[models.AxisThroughput] = 2
		hs := score(metrics, settings, eightAxisResults(sampleValues), nil)
		want := (2*100 + 1.25*90 + 1.25*80 + 67.5 + 55 + 0.75*40 + 25 + 100) / 9.25
		require.InDelta(t, want, *hs.Overall.Score, 1e-9)
	})

	t.Run("a metric weight changes its axis score", func(t *testing.T) {
		metrics := []Metric{testMetric("a", models.AxisThroughput, 1, 1), testMetric("b", models.AxisThroughput, 1, 1)}
		current := results{"a": okResult(100, 20), "b": okResult(60, 20)}
		base := score(metrics, DefaultScoringSettings(metrics), current, nil)
		require.InDelta(t, 77.5, *axisOf(t, base, models.AxisThroughput).Score, 1e-9)
		settings := DefaultScoringSettings(metrics)
		b := settings.Metrics["b"]
		b.Weight = 3
		settings.Metrics["b"] = b
		hs := score(metrics, settings, current, nil)
		require.InDelta(t, (100+3*55)/4.0, *axisOf(t, hs, models.AxisThroughput).Score, 1e-9)
	})

	t.Run("an anchor moves a band", func(t *testing.T) {
		metrics := []Metric{testMetric("a", models.AxisThroughput, 1, 1)}
		current := results{"a": okResult(85, 20)}
		base := metricOf(t, axisOf(t, score(metrics, DefaultScoringSettings(metrics), current, nil), models.AxisThroughput), "a").Current
		require.Equal(t, BandHigh, base.Band)
		settings := DefaultScoringSettings(metrics)
		a := settings.Metrics["a"]
		a.Anchors = [4]float64{80, 70, 60, 50}
		settings.Metrics["a"] = a
		moved := metricOf(t, axisOf(t, score(metrics, settings, current, nil), models.AxisThroughput), "a").Current
		require.Equal(t, BandElite, moved.Band)
		require.InDelta(t, 100, *moved.Score, 1e-9)
	})

	t.Run("a minimum n gates the metric", func(t *testing.T) {
		metrics := []Metric{testMetric("a", models.AxisThroughput, 1, 1)}
		current := results{"a": okResult(90, 5)}
		open := metricOf(t, axisOf(t, score(metrics, DefaultScoringSettings(metrics), current, nil), models.AxisThroughput), "a").Current
		require.Nil(t, open.Gate)
		settings := DefaultScoringSettings(metrics)
		a := settings.Metrics["a"]
		a.MinN = 6
		settings.Metrics["a"] = a
		gated := metricOf(t, axisOf(t, score(metrics, settings, current, nil), models.AxisThroughput), "a").Current
		require.Equal(t, GateInsufficient, gated.Gate.Type)
	})

	t.Run("a threshold changes coverage", func(t *testing.T) {
		metrics := []Metric{testMetric("a", models.AxisThroughput, 1, 1), testMetric("b", models.AxisThroughput, 1, 1, models.GateTeamSize)}
		small := okResult(0, 20)
		small.Row.Value = nil
		small.Facts.Contributors = fp(4)
		current := results{"a": okResult(90, 20), "b": small}
		base := axisOf(t, score(metrics, DefaultScoringSettings(metrics), current, nil), models.AxisThroughput)
		require.InDelta(t, 1, base.Coverage, 1e-9)
		settings := DefaultScoringSettings(metrics)
		settings.Thresholds[models.ThresholdTeamSize] = 4
		lowered := axisOf(t, score(metrics, settings, current, nil), models.AxisThroughput)
		require.InDelta(t, 0.5, lowered.Coverage, 1e-9)
	})
}

type conceptMetric struct {
	Key       models.MetricKey `json:"key"`
	Axis      models.Axis      `json:"axis"`
	Direction int              `json:"direction"`
	Anchors   [4]float64       `json:"anchors"`
	Weight    float64          `json:"weight"`
	MinN      int64            `json:"minN"`
}

type conceptValue struct {
	Current  *float64 `json:"current"`
	Previous *float64 `json:"previous"`
	N        int64    `json:"n"`
}

type conceptAxisExpected struct {
	Score         *float64          `json:"score"`
	PreviousScore *float64          `json:"previousScore"`
	Coverage      float64           `json:"coverage"`
	Suppressed    bool              `json:"suppressed"`
	Delta         *float64          `json:"delta"`
	Gates         map[string]string `json:"gates"`
}

type conceptScenario struct {
	Facts struct {
		Contributors       float64 `json:"contributors"`
		SprintsPresent     float64 `json:"sprints_present"`
		PrsPerDeploy       float64 `json:"prs_per_deploy"`
		CiOnAws            float64 `json:"ci_on_aws"`
		PromptsWithRepoURL float64 `json:"prompts_with_repo_url"`
		Activity           struct {
			Commits float64 `json:"commits"`
			Prs     float64 `json:"prs"`
			Ci      float64 `json:"ci"`
			Deploys float64 `json:"deploys"`
			Issues  float64 `json:"issues"`
			Prompts float64 `json:"prompts"`
		} `json:"activity"`
	} `json:"facts"`
	Metrics  map[models.MetricKey]conceptValue `json:"metrics"`
	Expected struct {
		Liveness     string                              `json:"liveness"`
		Overall      *float64                            `json:"overall"`
		OverallDelta *float64                            `json:"overallDelta"`
		AxesScored   int                                 `json:"axesScored"`
		Axes         map[models.Axis]conceptAxisExpected `json:"axes"`
	} `json:"expected"`
}

type conceptFixture struct {
	Constants struct {
		MinTeam    float64 `json:"minTeam"`
		BatchGate  float64 `json:"batchGate"`
		LowCommits float64 `json:"lowCommits"`
		LowPrs     float64 `json:"lowPrs"`
	} `json:"constants"`
	Axes []struct {
		Key    models.Axis `json:"key"`
		Weight float64     `json:"weight"`
	} `json:"axes"`
	Metrics   []conceptMetric            `json:"metrics"`
	Scenarios map[string]conceptScenario `json:"scenarios"`
}

func loadConcept(t *testing.T) conceptFixture {
	raw, err := os.ReadFile("testdata/concept_scenarios.json")
	require.NoError(t, err)
	var fixture conceptFixture
	require.NoError(t, json.Unmarshal(raw, &fixture))
	return fixture
}

func conceptMetrics(t *testing.T, fixture conceptFixture) []Metric {
	defaults := map[models.MetricKey]Metric{}
	for _, metric := range DefaultMetrics() {
		defaults[metric.Key] = metric
	}
	metrics := make([]Metric, 0, len(fixture.Metrics))
	for _, cm := range fixture.Metrics {
		def, ok := defaults[cm.Key]
		require.True(t, ok, "no default metric %s", cm.Key)
		metrics = append(metrics, Metric{Key: cm.Key, Axis: cm.Axis, Direction: cm.Direction, Anchors: cm.Anchors, Weight: cm.Weight, MinN: cm.MinN, Gates: def.Gates})
	}
	return metrics
}

func conceptFacts(s conceptScenario) GateFacts {
	f := s.Facts
	return GateFacts{
		Contributors:       fp(f.Contributors),
		SprintsPresent:     fp(f.SprintsPresent),
		PrsPerDeploy:       fp(f.PrsPerDeploy),
		CiOnAws:            fp(f.CiOnAws),
		PromptsWithRepoURL: fp(f.PromptsWithRepoURL),
		Activity: Activity{
			Commits: f.Activity.Commits, Prs: f.Activity.Prs, Ci: f.Activity.Ci,
			Deploys: f.Activity.Deploys, Issues: f.Activity.Issues, Prompts: f.Activity.Prompts, Known: true,
		},
	}
}

func optionalDelta(t *testing.T, want, got *float64, msg string) {
	if want == nil {
		require.Nil(t, got, msg)
		return
	}
	require.NotNil(t, got, msg)
	require.InDelta(t, *want, *got, 0.1, msg)
}

func TestConceptScenarios(t *testing.T) {
	fixture := loadConcept(t)
	metrics := conceptMetrics(t, fixture)
	require.Len(t, fixture.Scenarios, 6)
	for name, scenario := range fixture.Scenarios {
		t.Run(name, func(t *testing.T) {
			settings := DefaultScoringSettings(metrics)
			for _, axis := range fixture.Axes {
				settings.AxisWeights[axis.Key] = axis.Weight
			}
			settings.Thresholds[models.ThresholdTeamSize] = fixture.Constants.MinTeam
			settings.Thresholds[models.ThresholdBatchPrsPerDeploy] = fixture.Constants.BatchGate
			settings.Thresholds[models.ThresholdLowActivityCommits] = fixture.Constants.LowCommits
			settings.Thresholds[models.ThresholdLowActivityPrs] = fixture.Constants.LowPrs

			facts := conceptFacts(scenario)
			current, previous := results{}, results{}
			for key, v := range scenario.Metrics {
				current[key] = MetricResult{Row: models.MetricRow{Value: v.Current, N: v.N}, State: MetricStateOK, Facts: facts}
				previous[key] = MetricResult{Row: models.MetricRow{Value: v.Previous, N: v.N}, State: MetricStateOK, Facts: facts}
			}
			hs := Score(metrics, settings, current, previous, facts)

			want := scenario.Expected
			require.Equal(t, want.Liveness, string(hs.Liveness))
			optionalDelta(t, want.Overall, hs.Overall.Score, "overall")
			optionalDelta(t, want.OverallDelta, hs.Overall.Change, "overall change")
			require.Equal(t, want.AxesScored, hs.Overall.AxesScored)
			for axisKey, wantAxis := range want.Axes {
				got := axisOf(t, hs, axisKey)
				msg := string(axisKey)
				optionalDelta(t, wantAxis.Score, got.Score, msg+" score")
				optionalDelta(t, wantAxis.PreviousScore, got.PreviousScore, msg+" previous score")
				optionalDelta(t, wantAxis.Delta, got.Change, msg+" change")
				require.InDelta(t, wantAxis.Coverage, got.Coverage, 0.01, msg+" coverage")
				require.Equal(t, wantAxis.Suppressed, got.Suppressed, msg+" suppressed")
				for _, m := range got.Metrics {
					wantGate := strings.ReplaceAll(wantAxis.Gates[string(m.Key)], "nodata", "no_data")
					if wantGate == "" {
						require.Nil(t, m.Current.Gate, msg+" "+string(m.Key))
						continue
					}
					require.NotNil(t, m.Current.Gate, msg+" "+string(m.Key))
					require.Equal(t, wantGate, string(m.Current.Gate.Type), msg+" "+string(m.Key))
				}
			}
		})
	}
}

func TestUnknownActivityScoresTheMetricButMarksTheAxisIncomplete(t *testing.T) {
	cases := []struct {
		name       string
		known      bool
		incomplete bool
	}{
		{"activity known", true, false},
		{"activity unknown", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			metric := testMetric("m", models.AxisThroughput, 1, 1)
			result := okResult(90, 20)
			result.Facts.Activity.Known = tc.known
			hs := score([]Metric{metric}, DefaultScoringSettings([]Metric{metric}), results{"m": result}, nil)
			axis := axisOf(t, hs, models.AxisThroughput)
			require.NotNil(t, metricOf(t, axis, "m").Current.Score)
			require.Equal(t, tc.incomplete, axis.Incomplete)
		})
	}
}
