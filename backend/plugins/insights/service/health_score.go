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
	"math"

	"github.com/apache/incubator-devlake/plugins/insights/models"
)

const (
	CoverageFloor     = 0.5
	MinAxesForOverall = 5
	TargetScore       = 80

	bandEliteFrom  = 100.0
	bandHighFrom   = 80.0
	bandMediumFrom = 55.0
)

type MetricState string

const (
	MetricStateOK       MetricState = "ok"
	MetricStateNoData   MetricState = "no_data"
	MetricStateTimedOut MetricState = "timed_out"
	MetricStateError    MetricState = "error"
)

type Band string

const (
	BandElite  Band = "elite"
	BandHigh   Band = "high"
	BandMedium Band = "medium"
	BandLow    Band = "low"
)

type Liveness string

const (
	LivenessUnknown            Liveness = "unknown"
	LivenessDormant            Liveness = "dormant"
	LivenessInFlightNotLanding Liveness = "in_flight_not_landing"
	LivenessPlanningOnly       Liveness = "planning_only"
	LivenessShippingUntracked  Liveness = "shipping_untracked"
	LivenessLow                Liveness = "low"
	LivenessActive             Liveness = "active"
)

type GateType string

const (
	GateNA           GateType = "na"
	GateInsufficient GateType = "insufficient"
	GateNoData       GateType = "no_data"
)

// GateOutcome says why a metric is not scored.
type GateOutcome struct {
	Type   GateType
	Reason string
}

// Activity counts what happened in a window; Known is false when the query failed.
type Activity struct {
	Commits, Prs, Ci, Deploys, Issues, Prompts float64
	Known                                      bool
}

// GateFacts are the facts the gates read; a nil fact means its query failed or timed out.
type GateFacts struct {
	Contributors       *float64
	SprintsPresent     *float64
	PrsPerDeploy       *float64
	CiOnAws            *float64
	PromptsWithRepoURL *float64
	Activity           Activity
}

// MetricResult is one metric's outcome for one window, with the facts at that window's end.
type MetricResult struct {
	Row   models.MetricRow
	State MetricState
	Err   string
	Facts GateFacts
}

// PeriodScore is one metric in one period.
type PeriodScore struct {
	Value *float64
	N     int64
	Score *float64
	Band  Band
	Gate  *GateOutcome
	State MetricState
	Err   string
}

type MetricScore struct {
	Key               models.MetricKey
	Current, Previous PeriodScore
}

type AxisScore struct {
	Axis              models.Axis
	Weight            float64
	Disabled          bool
	Score             *float64
	PreviousScore     *float64
	Band              Band
	Coverage          float64
	Suppressed        bool
	SuppressedReason  string
	Incomplete        bool
	Change            *float64
	ComparableMetrics []models.MetricKey
	Metrics           []MetricScore
}

type OverallScore struct {
	Score            *float64
	Change           *float64
	AxesScored       int
	SuppressedReason string
}

type HealthScores struct {
	Axes     []AxisScore
	Overall  OverallScore
	Liveness Liveness
}

type thresholds struct{ teamSize, batch, lowCommits, lowPrs float64 }

func thresholdsOf(s ScoringSettings) thresholds {
	value := func(key string) float64 {
		if v, ok := s.Thresholds[key]; ok {
			return v
		}
		for _, t := range GateThresholds() {
			if t.Key == key {
				return t.Default
			}
		}
		return 0
	}
	return thresholds{
		teamSize:   value(models.ThresholdTeamSize),
		batch:      value(models.ThresholdBatchPrsPerDeploy),
		lowCommits: value(models.ThresholdLowActivityCommits),
		lowPrs:     value(models.ThresholdLowActivityPrs),
	}
}

// Score builds the scorecard; liveFacts are the facts at the current window end.
func Score(metrics []Metric, settings ScoringSettings, current, previous map[models.MetricKey]MetricResult, liveFacts GateFacts) HealthScores {
	th := thresholdsOf(settings)
	axes := make([]AxisScore, 0, len(models.Axes()))
	for _, axis := range models.Axes() {
		axes = append(axes, scoreAxis(axis, metrics, settings, th, current, previous))
	}
	return HealthScores{Axes: axes, Overall: overall(axes), Liveness: liveness(liveFacts.Activity, th)}
}

func liveness(a Activity, th thresholds) Liveness {
	switch {
	case !a.Known:
		return LivenessUnknown
	case a.Commits == 0 && a.Prs == 0 && a.Ci == 0 && a.Deploys == 0 && a.Issues == 0 && a.Prompts == 0:
		return LivenessDormant
	case a.Commits == 0 && a.Prs == 0 && a.Prompts > 0:
		return LivenessInFlightNotLanding
	case a.Commits == 0 && a.Prs == 0 && a.Issues > 0:
		return LivenessPlanningOnly
	case a.Commits > 0 && a.Issues == 0:
		return LivenessShippingUntracked
	case a.Commits < th.lowCommits && a.Prs < th.lowPrs:
		return LivenessLow
	}
	return LivenessActive
}

// anchorScore ports the concept's piecewise-linear score between the four anchors.
func anchorScore(direction int, anchors [4]float64, value float64) float64 {
	d := float64(direction)
	g := d * value
	a1, a2, a3, a4 := d*anchors[0], d*anchors[1], d*anchors[2], d*anchors[3]
	var score float64
	switch {
	case g >= a1:
		score = 100
	case g >= a2:
		score = 80 + 20*(g-a2)/(a1-a2)
	case g >= a3:
		score = 55 + 25*(g-a3)/(a2-a3)
	case g >= a4:
		score = 25 + 30*(g-a4)/(a3-a4)
	default:
		score = 25 * (1 - (a4-g)/math.Abs(a3-a4))
	}
	return math.Max(0, math.Min(100, score))
}

func bandFor(score float64) Band {
	switch {
	case score >= bandEliteFrom:
		return BandElite
	case score >= bandHighFrom:
		return BandHigh
	case score >= bandMediumFrom:
		return BandMedium
	}
	return BandLow
}

// gateOrder is the order the metric gates are checked in.
var gateOrder = []models.Gate{models.GateScrumOnly, models.GateAWSOnly, models.GateTeamSize, models.GateBatch, models.GateNeedsRepoURL}

func hasGate(metric Metric, gate models.Gate) bool {
	for _, g := range metric.Gates {
		if g == gate {
			return true
		}
	}
	return false
}

func unavailableFact() *GateOutcome {
	return &GateOutcome{Type: GateNoData, Reason: "gate fact unavailable"}
}

// checkGate returns the outcome when the fact fails the gate; incomplete is true when the fact is missing.
func checkGate(gate models.Gate, f GateFacts, th thresholds) (outcome *GateOutcome, incomplete bool) {
	if gate == models.GateBatch {
		if f.PrsPerDeploy == nil {
			return unavailableFact(), true
		}
		if *f.PrsPerDeploy < th.batch {
			return &GateOutcome{Type: GateNA, Reason: fmt.Sprintf("fewer than %g PRs per deploy", th.batch)}, false
		}
		return nil, false
	}
	fact := map[models.Gate]*float64{
		models.GateScrumOnly:    f.SprintsPresent,
		models.GateAWSOnly:      f.CiOnAws,
		models.GateTeamSize:     f.Contributors,
		models.GateNeedsRepoURL: f.PromptsWithRepoURL,
	}[gate]
	if fact == nil {
		return unavailableFact(), true
	}
	switch gate {
	case models.GateScrumOnly:
		if *fact == 0 {
			return &GateOutcome{Type: GateNA, Reason: "no sprints"}, false
		}
	case models.GateAWSOnly:
		if *fact == 0 {
			return &GateOutcome{Type: GateNA, Reason: "CI is not on AWS"}, false
		}
	case models.GateTeamSize:
		if *fact < th.teamSize {
			return &GateOutcome{Type: GateNA, Reason: fmt.Sprintf("fewer than %g contributors", th.teamSize)}, false
		}
	case models.GateNeedsRepoURL:
		if *fact == 0 {
			return &GateOutcome{Type: GateInsufficient, Reason: "no prompt carries a repo URL"}, false
		}
	}
	return nil, false
}

// gateFor returns the first gate that applies to the result, or nil when the metric is scored.
func gateFor(metric Metric, set MetricSettings, r MetricResult, th thresholds) (outcome *GateOutcome, incomplete bool) {
	switch r.State {
	case MetricStateTimedOut:
		return &GateOutcome{Type: GateNoData, Reason: "timed out"}, true
	case MetricStateError:
		return &GateOutcome{Type: GateNoData, Reason: "query failed"}, true
	}
	// without the activity fact a dormant window cannot be ruled out
	unknown := !r.Facts.Activity.Known
	if liveness(r.Facts.Activity, th) == LivenessDormant {
		return &GateOutcome{Type: GateInsufficient, Reason: "no activity in the window"}, unknown
	}
	for _, gate := range gateOrder {
		if !hasGate(metric, gate) {
			continue
		}
		if outcome, incomplete := checkGate(gate, r.Facts, th); outcome != nil {
			return outcome, incomplete || unknown
		}
	}
	if r.Row.Value == nil {
		return &GateOutcome{Type: GateNoData, Reason: "no data"}, unknown
	}
	if r.Row.N < set.MinN {
		return &GateOutcome{Type: GateInsufficient, Reason: fmt.Sprintf("fewer than %d samples", set.MinN)}, unknown
	}
	return nil, unknown
}

type axisRow struct {
	metric Metric
	set    MetricSettings
}

func (r axisRow) scorable() bool { return r.metric.Direction != 0 }

func evalPeriod(rows []axisRow, results map[models.MetricKey]MetricResult, th thresholds) ([]PeriodScore, bool) {
	out := make([]PeriodScore, len(rows))
	incomplete := false
	for i, row := range rows {
		result, found := results[row.metric.Key]
		if !found {
			out[i] = PeriodScore{State: MetricStateNoData, Gate: &GateOutcome{Type: GateNoData, Reason: "no result"}}
			continue
		}
		ps := PeriodScore{Value: result.Row.Value, N: result.Row.N, State: result.State, Err: result.Err}
		gate, gateIncomplete := gateFor(row.metric, row.set, result, th)
		incomplete = incomplete || gateIncomplete
		ps.Gate = gate
		if gate == nil && row.scorable() {
			s := anchorScore(row.metric.Direction, row.set.Anchors, *result.Row.Value)
			ps.Score, ps.Band = &s, bandFor(s)
		}
		out[i] = ps
	}
	return out, incomplete
}

type axisAggregate struct {
	score    *float64
	coverage float64
	reason   string
}

func aggregate(rows []axisRow, scores []PeriodScore) axisAggregate {
	var applicable, scored, weighted float64
	for i, row := range rows {
		if !row.scorable() {
			continue
		}
		if scores[i].Gate == nil || scores[i].Gate.Type != GateNA {
			applicable += row.set.Weight
		}
		if scores[i].Score != nil {
			scored += row.set.Weight
			weighted += row.set.Weight * *scores[i].Score
		}
	}
	agg := axisAggregate{}
	if applicable > 0 {
		agg.coverage = scored / applicable
	}
	switch {
	case scored <= 0:
		agg.reason = "no metric scores"
	case agg.coverage < CoverageFloor:
		agg.reason = fmt.Sprintf("coverage %.0f%% < %.0f%% of applicable weight", agg.coverage*100, CoverageFloor*100)
	default:
		mean := weighted / scored
		agg.score = &mean
	}
	return agg
}

// comparableChange is the change in the weighted mean over the metrics scored in both periods.
func comparableChange(rows []axisRow, current, previous []PeriodScore) (*float64, []models.MetricKey) {
	var weight, curSum, prevSum float64
	var keys []models.MetricKey
	for i, row := range rows {
		if current[i].Score == nil || previous[i].Score == nil {
			continue
		}
		weight += row.set.Weight
		curSum += row.set.Weight * *current[i].Score
		prevSum += row.set.Weight * *previous[i].Score
		keys = append(keys, row.metric.Key)
	}
	if weight <= 0 {
		return nil, keys
	}
	change := curSum/weight - prevSum/weight
	return &change, keys
}

func axisWeightOf(s ScoringSettings, axis models.Axis) float64 {
	if w, ok := s.AxisWeights[axis]; ok {
		return w
	}
	return defaultAxisWeights()[axis]
}

func axisRows(axis models.Axis, metrics []Metric, settings ScoringSettings) []axisRow {
	var rows []axisRow
	for _, metric := range metrics {
		if metric.Axis != axis {
			continue
		}
		set, ok := settings.Metrics[metric.Key]
		if !ok {
			set = MetricSettings{Weight: metric.Weight, Enabled: true, Anchors: metric.Anchors, MinN: metric.MinN}
		}
		if set.Enabled {
			rows = append(rows, axisRow{metric: metric, set: set})
		}
	}
	return rows
}

func scoreAxis(axis models.Axis, metrics []Metric, settings ScoringSettings, th thresholds, current, previous map[models.MetricKey]MetricResult) AxisScore {
	out := AxisScore{Axis: axis, Weight: axisWeightOf(settings, axis)}
	if out.Weight <= 0 {
		out.Disabled = true
		return out
	}
	rows := axisRows(axis, metrics, settings)
	cur, curIncomplete := evalPeriod(rows, current, th)
	prev, prevIncomplete := evalPeriod(rows, previous, th)
	curAgg, prevAgg := aggregate(rows, cur), aggregate(rows, prev)

	out.Score, out.PreviousScore = curAgg.score, prevAgg.score
	out.Coverage = curAgg.coverage
	out.Suppressed = curAgg.score == nil
	out.SuppressedReason = curAgg.reason
	out.Incomplete = curIncomplete || prevIncomplete
	if out.Score != nil {
		out.Band = bandFor(math.Round(*out.Score*10) / 10)
		out.Change, out.ComparableMetrics = comparableChange(rows, cur, prev)
	}
	out.Metrics = make([]MetricScore, len(rows))
	for i, row := range rows {
		out.Metrics[i] = MetricScore{Key: row.metric.Key, Current: cur[i], Previous: prev[i]}
	}
	return out
}

func overall(axes []AxisScore) OverallScore {
	var enabled, scored int
	var weight, weighted, changeWeight, changeSum float64
	for _, axis := range axes {
		if axis.Disabled {
			continue
		}
		enabled++
		if axis.Score != nil {
			scored++
			weight += axis.Weight
			weighted += axis.Weight * *axis.Score
		}
		if axis.Change != nil {
			changeWeight += axis.Weight
			changeSum += axis.Weight * *axis.Change
		}
	}
	out := OverallScore{AxesScored: scored}
	if scored < MinAxesForOverall {
		out.SuppressedReason = fmt.Sprintf("%d of %d axes scored", scored, enabled)
	} else {
		mean := weighted / weight
		out.Score = &mean
	}
	if changeWeight > 0 {
		change := changeSum / changeWeight
		out.Change = &change
	}
	return out
}
