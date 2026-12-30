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
	"sync"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakePipeline struct {
	mu    sync.Mutex
	state PipelineState
	err   errors.Error
	calls int

	advance func() // runs inside Get, to spend request time before the run
}

func (f *fakePipeline) Get(_ context.Context, _ string) (PipelineState, errors.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.advance != nil {
		f.advance()
	}
	return f.state, f.err
}

func (f *fakePipeline) set(state PipelineState) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state = state
}

type healthFixture struct {
	svc      *Insights
	calls    *fakeMetricRunner
	stored   *fakeStoredValues
	clock    *fakeClock
	pipeline *fakePipeline
	project  *fakeSettings
	store    *fakeHealthStore
	logger   *recordingLogger
}

func hmetric(key models.MetricKey, axis models.Axis, kind models.Kind, days int, gates ...models.Gate) Metric {
	m := testMetric(key, axis, 1, 1, gates...)
	m.Kind, m.WindowDays, m.SQL, m.Label = kind, days, "SELECT "+string(key), string(key)
	return m
}

func healthMetrics() []Metric {
	return []Metric{
		hmetric("tp", models.AxisThroughput, models.KindWindow, 28),
		hmetric("team", models.AxisStability, models.KindWindow, 28, models.GateTeamSize),
		hmetric("qs", models.AxisQuality, models.KindStored, 0),
		hmetric("flow", models.AxisFlow, models.KindWindow, 28),
	}
}

// withOtherAxes adds stored metrics, which run no queries, on the axes healthMetrics leaves empty.
func withOtherAxes(d *Deps) {
	for _, axis := range []models.Axis{models.AxisCIHealth, models.AxisPredictability, models.AxisSustainability, models.AxisAILeverage} {
		d.Metrics = append(d.Metrics, hmetric(models.MetricKey("other_"+string(axis)), axis, models.KindStored, 0))
	}
}

func healthFacts() []Metric {
	return []Metric{
		factMetric(models.FactActivity, 28, "commits", "prs", "ci", "deploys", "issues", "prompts"),
		factMetric(models.FactContributors, 90), factMetric(models.FactSprintsPresent, 90), factMetric(models.FactCiOnAws, 0),
		factMetric(models.FactPrsPerDeploy, 28), factMetric(models.FactPromptsWithRepoURL, 28),
	}
}

func newHealthFixture(t *testing.T, edit ...func(*Deps)) *healthFixture {
	f := &healthFixture{
		calls:    &fakeMetricRunner{rows: map[models.QueryID]models.MetricRow{}},
		stored:   &fakeStoredValues{rows: map[models.MetricKey]*models.DailyValue{}},
		clock:    &fakeClock{t: baseEnd},
		pipeline: &fakePipeline{},
		project:  &fakeSettings{stored: StoredSettings{Settings: ProjectSettings{Timezone: "Asia/Karachi", ProductionEnvironments: []string{"prod"}}}},
		store:    &fakeHealthStore{},
		logger:   &recordingLogger{},
	}
	f.calls.rows["fact.activity"] = models.MetricRow{Value: fp(25), N: 25, Extras: map[string]*float64{
		"commits": fp(10), "prs": fp(5), "ci": fp(5), "deploys": fp(2), "issues": fp(3), "prompts": fp(0),
	}}
	f.calls.rows["fact.contributors"] = models.MetricRow{Value: fp(10)}
	registry, err := NewRegistry(&fakeRunner{spec: Spec{ID: "test.fake", SQL: "SELECT 1 AS n WHERE 1 IN @projects", MaxRows: 1}})
	require.NoError(t, err)
	deps := Deps{
		Scope: fakeScope{allowed: []string{"alpha"}}, Reader: &gorm.DB{}, Registry: registry, Cache: NewCache(f.clock.Now, 10),
		Now: f.clock.Now, Settings: f.project, Logger: f.logger,
		HealthSettings: f.store, Metrics: healthMetrics(),
		MetricRunner: f.calls, StoredValues: f.stored, Gate: NewHealthGate(8), QueryGate: NewQueryGate(4), PipelineState: f.pipeline, Facts: healthFacts(),
	}
	for _, e := range edit {
		e(&deps)
	}
	f.svc, err = NewInsights(deps)
	require.NoError(t, err)
	return f
}

func (f *healthFixture) health(t *testing.T, asOf string) models.HealthResponse {
	resp, err := f.svc.Health(context.Background(), Caller{Admin: true}, "alpha", asOf, "")
	require.NoError(t, err)
	return resp
}

func respAxis(t *testing.T, resp models.HealthResponse, axis models.Axis) models.HealthAxis {
	for _, a := range resp.Axes {
		if a.Key == axis {
			return a
		}
	}
	require.FailNow(t, "axis not in the response", axis)
	return models.HealthAxis{}
}

func respMetric(t *testing.T, resp models.HealthResponse, axis models.Axis, key models.MetricKey) models.HealthMetric {
	for _, m := range respAxis(t, resp, axis).Metrics {
		if m.Key == key {
			return m
		}
	}
	require.FailNow(t, "metric not in the response", key)
	return models.HealthMetric{}
}

func (f *healthFixture) heldComputedAt(axis models.Axis) (time.Time, bool) {
	slot, ok := f.svc.held.byProject["alpha"][axis]
	return slot.resp.ComputedAt, ok
}

func (f *healthFixture) heldAxes() []models.Axis {
	var out []models.Axis
	for _, axis := range models.Axes() {
		if _, ok := f.heldComputedAt(axis); ok {
			out = append(out, axis)
		}
	}
	return out
}

func TestHealthTimedOutAndFailedMetricsAreNotHeld(t *testing.T) {
	f := newHealthFixture(t)
	f.calls.errs = map[models.QueryID]errors.Error{
		"metric.tp":   errors.Timeout.New("the query took too long"),
		"metric.flow": errors.Default.New("boom"),
	}
	resp := f.health(t, "")

	tp := respMetric(t, resp, models.AxisThroughput, "tp")
	require.Equal(t, "timed_out", tp.Current.State)
	require.Equal(t, "error", respMetric(t, resp, models.AxisFlow, "flow").Current.State)
	require.True(t, respAxis(t, resp, models.AxisThroughput).Incomplete)
	require.True(t, respAxis(t, resp, models.AxisFlow).Incomplete)
	require.NotContains(t, f.heldAxes(), models.AxisThroughput)
	require.NotContains(t, f.heldAxes(), models.AxisFlow)
	require.Contains(t, f.heldAxes(), models.AxisStability, "the complete axes of the same request are held")
	require.Contains(t, f.heldAxes(), models.AxisQuality)

	before := len(f.calls.callsOf("metric.tp"))
	f.health(t, "")
	require.Greater(t, len(f.calls.callsOf("metric.tp")), before, "a failed metric runs again on the next request")
	require.Len(t, f.calls.callsOf("metric.qs"), 1, "stored metric runs live once for the current period and is cached")
}

func TestHealthDeadlineOnlyCoversTheWaitForASlot(t *testing.T) {
	release := make(chan struct{})
	f := newHealthFixture(t, func(d *Deps) {
		d.Gate = NewHealthGate(1)
		d.HealthDeadline = 50 * time.Millisecond
		d.SlotReserve = noReserve
	})
	f.calls.hold = map[models.QueryID]chan struct{}{}
	for _, id := range []models.QueryID{"metric.tp", "metric.team", "metric.qs", "metric.flow", "fact.activity", "fact.contributors"} {
		f.calls.hold[id] = release
	}
	done := make(chan models.HealthResponse)
	go func() { done <- f.health(t, "") }()

	select {
	case <-done:
		require.FailNow(t, "the request returned while a query was still running")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	resp := <-done

	timedOut := 0
	timedOutAxes := map[models.Axis]bool{}
	for _, axis := range resp.Axes {
		for _, m := range axis.Metrics {
			if m.Current.State == "timed_out" {
				timedOut++
				timedOutAxes[axis.Key] = true
				require.Contains(t, m.Current.Error, "no connection free before the request deadline")
			}
		}
	}
	require.GreaterOrEqual(t, timedOut, 3)
	// an axis with a timed-out metric is not held; an axis whose queries all fit the deadline may be
	for axis := range timedOutAxes {
		require.NotContains(t, f.heldAxes(), axis)
	}
}

func TestHealthConcurrentRequestsShareTheRun(t *testing.T) {
	f := newHealthFixture(t)
	release := make(chan struct{})
	f.calls.hold = map[models.QueryID]chan struct{}{"metric.tp": release}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f.health(t, "")
		}()
		if i == 0 {
			require.Eventually(t, func() bool { return len(f.calls.callsOf("metric.tp")) > 0 }, time.Second, time.Millisecond)
		}
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	want := map[models.QueryID]int{"metric.tp": 2, "metric.team": 2, "metric.flow": 2, "metric.qs": 1, "fact.activity": 2, "fact.contributors": 2}
	for id, n := range want {
		require.Len(t, f.calls.callsOf(id), n, id)
	}
}

func TestHealthRepeatIsServedFromTheRowCacheForFiveMinutes(t *testing.T) {
	f := newHealthFixture(t)
	first := f.health(t, "")
	require.False(t, first.Cached)
	calls := f.calls.total()

	f.clock.Advance(4 * time.Minute)
	second := f.health(t, "")
	require.True(t, second.Cached)
	require.Equal(t, calls, f.calls.total())

	f.clock.Advance(2 * time.Minute)
	third := f.health(t, "")
	require.False(t, third.Cached)
	require.Greater(t, f.calls.total(), calls)
}

func TestHealthWhileARunIsInFlight(t *testing.T) {
	t.Run("a held result is served as refreshing", func(t *testing.T) {
		f := newHealthFixture(t)
		first := f.health(t, "")
		calls := f.calls.total()
		f.clock.Advance(time.Minute)
		finished := f.clock.Now().Add(-time.Hour)
		f.pipeline.set(PipelineState{Running: true, LastFinishedAt: &finished, LastStatus: "TASK_COMPLETED"})

		resp := f.health(t, "")
		require.True(t, resp.Refreshing)
		require.True(t, resp.Cached)
		require.Equal(t, first.ComputedAt, resp.ComputedAt)
		require.Equal(t, calls, f.calls.total())
		require.NotNil(t, resp.LastRun)
		require.Equal(t, "TASK_COMPLETED", resp.LastRun.Status)
		require.Equal(t, first.Axes, resp.Axes)
	})

	t.Run("with nothing held it computes without caching", func(t *testing.T) {
		f := newHealthFixture(t)
		f.pipeline.set(PipelineState{Running: true})
		resp := f.health(t, "")
		require.True(t, resp.Refreshing)
		require.False(t, resp.Cached)
		require.NotZero(t, f.calls.total())
		require.Empty(t, f.svc.healthRunner.cache.entries)
		require.Empty(t, f.heldAxes())
	})

	t.Run("an asOf request never takes the held result", func(t *testing.T) {
		f := newHealthFixture(t)
		f.health(t, "")
		f.pipeline.set(PipelineState{Running: true})
		resp := f.health(t, "2026-12-05")
		require.False(t, resp.Cached)
		require.NotNil(t, resp.Window.AsOf)
	})
}

func TestHealthCancelledRunKeepsTheHeldResult(t *testing.T) {
	f := newHealthFixture(t)
	first := f.health(t, "")

	f.clock.Advance(10 * time.Minute)
	finished := f.clock.Now()
	f.pipeline.set(PipelineState{Running: false, LastFinishedAt: &finished, LastStatus: "TASK_CANCELLED"})
	f.calls.errs = map[models.QueryID]errors.Error{"metric.tp": errors.Default.New("boom")}
	incomplete := f.health(t, "")
	require.True(t, respAxis(t, incomplete, models.AxisThroughput).Incomplete)
	require.NotNil(t, incomplete.LastRun)
	require.Equal(t, "TASK_CANCELLED", incomplete.LastRun.Status)
	computedAt, held := f.heldComputedAt(models.AxisThroughput)
	require.True(t, held)
	require.Equal(t, first.ComputedAt, computedAt, "the failed axis keeps its older slot")
	computedAt, _ = f.heldComputedAt(models.AxisStability)
	require.Equal(t, incomplete.ComputedAt, computedAt, "the complete axes move forward")

	f.pipeline.set(PipelineState{Running: true})
	served := f.health(t, "")
	require.Equal(t, first.ComputedAt, served.ComputedAt)

	f.calls.errs = nil
	f.pipeline.set(PipelineState{Running: false})
	f.clock.Advance(10 * time.Minute)
	fresh := f.health(t, "")
	require.True(t, fresh.ComputedAt.After(first.ComputedAt))
	computedAt, _ = f.heldComputedAt(models.AxisThroughput)
	require.Equal(t, fresh.ComputedAt, computedAt)
}

func TestHealthPipelineStateFailureIsNotRefreshingAndNotHeld(t *testing.T) {
	f := newHealthFixture(t, withOtherAxes)
	f.pipeline.err = errors.Default.New("db down")
	f.pipeline.state = PipelineState{Running: true, LastStatus: "TASK_FAILED"}
	resp := f.health(t, "")
	require.False(t, resp.Refreshing)
	require.Nil(t, resp.LastRun)
	require.Empty(t, f.heldAxes())
	require.Len(t, f.logger.warned(), 1)
}

func TestHealthStoredMetric(t *testing.T) {
	f := newHealthFixture(t)
	f.stored.rows["qs"] = &models.DailyValue{Value: fp(3), N: 4}
	resp := f.health(t, "")
	qs := respMetric(t, resp, models.AxisQuality, "qs")

	require.Len(t, f.calls.callsOf("metric.qs"), 1, "the current value runs live")
	require.Equal(t, MetricWindow{From: baseEnd, To: baseEnd}, f.calls.callsOf("metric.qs")[0].window)
	prevEnd := baseEnd.AddDate(0, 0, -28)
	require.Equal(t, []storedCall{{"qs", prevEnd, 7 * 24 * time.Hour}}, f.stored.calls)
	require.Equal(t, prevEnd, qs.Previous.End)
	require.Equal(t, 3.0, *qs.Previous.Value)
	require.EqualValues(t, 4, qs.Previous.N)
	require.Equal(t, "ok", qs.Previous.State)
	require.Equal(t, baseEnd, qs.Current.End)
}

func TestHealthAsOf(t *testing.T) {
	t.Run("moves the end to the end of that day in the project's timezone", func(t *testing.T) {
		f := newHealthFixture(t)
		resp := f.health(t, "2026-12-05")
		wantEnd := time.Date(2026, 12, 5, 19, 0, 0, 0, time.UTC)
		require.Equal(t, wantEnd, resp.Window.End)
		require.Equal(t, "2026-12-05", *resp.Window.AsOf)
		var ends []time.Time
		for _, c := range f.calls.callsOf("metric.tp") {
			ends = append(ends, c.window.To)
		}
		require.Contains(t, ends, wantEnd)
		require.Equal(t, wantEnd, respMetric(t, resp, models.AxisThroughput, "tp").Current.End)
	})

	t.Run("a stored metric with no row in range has no data and nothing runs live", func(t *testing.T) {
		f := newHealthFixture(t)
		resp := f.health(t, "2026-12-05")
		qs := respMetric(t, resp, models.AxisQuality, "qs")
		require.Equal(t, "no_data", qs.Current.State)
		require.Equal(t, "no_data", qs.Previous.State)
		require.Empty(t, f.calls.callsOf("metric.qs"))
		var ends []time.Time
		for _, c := range f.stored.calls {
			ends = append(ends, c.end)
		}
		require.Contains(t, ends, time.Date(2026, 12, 5, 19, 0, 0, 0, time.UTC))
	})

	t.Run("today is clamped to now", func(t *testing.T) {
		f := newHealthFixture(t)
		resp := f.health(t, "2026-12-09")
		require.Equal(t, baseEnd, resp.Window.End)
	})

	t.Run("the date is read in the project's timezone", func(t *testing.T) {
		f := newHealthFixture(t)
		f.clock.t = time.Date(2026, 12, 9, 20, 0, 0, 0, time.UTC)
		resp := f.health(t, "2026-12-10")
		require.Equal(t, f.clock.Now(), resp.Window.End)
	})

	t.Run("an unusable zone falls back to the default", func(t *testing.T) {
		f := newHealthFixture(t)
		f.project.stored.Settings.Timezone = "Mars/Olympus"
		resp := f.health(t, "2026-12-05")
		require.Equal(t, time.Date(2026, 12, 5, 19, 0, 0, 0, time.UTC), resp.Window.End)
	})

	cases := []struct {
		name string
		asOf string
	}{
		{"a future date", "2026-12-10"},
		{"a bad format", "09-12-2026"},
		{"a timestamp", "2026-12-05T10:00:00Z"},
	}
	for _, tc := range cases {
		t.Run(tc.name+" is a 400", func(t *testing.T) {
			f := newHealthFixture(t)
			_, err := f.svc.Health(context.Background(), Caller{}, "alpha", tc.asOf, "")
			require.Error(t, err)
			require.Equal(t, 400, err.GetType().GetHttpCode())
			require.Zero(t, f.calls.total())
		})
	}
}

func TestHealthFactFailureGatesTheMetricAndItsAxisIsNotHeld(t *testing.T) {
	f := newHealthFixture(t)
	f.calls.errs = map[models.QueryID]errors.Error{"fact.contributors": errors.Default.New("boom")}
	resp := f.health(t, "")
	team := respMetric(t, resp, models.AxisStability, "team")
	require.NotNil(t, team.Current.Gate)
	require.Equal(t, "gate fact unavailable", team.Current.Gate.Reason)
	require.True(t, respAxis(t, resp, models.AxisStability).Incomplete)
	require.NotContains(t, f.heldAxes(), models.AxisStability)
	require.Contains(t, f.heldAxes(), models.AxisThroughput)
}

func TestHealthActivityFailureIsNotHeld(t *testing.T) {
	f := newHealthFixture(t)
	f.calls.errs = map[models.QueryID]errors.Error{"fact.activity": errors.Default.New("boom")}
	resp := f.health(t, "")
	require.Equal(t, string(LivenessUnknown), resp.Liveness)
	require.Empty(t, f.heldAxes())
}

func TestHealthRequiresAnAllowedProject(t *testing.T) {
	f := newHealthFixture(t)
	_, err := f.svc.Health(context.Background(), Caller{}, "other", "", "")
	require.Error(t, err)
	require.Equal(t, 404, err.GetType().GetHttpCode())
	_, err = f.svc.Trend(context.Background(), Caller{}, "other", "flow", "")
	require.Error(t, err)
	require.Equal(t, 404, err.GetType().GetHttpCode())
	require.Zero(t, f.calls.total())
}

func TestHealthRedactsErrorsForNonAdmins(t *testing.T) {
	f := newHealthFixture(t)
	f.calls.errs = map[models.QueryID]errors.Error{"metric.tp": errors.Default.New("secret table name")}
	ctx := context.Background()

	nonAdmin, err := f.svc.Health(ctx, Caller{}, "alpha", "", "")
	require.NoError(t, err)
	require.Empty(t, respMetric(t, nonAdmin, models.AxisThroughput, "tp").Current.Error)
	require.Equal(t, "error", respMetric(t, nonAdmin, models.AxisThroughput, "tp").Current.State)

	admin, err := f.svc.Health(ctx, Caller{Admin: true}, "alpha", "", "")
	require.NoError(t, err)
	require.Contains(t, respMetric(t, admin, models.AxisThroughput, "tp").Current.Error, "secret table name")

	trend, err := f.svc.Trend(ctx, Caller{}, "alpha", "throughput", "")
	require.NoError(t, err)
	for _, p := range trend.Points {
		for _, m := range p.Metrics {
			require.Empty(t, m.Error)
		}
	}
	adminTrend, err := f.svc.Trend(ctx, Caller{Admin: true}, "alpha", "throughput", "")
	require.NoError(t, err)
	require.Contains(t, adminTrend.Points[0].Metrics[0].Error, "secret table name")
}

func TestHealthSettingsChangeScoresWithoutRerunning(t *testing.T) {
	f := newHealthFixture(t, withOtherAxes)
	before := f.health(t, "")
	calls := f.calls.total()
	tp := respMetric(t, before, models.AxisThroughput, "tp")
	require.NotNil(t, tp.Current.Score)

	anchors := []*float64{fp(1), fp(0.8), fp(0.6), fp(0.4)}
	_, err := f.svc.PutHealthSettings(context.Background(), Caller{Admin: true}, models.HealthSettingsRequest{
		Metrics: map[models.MetricKey]models.HealthMetricPatch{"tp": {Anchors: &anchors}},
	})
	require.NoError(t, err)
	f.store.rows = append(f.store.rows, f.store.applied[0]...)

	after := f.health(t, "")
	require.Equal(t, calls, f.calls.total())
	require.NotEqual(t, *tp.Current.Score, *respMetric(t, after, models.AxisThroughput, "tp").Current.Score)
}

func TestTrend(t *testing.T) {
	f := newHealthFixture(t)
	f.health(t, "")
	resp, err := f.svc.Trend(context.Background(), Caller{Admin: true}, "alpha", "throughput", "")
	require.NoError(t, err)

	require.Len(t, resp.Points, 8)
	for i, p := range resp.Points {
		require.Equal(t, baseEnd.AddDate(0, 0, -7*i), p.End, i)
		require.Len(t, p.Metrics, 1)
		require.Equal(t, models.MetricKey("tp"), p.Metrics[0].Key)
	}
	require.Equal(t, models.AxisThroughput, resp.Axis)
	require.Len(t, f.calls.callsOf("metric.tp"), 8, "the ends the health request already ran are reused")
}

func TestTrendStoredMetricIsLiveOnlyAtTheNewestEnd(t *testing.T) {
	t.Run("without asOf", func(t *testing.T) {
		f := newHealthFixture(t)
		_, err := f.svc.Trend(context.Background(), Caller{}, "alpha", "quality", "")
		require.NoError(t, err)
		require.Len(t, f.calls.callsOf("metric.qs"), 1)
		require.Len(t, f.stored.calls, 7)
	})
	t.Run("with asOf", func(t *testing.T) {
		f := newHealthFixture(t)
		_, err := f.svc.Trend(context.Background(), Caller{}, "alpha", "quality", "2026-12-05")
		require.NoError(t, err)
		require.Empty(t, f.calls.callsOf("metric.qs"))
		require.Len(t, f.stored.calls, 8)
	})
}

func TestTrendRejectsAnUnknownAxis(t *testing.T) {
	f := newHealthFixture(t)
	_, err := f.svc.Trend(context.Background(), Caller{}, "alpha", "bogus", "")
	require.Error(t, err)
	require.Equal(t, 400, err.GetType().GetHttpCode())
}

func TestTrendWhileARunIsInFlightDoesNotCache(t *testing.T) {
	f := newHealthFixture(t)
	f.pipeline.set(PipelineState{Running: true})
	resp, err := f.svc.Trend(context.Background(), Caller{}, "alpha", "throughput", "")
	require.NoError(t, err)
	require.True(t, resp.Refreshing)
	require.Empty(t, f.svc.healthRunner.cache.entries)
}

func (f *healthFixture) healthAxis(t *testing.T, axis models.Axis) models.HealthResponse {
	resp, err := f.svc.Health(context.Background(), Caller{Admin: true}, "alpha", "", string(axis))
	require.NoError(t, err)
	return resp
}

func TestHealthAxisRequestReturnsOneAxisAndNoOverall(t *testing.T) {
	f := newHealthFixture(t)
	resp := f.healthAxis(t, models.AxisStability)

	require.Nil(t, resp.Overall)
	require.Len(t, resp.Axes, 1)
	require.Equal(t, models.AxisStability, resp.Axes[0].Key)
	require.Equal(t, "team", string(resp.Axes[0].Metrics[0].Key))
	require.NotEqual(t, string(LivenessUnknown), resp.Liveness)
	require.Equal(t, baseEnd, resp.Window.End)
	require.False(t, resp.Cached)
	require.NotNil(t, f.health(t, "").Overall, "a full request still has an overall")
}

func TestHealthAxisRequestRunsOnlyThatAxisAndItsFacts(t *testing.T) {
	f := newHealthFixture(t)
	f.healthAxis(t, models.AxisStability)

	require.Len(t, f.calls.callsOf("metric.team"), 2)
	require.Len(t, f.calls.callsOf("fact.contributors"), 2)
	require.Len(t, f.calls.callsOf("fact.activity"), 2)
	require.Equal(t, 6, f.calls.total(), "no other metric or fact ran")
}

func TestHealthRejectsAnUnknownAxis(t *testing.T) {
	f := newHealthFixture(t)
	_, err := f.svc.Health(context.Background(), Caller{}, "alpha", "", "bogus")
	require.Error(t, err)
	require.Equal(t, errors.BadInput.GetHttpCode(), err.GetType().GetHttpCode())
	require.Zero(t, f.calls.total())
}

func TestHealthFullRequestAfterAllAxisRequestsRunsNoQuery(t *testing.T) {
	f := newHealthFixture(t)
	for _, axis := range models.Axes() {
		f.healthAxis(t, axis)
	}
	before := f.calls.total()
	resp := f.health(t, "")
	require.Equal(t, before, f.calls.total())
	require.True(t, resp.Cached)
	require.NotNil(t, resp.Overall)
	require.Len(t, resp.Axes, len(models.Axes()))
}

func TestHealthAxisRequestsHoldTheirAxes(t *testing.T) {
	f := allAxesFixture(t)
	for i, axis := range models.Axes() {
		f.healthAxis(t, axis)
		require.Len(t, f.heldAxes(), i+1)
		_, ok := f.heldComputedAt(axis)
		require.True(t, ok, axis)
	}
}

// allAxesFixture has one metric on each axis, each with its own value, so an overall is scored.
func allAxesFixture(t *testing.T) *healthFixture {
	var metrics []Metric
	for _, axis := range models.Axes() {
		metrics = append(metrics, hmetric(models.MetricKey("m_"+string(axis)), axis, models.KindWindow, 28))
	}
	f := newHealthFixture(t, func(d *Deps) { d.Metrics = metrics })
	for i, axis := range models.Axes() {
		f.calls.rows[models.QueryID("metric.m_"+string(axis))] = models.MetricRow{Value: fp(float64(50 + 7*i)), N: 10}
	}
	return f
}

// refreshingAfterAxisRequests holds every axis from its own request, one minute apart, then starts a run.
func refreshingAfterAxisRequests(t *testing.T) (*healthFixture, map[models.Axis]models.HealthResponse) {
	f := allAxesFixture(t)
	first := map[models.Axis]models.HealthResponse{}
	for _, axis := range models.Axes() {
		first[axis] = f.healthAxis(t, axis)
		f.clock.Advance(time.Minute)
	}
	finished := f.clock.Now().Add(-time.Hour)
	f.pipeline.set(PipelineState{Running: true, LastFinishedAt: &finished, LastStatus: "TASK_COMPLETED"})
	return f, first
}

func TestHealthWhileRefreshingAnAxisRequestServesItsHeldAxis(t *testing.T) {
	f, first := refreshingAfterAxisRequests(t)
	before := f.calls.total()
	for _, axis := range models.Axes() {
		resp := f.healthAxis(t, axis)
		require.True(t, resp.Refreshing, axis)
		require.True(t, resp.Cached, axis)
		require.Nil(t, resp.Overall)
		require.Len(t, resp.Axes, 1)
		require.Equal(t, axis, resp.Axes[0].Key)
		require.Equal(t, first[axis].ComputedAt, resp.ComputedAt, axis)
		require.Equal(t, first[axis].Axes, resp.Axes)
		require.NotNil(t, resp.LastRun)
		require.Equal(t, "TASK_COMPLETED", resp.LastRun.Status)
	}
	require.Equal(t, before, f.calls.total())
}

func TestHealthWhileRefreshingAFullRequestIsAssembledFromTheHeldAxes(t *testing.T) {
	f, first := refreshingAfterAxisRequests(t)
	before := f.calls.total()
	resp := f.health(t, "")
	require.Equal(t, before, f.calls.total())
	require.True(t, resp.Refreshing)
	require.True(t, resp.Cached)
	require.NotNil(t, resp.LastRun)
	require.Len(t, resp.Axes, len(models.Axes()))
	for i, axis := range models.Axes() {
		require.Equal(t, axis, resp.Axes[i].Key)
		require.Equal(t, first[axis].Axes[0], resp.Axes[i])
	}
	require.Equal(t, first[models.Axes()[0]].ComputedAt, resp.ComputedAt, "the oldest slot")
	newest := first[models.Axes()[len(models.Axes())-1]]
	require.Equal(t, newest.Window, resp.Window)
	require.Equal(t, newest.Liveness, resp.Liveness)

	f.pipeline.set(PipelineState{})
	f.clock.Advance(10 * time.Minute)
	live := f.health(t, "")
	require.NotNil(t, live.Overall.Score)
	require.Equal(t, live.Overall, resp.Overall)
}

func TestHealthWhileRefreshingOverallFollowsTheCurrentAxisWeights(t *testing.T) {
	f, _ := refreshingAfterAxisRequests(t)
	held := f.health(t, "")
	require.NotNil(t, held.Overall)

	_, err := f.svc.PutHealthSettings(context.Background(), Caller{Admin: true}, models.HealthSettingsRequest{
		AxisWeights: map[models.Axis]*float64{models.AxisThroughput: fp(0)},
	})
	require.NoError(t, err)
	f.store.rows = append(f.store.rows, f.store.applied[0]...)
	reweighted := f.health(t, "")
	require.Equal(t, held.Overall.AxesScored-1, reweighted.Overall.AxesScored)
}

func TestHealthWhileRefreshingWithSomeAxesHeldAFullRequestComputesLive(t *testing.T) {
	f := allAxesFixture(t)
	f.healthAxis(t, models.AxisFlow)
	f.healthAxis(t, models.AxisQuality)
	f.pipeline.set(PipelineState{Running: true})
	before := f.calls.total()

	resp := f.health(t, "")
	require.Greater(t, f.calls.total(), before)
	require.False(t, resp.Cached)
	require.True(t, resp.Refreshing)
	require.Len(t, f.heldAxes(), 2, "a live run during a pipeline run stores nothing")
}

func TestHealthAnOlderResultDoesNotReplaceANewerOne(t *testing.T) {
	f := newHealthFixture(t)
	f.healthAxis(t, models.AxisFlow)
	newer, _ := f.heldComputedAt(models.AxisFlow)
	f.svc.held.put("alpha", models.AxisFlow, "", models.HealthResponse{ComputedAt: newer.Add(-time.Hour)})
	got, _ := f.heldComputedAt(models.AxisFlow)
	require.Equal(t, newer, got)
}

func TestHealthAnAxisThatTimedOutDoesNotReplaceItsHeldSlot(t *testing.T) {
	f := newHealthFixture(t)
	first := f.healthAxis(t, models.AxisThroughput)
	f.clock.Advance(10 * time.Minute)
	f.calls.errs = map[models.QueryID]errors.Error{"metric.tp": errors.Timeout.New("the query took too long")}
	failed := f.healthAxis(t, models.AxisThroughput)
	require.Equal(t, "timed_out", failed.Axes[0].Metrics[0].Current.State)
	got, _ := f.heldComputedAt(models.AxisThroughput)
	require.Equal(t, first.ComputedAt, got)
}

func TestHealthAHeldAxisSurvivesACancelledRun(t *testing.T) {
	f := newHealthFixture(t)
	first := f.healthAxis(t, models.AxisFlow)
	f.pipeline.set(PipelineState{Running: true})
	require.Equal(t, first.ComputedAt, f.healthAxis(t, models.AxisFlow).ComputedAt)

	f.clock.Advance(10 * time.Minute)
	finished := f.clock.Now()
	f.pipeline.set(PipelineState{LastFinishedAt: &finished, LastStatus: "TASK_CANCELLED"})
	f.calls.errs = map[models.QueryID]errors.Error{"metric.flow": errors.Default.New("boom")}
	require.True(t, f.healthAxis(t, models.AxisFlow).Axes[0].Incomplete)

	f.pipeline.set(PipelineState{Running: true, LastFinishedAt: &finished, LastStatus: "TASK_CANCELLED"})
	again := f.healthAxis(t, models.AxisFlow)
	require.True(t, again.Cached)
	require.Equal(t, first.ComputedAt, again.ComputedAt)
	require.Equal(t, "TASK_CANCELLED", again.LastRun.Status)
}

func TestHealthAxisRequestWhileRefreshingWithNothingHeldComputesLive(t *testing.T) {
	f := newHealthFixture(t)
	f.pipeline.set(PipelineState{Running: true})
	resp := f.healthAxis(t, models.AxisFlow)
	require.Len(t, resp.Axes, 1)
	require.Greater(t, f.calls.total(), 0)
	require.Empty(t, f.svc.healthRunner.cache.entries)
}

func TestHealthWhileRefreshingAScoringSettingsChangeIsNotServedFromTheHeldAxes(t *testing.T) {
	f, _ := refreshingAfterAxisRequests(t)
	_, err := f.svc.PutHealthSettings(context.Background(), Caller{Admin: true}, models.HealthSettingsRequest{
		AxisWeights: map[models.Axis]*float64{models.AxisThroughput: fp(0.5)},
	})
	require.NoError(t, err)
	f.store.rows = append(f.store.rows, f.store.applied[0]...)

	before := f.calls.total()
	axis := f.healthAxis(t, models.AxisThroughput)
	require.Greater(t, f.calls.total(), before, "the held axis was scored with the old settings")
	require.False(t, axis.Cached)
	require.True(t, axis.Refreshing)
	require.Equal(t, 0.5, axis.Axes[0].Weight)

	before = f.calls.total()
	full := f.health(t, "")
	require.Greater(t, f.calls.total(), before)
	require.False(t, full.Cached)
	require.Equal(t, 0.5, respAxis(t, full, models.AxisThroughput).Weight)
	require.Len(t, f.heldAxes(), len(models.Axes()), "the old slots stay until a complete run replaces them")
}

func TestHealthWhileRefreshingAProjectSettingsChangeIsNotServedFromTheHeldAxes(t *testing.T) {
	f, _ := refreshingAfterAxisRequests(t)
	f.project.stored.Settings.Timezone = "America/New_York"

	before := f.calls.total()
	axis := f.healthAxis(t, models.AxisFlow)
	require.Greater(t, f.calls.total(), before, "the held axis was scored with the old project settings")
	require.False(t, axis.Cached)

	before = f.calls.total()
	full := f.health(t, "")
	require.Greater(t, f.calls.total(), before)
	require.False(t, full.Cached)
}

func TestHealthSurvivesAPanickingMetric(t *testing.T) {
	f := newHealthFixture(t)
	f.calls.panics = map[models.QueryID]bool{"metric.tp": true}
	resp := f.health(t, "")

	tp := respMetric(t, resp, models.AxisThroughput, "tp")
	require.Equal(t, "error", tp.Current.State)
	require.Equal(t, metricPanicMessage, tp.Current.Error)
	require.Equal(t, "ok", respMetric(t, resp, models.AxisFlow, "flow").Current.State)
	require.Len(t, f.logger.errored(), len(f.calls.callsOf("metric.tp")), "one line per panicked query: current and previous period")
	for _, line := range f.logger.errored() {
		require.Contains(t, line, "panicked")
	}

	before := len(f.calls.callsOf("metric.tp"))
	f.health(t, "")
	require.Greater(t, len(f.calls.callsOf("metric.tp")), before, "a panicked metric is not cached")
}

func TestHealthAndTrendReturnAPanicAsAnError(t *testing.T) {
	f := newHealthFixture(t)
	f.store.panics = true

	_, err := f.svc.Health(context.Background(), Caller{Admin: true}, "alpha", "", "")
	require.Error(t, err)
	require.Contains(t, err.Error(), "panicked")

	_, err = f.svc.Trend(context.Background(), Caller{Admin: true}, "alpha", "throughput", "")
	require.Error(t, err)
	require.Contains(t, err.Error(), "panicked")
}

func TestHealthDropsQueuedRowsWhenEveryCallerHasLeft(t *testing.T) {
	gate := NewHealthGate(1)
	require.NoError(t, gate.Acquire(context.Background()))
	f := newHealthFixture(t, func(d *Deps) { d.Gate = gate })

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	_, err := f.svc.Health(ctx, Caller{Admin: true}, "alpha", "", "")
	require.Error(t, err)

	time.Sleep(50 * time.Millisecond)
	gate.Release()
	time.Sleep(200 * time.Millisecond)
	require.Zero(t, f.calls.total())
}

func TestHealthAxisWithWeightZeroRunsNoQueries(t *testing.T) {
	f := newHealthFixture(t, withOtherAxes)
	_, err := f.svc.PutHealthSettings(context.Background(), Caller{Admin: true}, models.HealthSettingsRequest{
		AxisWeights: map[models.Axis]*float64{models.AxisThroughput: fp(0)},
	})
	require.NoError(t, err)
	f.store.rows = append(f.store.rows, f.store.applied[0]...)

	resp := f.health(t, "")
	require.True(t, respAxis(t, resp, models.AxisThroughput).Disabled)
	require.Empty(t, f.calls.callsOf("metric.tp"))
	require.NotEmpty(t, f.calls.callsOf("metric.flow"), "weighted axes still run")

	// a page that counts an axis's metrics needs a list, for members too
	member, err := f.svc.Health(context.Background(), Caller{}, "alpha", "", string(models.AxisThroughput))
	require.NoError(t, err)
	require.NotNil(t, respAxis(t, member, models.AxisThroughput).Metrics)
	trend, err := f.svc.Trend(context.Background(), Caller{}, "alpha", string(models.AxisThroughput), "")
	require.NoError(t, err)
	require.NotEmpty(t, trend.Points)
	require.NotNil(t, trend.Points[0].Metrics)
}

func TestForgetProjectDropsItsHeldResults(t *testing.T) {
	f := newHealthFixture(t)
	f.health(t, "")
	require.NotEmpty(t, f.heldAxes())

	f.svc.ForgetProject("other")
	require.NotEmpty(t, f.heldAxes(), "another project keeps these")
	f.svc.ForgetProject("alpha")
	require.Empty(t, f.heldAxes())
}

func TestHealthRowCacheMissesAfterAPipelineOfTheProjectOrOneSharingAScopeFinishes(t *testing.T) {
	f := newHealthFixture(t)
	f.health(t, "")
	calls := f.calls.total()

	finished := f.clock.Now()
	f.pipeline.set(PipelineState{DataFinishedAt: &finished})
	resp := f.health(t, "")
	require.False(t, resp.Cached)
	require.Greater(t, f.calls.total(), calls)
}

func TestHealthIsNotCachedWhenRowsTimedOutOnASlot(t *testing.T) {
	gate := NewHealthGate(1)
	require.NoError(t, gate.Acquire(context.Background()))
	f := newHealthFixture(t, func(d *Deps) {
		d.Gate = gate
		d.HealthDeadline = 50 * time.Millisecond
	})

	resp := f.health(t, "")
	require.Zero(t, f.calls.total())
	require.False(t, resp.Cached)
}

func TestHealthDeadlineCountsTheReadsBeforeTheRun(t *testing.T) {
	gate := NewHealthGate(1)
	require.NoError(t, gate.Acquire(context.Background()))
	f := newHealthFixture(t, func(d *Deps) {
		d.Gate = gate
		d.HealthDeadline = 400 * time.Millisecond
		d.SlotReserve = noReserve
	})
	f.pipeline.advance = func() { f.clock.Advance(300 * time.Millisecond) }

	start := time.Now()
	f.health(t, "")
	require.Less(t, time.Since(start), 250*time.Millisecond)
}

func TestHealthAxisRequestForAWeightZeroAxisRunsNothingAndIsNotCached(t *testing.T) {
	f := newHealthFixture(t, withOtherAxes)
	_, err := f.svc.PutHealthSettings(context.Background(), Caller{Admin: true}, models.HealthSettingsRequest{
		AxisWeights: map[models.Axis]*float64{models.AxisThroughput: fp(0)},
	})
	require.NoError(t, err)
	f.store.rows = append(f.store.rows, f.store.applied[0]...)

	resp := f.healthAxis(t, models.AxisThroughput)
	require.True(t, resp.Axes[0].Disabled)
	require.False(t, resp.Cached)
	require.Zero(t, f.calls.total())
}
