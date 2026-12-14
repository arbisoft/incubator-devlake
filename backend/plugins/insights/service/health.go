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
	"encoding/json"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
)

const (
	defaultHealthDeadline = 55 * time.Second
	defaultQueryGateWait  = 15 * time.Second
	endGranularity        = 15 * time.Minute
	defaultPreviousDays   = 28
	trendPoints           = 8
	trendStepDays         = 7
	asOfLayout            = "2006-01-02"
)

var axisLabels = map[models.Axis]string{
	models.AxisThroughput:     "Throughput",
	models.AxisStability:      "Stability",
	models.AxisQuality:        "Quality",
	models.AxisCIHealth:       "CI & Governance",
	models.AxisFlow:           "Flow",
	models.AxisPredictability: "Predictability",
	models.AxisSustainability: "Sustainability",
	models.AxisAILeverage:     "AI Leverage",
}

// heldSlot is one held axis result with the fingerprint of the settings it was scored under.
type heldSlot struct {
	resp        models.HealthResponse
	fingerprint string
}

// heldResults keeps the last complete one-axis result of each axis of each project.
type heldResults struct {
	mu        sync.Mutex
	byProject map[string]map[models.Axis]heldSlot
}

func newHeldResults() *heldResults {
	return &heldResults{byProject: map[string]map[models.Axis]heldSlot{}}
}

// get returns the held result of the axis when it was scored under the given settings fingerprint.
func (h *heldResults) get(project string, axis models.Axis, fingerprint string) (models.HealthResponse, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	slot, ok := h.byProject[project][axis]
	if !ok || slot.fingerprint != fingerprint {
		return models.HealthResponse{}, false
	}
	return slot.resp, true
}

// getAll returns the held result of every axis in the usual order, or false when any axis is missing or stale.
func (h *heldResults) getAll(project, fingerprint string) ([]models.HealthResponse, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]models.HealthResponse, 0, len(models.Axes()))
	for _, axis := range models.Axes() {
		slot, ok := h.byProject[project][axis]
		if !ok || slot.fingerprint != fingerprint {
			return nil, false
		}
		out = append(out, slot.resp)
	}
	return out, true
}

// put keeps the response unless the held one for that axis is newer.
func (h *heldResults) put(project string, axis models.Axis, fingerprint string, resp models.HealthResponse) {
	h.mu.Lock()
	defer h.mu.Unlock()
	slots := h.byProject[project]
	if slots == nil {
		slots = map[models.Axis]heldSlot{}
		h.byProject[project] = slots
	}
	if held, ok := slots[axis]; ok && held.resp.ComputedAt.After(resp.ComputedAt) {
		return
	}
	slots[axis] = heldSlot{resp: resp, fingerprint: fingerprint}
}

// forget drops every held result of the project.
func (h *heldResults) forget(project string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.byProject, project)
}

// settingsFingerprint changes whenever the scoring settings or the project settings change.
func settingsFingerprint(scoring ScoringSettings, project ProjectSettings) string {
	raw, err := json.Marshal(struct {
		AxisWeights map[models.Axis]float64
		Metrics     map[models.MetricKey]MetricSettings
		Thresholds  map[string]float64
	}{scoring.AxisWeights, scoring.Metrics, scoring.Thresholds})
	if err != nil {
		return ""
	}
	return shortHash(string(raw), settingsHash(project))
}

// runHash changes when the project settings change or a pipeline of the project or of one sharing a scope finishes.
func runHash(settings ProjectSettings, state PipelineState) string {
	finished := ""
	if state.DataFinishedAt != nil {
		finished = state.DataFinishedAt.UTC().Format(time.RFC3339Nano)
	}
	return shortHash(settingsHash(settings), finished)
}

// resolveEnd gives the window end and whether stored metrics compute live at it.
func (s *Insights) resolveEnd(project, asOf string) (time.Time, bool, errors.Error) {
	now := s.now().UTC().Truncate(endGranularity)
	if asOf == "" {
		return now, true, nil
	}
	day, parseErr := time.Parse(asOfLayout, asOf)
	if parseErr != nil {
		return time.Time{}, false, errors.BadInput.New("asOf must be a date like 2026-12-09")
	}
	stored, err := s.settings.Get(project)
	if err != nil {
		return time.Time{}, false, err
	}
	loc, zoneErr := loadZone(stored.Settings.Timezone)
	if zoneErr != nil {
		s.logger.Warn(zoneErr, "insights project=%s has an unusable timezone %q; using %s", project, stored.Settings.Timezone, DefaultTimezone)
		loc, _ = loadZone(DefaultTimezone)
	}
	y, m, d := now.In(loc).Date()
	if day.After(time.Date(y, m, d, 0, 0, 0, 0, time.UTC)) {
		return time.Time{}, false, errors.BadInput.New("asOf is in the future")
	}
	end := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, loc).UTC()
	if end.After(now) {
		end = now
	}
	return end, false, nil
}

// readPipelineState reads the state; when it fails the result counts as not refreshing and not complete.
func (s *Insights) readPipelineState(ctx context.Context, project string) (PipelineState, bool) {
	state, err := s.pipeline.Get(ctx, project)
	if err != nil {
		s.logger.Warn(err, "insights project=%s pipeline state not read", project)
		return PipelineState{}, false
	}
	return state, true
}

func lastRunOf(state PipelineState, read bool) *models.HealthLastRun {
	if !read || state.LastFinishedAt == nil {
		return nil
	}
	return &models.HealthLastRun{FinishedAt: *state.LastFinishedAt, Status: state.LastStatus}
}

func (s *Insights) enabled(settings ScoringSettings) []Metric {
	out := make([]Metric, 0, len(s.metrics))
	for _, metric := range s.metrics {
		if settings.Metrics[metric.Key].Enabled && axisWeightOf(settings, metric.Axis) > 0 {
			out = append(out, metric)
		}
	}
	return out
}

func previousEnd(metric Metric, end time.Time) time.Time {
	days := metric.WindowDays
	if days == 0 {
		days = defaultPreviousDays
	}
	return end.AddDate(0, 0, -days)
}

// Health scores the project at the end of the window, with the previous period beside it; a non-empty axis scores only that axis.
func (s *Insights) Health(ctx context.Context, caller Caller, project, asOf, axis string) (models.HealthResponse, errors.Error) {
	begin := s.now()
	if axis != "" && !containsAxis(models.Axis(axis)) {
		return models.HealthResponse{}, errors.BadInput.New(fmt.Sprintf("unknown axis %q", axis))
	}
	if err := s.requireProject(ctx, caller, project); err != nil {
		return models.HealthResponse{}, err
	}
	end, live, err := s.resolveEnd(project, asOf)
	if err != nil {
		return models.HealthResponse{}, err
	}
	state, stateRead := s.readPipelineState(ctx, project)
	if state.Running && asOf == "" {
		if held, ok := s.heldResponse(project, models.Axis(axis), state, stateRead); ok {
			return redactHealth(held, caller), nil
		}
	}
	key := fmt.Sprintf("health|%s|%s|%d|%t", project, axis, end.Unix(), asOf != "")
	resp, err := sharedRun(ctx, &s.flights, key, "health scorecard", false, func(runCtx context.Context) (models.HealthResponse, errors.Error) {
		// a run outlives one caller and stops when all have left
		return s.computeHealth(runCtx, begin, project, asOf, models.Axis(axis), end, live, state, stateRead)
	})
	if err != nil {
		return models.HealthResponse{}, err
	}
	return redactHealth(resp, caller), nil
}

func (s *Insights) computeHealth(runCtx context.Context, begin time.Time, project, asOf string, axis models.Axis, end time.Time, live bool, state PipelineState, stateRead bool) (models.HealthResponse, errors.Error) {
	start := s.now()
	settings := s.EffectiveScoringSettings()
	stored, err := s.settings.Get(project)
	if err != nil {
		return models.HealthResponse{}, err
	}
	fingerprint := settingsFingerprint(settings, stored.Settings)
	metrics := s.metrics
	enabled := s.enabled(settings)
	if axis != "" {
		metrics, enabled = onAxis(metrics, axis), onAxis(enabled, axis)
	}
	tasks := make([]metricTask, 0, 2*len(enabled))
	for _, metric := range enabled {
		tasks = append(tasks,
			metricTask{Metric: metric, End: end, Live: live},
			metricTask{Metric: metric, End: previousEnd(metric, end)},
		)
	}
	// the deadline counts from the request, so the reads before the run share it
	deadline, cancel := context.WithTimeout(runCtx, s.deadline-s.now().Sub(begin))
	defer cancel()
	results, ran := s.healthRunner.Run(project, runHash(stored.Settings, state), tasks, runOptions{Deadline: deadline, NoCache: state.Running})

	current := make(map[models.MetricKey]MetricResult, len(enabled))
	previous := make(map[models.MetricKey]MetricResult, len(enabled))
	for _, metric := range enabled {
		current[metric.Key] = results[keyOf(metric.ID(), end)]
		previous[metric.Key] = results[keyOf(metric.ID(), previousEnd(metric, end))]
	}
	scores := Score(metrics, settings, current, previous, factsAt(results, end))

	resp := models.HealthResponse{
		Project:    project,
		ComputedAt: s.now().UTC(),
		Cached:     !ran && !anyNoSlot(results) && len(tasks) > 0,
		Refreshing: state.Running,
		LastRun:    lastRunOf(state, stateRead),
		Window:     models.HealthWindow{End: end},
		Liveness:   string(scores.Liveness),
		Target:     TargetScore,
		Axes:       s.healthAxes(scores, settings, results, end),
	}
	if axis == "" {
		resp.Overall = overallOf(scores.Overall)
	} else {
		resp = onlyAxis(resp, axis)
	}
	if asOf != "" {
		resp.Window.AsOf = &asOf
	}
	resp.TookMs = s.now().Sub(start).Milliseconds()
	s.logger.Info("insights health project=%s took=%dms cached=%t refreshing=%t", project, resp.TookMs, resp.Cached, resp.Refreshing)
	if asOf == "" && !state.Running && stateRead {
		s.holdCompleteAxes(project, fingerprint, resp)
	}
	return resp, nil
}

// anyNoSlot is true when any row never got a slot, so the response is not a cached one.
func anyNoSlot(results map[taskKey]MetricResult) bool {
	for _, r := range results {
		if r.State == MetricStateTimedOut && r.Err == noSlotMessage {
			return true
		}
	}
	return false
}

func overallOf(o OverallScore) *models.HealthOverall {
	return &models.HealthOverall{
		Score: round(o.Score, 1), Change: round(o.Change, 1), AxesScored: o.AxesScored, SuppressedReason: o.SuppressedReason,
	}
}

// holdCompleteAxes keeps each complete axis of the response as a one-axis result.
func (s *Insights) holdCompleteAxes(project, fingerprint string, resp models.HealthResponse) {
	for _, a := range resp.Axes {
		one := onlyAxis(resp, a.Key)
		if isAxisComplete(one) {
			s.held.put(project, a.Key, fingerprint, one)
		}
	}
}

// heldResponse serves the held result of the axis, or of every axis for a full request, as refreshing; false when one is missing.
func (s *Insights) heldResponse(project string, axis models.Axis, state PipelineState, stateRead bool) (models.HealthResponse, bool) {
	settings := s.EffectiveScoringSettings()
	stored, err := s.settings.Get(project)
	if err != nil {
		return models.HealthResponse{}, false
	}
	fingerprint := settingsFingerprint(settings, stored.Settings)
	if axis != "" {
		resp, ok := s.held.get(project, axis, fingerprint)
		if !ok {
			return models.HealthResponse{}, false
		}
		resp.Refreshing, resp.Cached, resp.LastRun = true, true, lastRunOf(state, stateRead)
		return resp, true
	}
	slots, ok := s.held.getAll(project, fingerprint)
	if !ok {
		return models.HealthResponse{}, false
	}
	oldest, newest := slots[0], slots[0]
	axes := make([]models.HealthAxis, 0, len(slots))
	scored := make([]AxisScore, 0, len(slots))
	for _, slot := range slots {
		if slot.ComputedAt.Before(oldest.ComputedAt) {
			oldest = slot
		}
		if slot.ComputedAt.After(newest.ComputedAt) {
			newest = slot
		}
		a := slot.Axes[0]
		axes = append(axes, a)
		weight := axisWeightOf(settings, a.Key)
		scored = append(scored, AxisScore{Axis: a.Key, Weight: weight, Disabled: weight <= 0, Score: a.Score, Change: a.Change})
	}
	return models.HealthResponse{
		Project: project, ComputedAt: oldest.ComputedAt, Cached: true, Refreshing: true, LastRun: lastRunOf(state, stateRead),
		Window: newest.Window, Liveness: newest.Liveness, Target: TargetScore, Axes: axes, Overall: overallOf(overall(scored)),
	}, true
}

func onAxis(metrics []Metric, axis models.Axis) []Metric {
	var out []Metric
	for _, metric := range metrics {
		if metric.Axis == axis {
			out = append(out, metric)
		}
	}
	return out
}

// onlyAxis cuts a response down to one axis with no overall; an empty axis leaves it whole.
func onlyAxis(resp models.HealthResponse, axis models.Axis) models.HealthResponse {
	if axis == "" {
		return resp
	}
	kept := []models.HealthAxis{}
	for _, a := range resp.Axes {
		if a.Key == axis {
			kept = append(kept, a)
		}
	}
	resp.Axes, resp.Overall = kept, nil
	return resp
}

func (s *Insights) healthAxes(scores HealthScores, settings ScoringSettings, results map[taskKey]MetricResult, end time.Time) []models.HealthAxis {
	byKey := make(map[models.MetricKey]Metric, len(s.metrics))
	for _, metric := range s.metrics {
		byKey[metric.Key] = metric
	}
	axes := make([]models.HealthAxis, 0, len(scores.Axes))
	for _, axis := range scores.Axes {
		out := models.HealthAxis{
			Key: axis.Axis, Label: axisLabels[axis.Axis], Weight: axis.Weight, Disabled: axis.Disabled,
			Score: round(axis.Score, 1), PreviousScore: round(axis.PreviousScore, 1), Band: bandOf(axis.Band),
			Coverage: roundValue(axis.Coverage, 2), SuppressedReason: axis.SuppressedReason, Incomplete: axis.Incomplete,
			Change: round(axis.Change, 1), ComparableMetrics: axis.ComparableMetrics,
			Metrics: make([]models.HealthMetric, 0, len(axis.Metrics)),
		}
		if out.ComparableMetrics == nil {
			out.ComparableMetrics = []models.MetricKey{}
		}
		for _, ms := range axis.Metrics {
			metric := byKey[ms.Key]
			prevEnd := previousEnd(metric, end)
			out.Metrics = append(out.Metrics, models.HealthMetric{
				Key: metric.Key, Label: metric.Label, Unit: metric.Unit, Direction: metric.Direction, Kind: metric.Kind,
				Approximate: metric.Kind == models.KindRebuilt, WindowDays: metric.WindowDays,
				Formula: metric.Formula, Source: metric.Source, MinN: settings.Metrics[metric.Key].MinN,
				Current:  periodOf(ms.Current, results[keyOf(metric.ID(), end)], end),
				Previous: periodOf(ms.Previous, results[keyOf(metric.ID(), prevEnd)], prevEnd),
			})
		}
		axes = append(axes, out)
	}
	return axes
}

func periodOf(ps PeriodScore, result MetricResult, end time.Time) models.HealthPeriod {
	return models.HealthPeriod{
		End: end, Value: ps.Value, N: ps.N,
		Numerator: result.Row.Numerator, Denominator: result.Row.Denominator, Extras: result.Row.Extras,
		Score: round(ps.Score, 1), Band: bandOf(ps.Band), Gate: gateOf(ps.Gate),
		State: string(ps.State), Error: ps.Err,
	}
}

func gateOf(g *GateOutcome) *models.HealthGateOutcome {
	if g == nil {
		return nil
	}
	return &models.HealthGateOutcome{Type: string(g.Type), Reason: g.Reason}
}

func bandOf(b Band) *string {
	if b == "" {
		return nil
	}
	s := string(b)
	return &s
}

func round(v *float64, places int) *float64 {
	if v == nil {
		return nil
	}
	r := roundValue(*v, places)
	return &r
}

func roundValue(v float64, places int) float64 {
	scale := math.Pow(10, float64(places))
	return math.Round(v*scale) / scale
}

// isAxisComplete is true when the one-axis response has an axis that is not incomplete, no metric that timed out or failed, and a known liveness.
func isAxisComplete(resp models.HealthResponse) bool {
	failed := func(state string) bool {
		return state == string(MetricStateTimedOut) || state == string(MetricStateError)
	}
	if resp.Liveness == string(LivenessUnknown) {
		return false
	}
	for _, axis := range resp.Axes {
		if axis.Incomplete {
			return false
		}
		for _, m := range axis.Metrics {
			if failed(m.Current.State) || failed(m.Previous.State) {
				return false
			}
		}
	}
	return true
}

// redactHealth empties the error text for callers who are not admins, on a copy.
func redactHealth(resp models.HealthResponse, caller Caller) models.HealthResponse {
	if caller.Admin {
		return resp
	}
	axes := make([]models.HealthAxis, len(resp.Axes))
	for i, axis := range resp.Axes {
		axis.Metrics = append([]models.HealthMetric(nil), axis.Metrics...)
		for j := range axis.Metrics {
			axis.Metrics[j].Current.Error = ""
			axis.Metrics[j].Previous.Error = ""
		}
		axes[i] = axis
	}
	resp.Axes = axes
	return resp
}

// Trend scores one axis at eight ends, a week apart, newest first.
func (s *Insights) Trend(ctx context.Context, caller Caller, project, axisName, asOf string) (models.TrendResponse, errors.Error) {
	begin := s.now()
	axis := models.Axis(axisName)
	if !containsAxis(axis) {
		return models.TrendResponse{}, errors.BadInput.New(fmt.Sprintf("unknown axis %q", axisName))
	}
	if err := s.requireProject(ctx, caller, project); err != nil {
		return models.TrendResponse{}, err
	}
	end, live, err := s.resolveEnd(project, asOf)
	if err != nil {
		return models.TrendResponse{}, err
	}
	state, stateRead := s.readPipelineState(ctx, project)
	key := fmt.Sprintf("trend|%s|%s|%d|%t", project, axis, end.Unix(), asOf != "")
	resp, err := sharedRun(ctx, &s.flights, key, "health trend", false, func(runCtx context.Context) (models.TrendResponse, errors.Error) {
		// a run outlives one caller and stops when all have left
		return s.computeTrend(runCtx, begin, project, axis, end, live, state, stateRead)
	})
	if err != nil {
		return models.TrendResponse{}, err
	}
	return redactTrend(resp, caller), nil
}

func (s *Insights) computeTrend(runCtx context.Context, begin time.Time, project string, axis models.Axis, end time.Time, live bool, state PipelineState, stateRead bool) (models.TrendResponse, errors.Error) {
	start := s.now()
	settings := s.EffectiveScoringSettings()
	stored, err := s.settings.Get(project)
	if err != nil {
		return models.TrendResponse{}, err
	}
	axisMetrics := onAxis(s.enabled(settings), axis)
	ends := make([]time.Time, trendPoints)
	var tasks []metricTask
	for i := range ends {
		ends[i] = end.AddDate(0, 0, -trendStepDays*i)
		for _, metric := range axisMetrics {
			tasks = append(tasks, metricTask{Metric: metric, End: ends[i], Live: live && i == 0})
		}
	}
	// the deadline counts from the request, so the reads before the run share it
	deadline, cancel := context.WithTimeout(runCtx, s.deadline-s.now().Sub(begin))
	defer cancel()
	results, _ := s.healthRunner.Run(project, runHash(stored.Settings, state), tasks, runOptions{Deadline: deadline, NoCache: state.Running})

	resp := models.TrendResponse{
		Project: project, Axis: axis, ComputedAt: s.now().UTC(), Refreshing: state.Running,
		LastRun: lastRunOf(state, stateRead), Points: make([]models.TrendPoint, 0, trendPoints),
	}
	for _, e := range ends {
		current := make(map[models.MetricKey]MetricResult, len(axisMetrics))
		for _, metric := range axisMetrics {
			current[metric.Key] = results[keyOf(metric.ID(), e)]
		}
		scores := Score(axisMetrics, settings, current, nil, factsAt(results, e))
		resp.Points = append(resp.Points, trendPoint(scores, axis, e))
	}
	resp.TookMs = s.now().Sub(start).Milliseconds()
	s.logger.Info("insights trend project=%s axis=%s took=%dms refreshing=%t", project, axis, resp.TookMs, resp.Refreshing)
	return resp, nil
}

func trendPoint(scores HealthScores, axis models.Axis, end time.Time) models.TrendPoint {
	point := models.TrendPoint{End: end, Metrics: []models.TrendMetric{}}
	for _, a := range scores.Axes {
		if a.Axis != axis {
			continue
		}
		point.Score, point.Band = round(a.Score, 1), bandOf(a.Band)
		point.Coverage, point.SuppressedReason, point.Incomplete = roundValue(a.Coverage, 2), a.SuppressedReason, a.Incomplete
		for _, m := range a.Metrics {
			c := m.Current
			point.Metrics = append(point.Metrics, models.TrendMetric{
				Key: m.Key, Value: c.Value, N: c.N, Score: round(c.Score, 1), Band: bandOf(c.Band),
				Gate: gateOf(c.Gate), State: string(c.State), Error: c.Err,
			})
		}
	}
	return point
}

func redactTrend(resp models.TrendResponse, caller Caller) models.TrendResponse {
	if caller.Admin {
		return resp
	}
	points := make([]models.TrendPoint, len(resp.Points))
	for i, p := range resp.Points {
		p.Metrics = append([]models.TrendMetric(nil), p.Metrics...)
		for j := range p.Metrics {
			p.Metrics[j].Error = ""
		}
		points[i] = p
	}
	resp.Points = points
	return resp
}

// ForgetProject drops the held results of a project that was renamed or deleted.
func (s *Insights) ForgetProject(project string) { s.held.forget(project) }
