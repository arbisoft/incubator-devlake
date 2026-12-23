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
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
)

var baseEnd = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

type runCall struct {
	id     models.QueryID
	window MetricWindow
}

// fakeMetricRunner answers from rows and errs, and can hold a metric until its channel is closed.
type fakeMetricRunner struct {
	mu    sync.Mutex
	calls []runCall
	rows  map[models.QueryID]models.MetricRow
	errs  map[models.QueryID]errors.Error
	hold  map[models.QueryID]chan struct{}
	ctxs  []context.Context

	panics map[models.QueryID]bool
}

func (f *fakeMetricRunner) Run(ctx context.Context, metric Metric, _ string, window MetricWindow) (models.MetricRow, errors.Error) {
	f.mu.Lock()
	f.calls = append(f.calls, runCall{metric.ID(), window})
	f.ctxs = append(f.ctxs, ctx)
	hold := f.hold[metric.ID()]
	row, hasRow := f.rows[metric.ID()]
	err := f.errs[metric.ID()]
	panics := f.panics[metric.ID()]
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	if panics {
		panic("metric exploded")
	}
	if err != nil {
		return models.MetricRow{}, err
	}
	if !hasRow {
		return models.MetricRow{Value: fp(1), N: 10}, nil
	}
	return row, nil
}

func (f *fakeMetricRunner) callsOf(id models.QueryID) []runCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []runCall
	for _, c := range f.calls {
		if c.id == id {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeMetricRunner) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type storedCall struct {
	key    models.MetricKey
	end    time.Time
	maxAge time.Duration
}

type fakeStoredValues struct {
	mu    sync.Mutex
	rows  map[models.MetricKey]*models.DailyValue
	err   errors.Error
	calls []storedCall
}

func (f *fakeStoredValues) LatestAtOrBefore(_ string, key models.MetricKey, end time.Time, maxAge time.Duration) (*models.DailyValue, errors.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, storedCall{key, end, maxAge})
	if f.err != nil {
		return nil, f.err
	}
	return f.rows[key], nil
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type runnerFixture struct {
	runner *HealthRunner
	calls  *fakeMetricRunner
	stored *fakeStoredValues
	clock  *fakeClock
	gate   *HealthGate
}

func newRunnerFixture(t *testing.T, slots int, facts ...Metric) runnerFixture {
	f := runnerFixture{
		calls:  &fakeMetricRunner{},
		stored: &fakeStoredValues{rows: map[models.MetricKey]*models.DailyValue{}},
		clock:  &fakeClock{t: baseEnd},
		gate:   NewHealthGate(slots),
	}
	f.runner = newHealthRunner(healthRunnerDeps{
		Gate: f.gate, Runner: f.calls, Stored: f.stored, Facts: facts, Now: f.clock.Now, Logger: &recordingLogger{},
	})
	return f
}

func windowMetric(key models.MetricKey, days int, gates ...models.Gate) Metric {
	m := testMetric(key, models.AxisThroughput, 1, 1, gates...)
	m.Kind, m.WindowDays, m.SQL = models.KindWindow, days, "SELECT "+string(key)
	return m
}

func factMetric(key models.MetricKey, days int, extras ...string) Metric {
	return Metric{Key: key, Kind: models.KindFact, WindowDays: days, Extras: extras, SQL: "SELECT " + string(key)}
}

func deadlineCtx(t *testing.T, d time.Duration) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

func noReserve(Metric) time.Duration { return 0 }

// useNoReserve rebuilds the runner so a short deadline still lets a row wait for a slot.
func (f *runnerFixture) useNoReserve() {
	f.runner = newHealthRunner(healthRunnerDeps{
		Gate: f.gate, Runner: f.calls, Stored: f.stored, Now: f.clock.Now, Logger: &recordingLogger{}, SlotReserve: noReserve,
	})
}

func opts(t *testing.T) runOptions { return runOptions{Deadline: deadlineCtx(t, time.Minute)} }

func TestHealthGate(t *testing.T) {
	gate := NewHealthGate(2)
	require.NoError(t, gate.Acquire(context.Background()))
	require.NoError(t, gate.AcquireFact(context.Background()))

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, gate.Acquire(ctx), context.DeadlineExceeded)

	gate.Release()
	require.NoError(t, gate.Acquire(context.Background()))
}

func TestHealthGateKeepsASlotForFacts(t *testing.T) {
	gate := NewHealthGate(3)
	require.NoError(t, gate.Acquire(context.Background()))
	require.NoError(t, gate.Acquire(context.Background()))

	require.ErrorIs(t, gate.Acquire(deadlineCtx(t, 50*time.Millisecond)), context.DeadlineExceeded)
	require.NoError(t, gate.AcquireFact(deadlineCtx(t, 50*time.Millisecond)))

	gate.ReleaseFact()
	gate.Release()
	gate.Release()
}

func TestQueryGateLetsEverySlotRunAQuery(t *testing.T) {
	gate := NewQueryGate(3)
	for i := 0; i < 3; i++ {
		require.NoError(t, gate.Acquire(deadlineCtx(t, 50*time.Millisecond)))
	}
}

func TestHealthGateEndedContextWinsOverAFreeSlot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, NewHealthGate(1).Acquire(ctx), context.Canceled)
}

func TestMetricRowCache(t *testing.T) {
	clock := &fakeClock{t: baseEnd}
	cache := newMetricRowCache(clock.Now, 5*time.Minute, 2)
	cache.set("a", MetricResult{Row: models.MetricRow{N: 1}})
	got, ok := cache.get("a")
	require.True(t, ok)
	require.EqualValues(t, 1, got.Row.N)

	clock.Advance(5 * time.Minute)
	_, ok = cache.get("a")
	require.False(t, ok, "an entry expires after the ttl")

	cache.set("a", MetricResult{})
	clock.Advance(time.Minute)
	cache.set("b", MetricResult{})
	clock.Advance(time.Minute)
	cache.set("c", MetricResult{})
	_, aOK := cache.get("a")
	_, bOK := cache.get("b")
	_, cOK := cache.get("c")
	require.False(t, aOK, "the soonest to expire goes first when full")
	require.True(t, bOK)
	require.True(t, cOK)

	clock.Advance(4*time.Minute + 30*time.Second)
	cache.set("d", MetricResult{})
	require.Len(t, cache.entries, 2, "expired entries go before live ones")
	_, dOK := cache.get("d")
	require.True(t, dOK)
}

func TestRowCacheKey(t *testing.T) {
	m := windowMetric("a", 28)
	w := MetricWindow{From: baseEnd.AddDate(0, 0, -28), To: baseEnd}
	base := rowKey("alpha", m, w, "h1")
	other := windowMetric("a", 28)
	other.SQL = "SELECT 2"
	cases := []struct {
		name string
		key  string
	}{
		{"project", rowKey("beta", m, w, "h1")},
		{"metric", rowKey("alpha", windowMetric("b", 28), w, "h1")},
		{"from", rowKey("alpha", m, MetricWindow{From: w.From.Add(time.Hour), To: w.To}, "h1")},
		{"to", rowKey("alpha", m, MetricWindow{From: w.From, To: w.To.Add(time.Hour)}, "h1")},
		{"sql", rowKey("alpha", other, w, "h1")},
		{"settings", rowKey("alpha", m, w, "h2")},
	}
	for _, tc := range cases {
		require.NotEqual(t, base, tc.key, tc.name)
	}
	inZone := MetricWindow{From: w.From.In(time.FixedZone("x", 3600)), To: w.To.In(time.FixedZone("x", 3600))}
	require.Equal(t, base, rowKey("alpha", m, inZone, "h1"), "the key uses UTC instants")
}

func TestSettingsHashFollowsTimezoneAndEnvironments(t *testing.T) {
	a := settingsHash(ProjectSettings{Timezone: "Asia/Karachi", ProductionEnvironments: []string{"prod"}})
	require.Equal(t, a, settingsHash(ProjectSettings{Timezone: "Asia/Karachi", ProductionEnvironments: []string{"prod"}}))
	require.NotEqual(t, a, settingsHash(ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod"}}))
	require.NotEqual(t, a, settingsHash(ProjectSettings{Timezone: "Asia/Karachi", ProductionEnvironments: []string{"prod", "live"}}))
}

func TestRunBuildsTheWindowFromTheEnd(t *testing.T) {
	f := newRunnerFixture(t, 4)
	tasks := []metricTask{
		{Metric: windowMetric("w28", 28), End: baseEnd},
		{Metric: windowMetric("w0", 0), End: baseEnd},
	}
	_, ran := f.runner.Run("alpha", "h", tasks, opts(t))
	require.True(t, ran)
	require.Equal(t, MetricWindow{From: baseEnd.AddDate(0, 0, -28), To: baseEnd}, f.calls.callsOf("metric.w28")[0].window)
	require.Equal(t, MetricWindow{From: baseEnd, To: baseEnd}, f.calls.callsOf("metric.w0")[0].window)
}

func TestRunDeduplicatesByMetricAndEnd(t *testing.T) {
	f := newRunnerFixture(t, 4)
	m := windowMetric("a", 28)
	later := baseEnd.AddDate(0, 0, -7)
	results, _ := f.runner.Run("alpha", "h", []metricTask{{Metric: m, End: baseEnd}, {Metric: m, End: baseEnd}, {Metric: m, End: later}}, opts(t))
	require.Len(t, f.calls.callsOf("metric.a"), 2)
	require.Contains(t, results, taskKey{ID: "metric.a", End: baseEnd})
	require.Contains(t, results, taskKey{ID: "metric.a", End: later})
}

func TestRunStatesAndErrors(t *testing.T) {
	f := newRunnerFixture(t, 4)
	f.calls.errs = map[models.QueryID]errors.Error{
		"metric.slow": errors.Timeout.New("the query took too long"),
		"metric.bad":  errors.Default.New("boom"),
	}
	f.calls.rows = map[models.QueryID]models.MetricRow{"metric.nil": {}}
	var tasks []metricTask
	for _, key := range []models.MetricKey{"slow", "bad", "nil", "good"} {
		tasks = append(tasks, metricTask{Metric: windowMetric(key, 28), End: baseEnd})
	}
	results, _ := f.runner.Run("alpha", "h", tasks, opts(t))
	at := func(key string) MetricResult {
		return results[taskKey{ID: models.QueryID("metric." + key), End: baseEnd}]
	}

	require.Equal(t, MetricStateTimedOut, at("slow").State)
	require.Contains(t, at("slow").Err, "the query took too long")
	require.Equal(t, MetricStateError, at("bad").State)
	require.Contains(t, at("bad").Err, "boom")
	require.Equal(t, MetricStateOK, at("nil").State)
	require.Nil(t, at("nil").Row.Value)
	require.Equal(t, MetricStateOK, at("good").State)
	require.EqualValues(t, 10, at("good").Row.N)
}

func TestRunCachesOnlyOKResults(t *testing.T) {
	f := newRunnerFixture(t, 4)
	f.calls.errs = map[models.QueryID]errors.Error{"metric.bad": errors.Default.New("boom")}
	tasks := []metricTask{{Metric: windowMetric("good", 28), End: baseEnd}, {Metric: windowMetric("bad", 28), End: baseEnd}}

	_, ran := f.runner.Run("alpha", "h", tasks, opts(t))
	require.True(t, ran)
	_, ran = f.runner.Run("alpha", "h", tasks, opts(t))
	require.True(t, ran, "the failed metric ran again")
	require.Len(t, f.calls.callsOf("metric.good"), 1)
	require.Len(t, f.calls.callsOf("metric.bad"), 2)

	f.clock.Advance(5 * time.Minute)
	f.runner.Run("alpha", "h", tasks[:1], opts(t))
	require.Len(t, f.calls.callsOf("metric.good"), 2, "the entry expired")

	_, ran = f.runner.Run("alpha", "h", tasks[:1], opts(t))
	require.False(t, ran, "served from the cache")
	f.runner.Run("alpha", "other", tasks[:1], opts(t))
	require.Len(t, f.calls.callsOf("metric.good"), 3, "another settings hash is another key")
}

func TestRunNoCacheSkipsReadAndWrite(t *testing.T) {
	f := newRunnerFixture(t, 4)
	tasks := []metricTask{{Metric: windowMetric("a", 28), End: baseEnd}}
	f.runner.Run("alpha", "h", tasks, opts(t))
	noCache := opts(t)
	noCache.NoCache = true
	f.runner.Run("alpha", "h", tasks, noCache)
	require.Len(t, f.calls.callsOf("metric.a"), 2, "no read")

	f2 := newRunnerFixture(t, 4)
	f2.runner.Run("alpha", "h", tasks, noCache)
	f2.runner.Run("alpha", "h", tasks, opts(t))
	require.Len(t, f2.calls.callsOf("metric.a"), 2, "no write")
}

func storedMetric(key models.MetricKey) Metric {
	m := testMetric(key, models.AxisQuality, 1, 1)
	m.Kind, m.SQL = models.KindStored, "SELECT "+string(key)
	return m
}

func TestRunStoredMetrics(t *testing.T) {
	f := newRunnerFixture(t, 1)
	require.NoError(t, f.gate.Acquire(context.Background()))
	f.stored.rows["has_row"] = &models.DailyValue{Value: fp(4), N: 2, Numerator: fp(8), Denominator: fp(2)}
	m1, m2, m3 := storedMetric("has_row"), storedMetric("no_row"), storedMetric("live")
	tasks := []metricTask{{Metric: m1, End: baseEnd}, {Metric: m2, End: baseEnd}, {Metric: m3, End: baseEnd, Live: true}}

	live := opts(t)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	live.Deadline = ctx
	results, _ := f.runner.Run("alpha", "h", tasks, live)

	got := results[taskKey{ID: m1.ID(), End: baseEnd}]
	require.Equal(t, MetricStateOK, got.State)
	require.Equal(t, models.MetricRow{Value: fp(4), N: 2, Numerator: fp(8), Denominator: fp(2)}, got.Row)
	none := results[taskKey{ID: m2.ID(), End: baseEnd}]
	require.Equal(t, MetricStateNoData, none.State)
	require.Nil(t, none.Row.Value)
	require.Equal(t, MetricStateTimedOut, results[taskKey{ID: m3.ID(), End: baseEnd}].State, "a live stored metric needs a slot, and the gate is full")
	require.Len(t, f.stored.calls, 2)
	require.ElementsMatch(t, []storedCall{{"has_row", baseEnd, 7 * 24 * time.Hour}, {"no_row", baseEnd, 7 * 24 * time.Hour}}, f.stored.calls)
	require.Empty(t, f.calls.callsOf("metric.has_row"))
}

func TestRunStoredLookupFailureIsAnError(t *testing.T) {
	f := newRunnerFixture(t, 1)
	f.stored.err = errors.Default.New("db gone")
	results, _ := f.runner.Run("alpha", "h", []metricTask{{Metric: storedMetric("a"), End: baseEnd}}, opts(t))
	got := results[taskKey{ID: "metric.a", End: baseEnd}]
	require.Equal(t, MetricStateError, got.State)
	require.Contains(t, got.Err, "db gone")
}

func TestRunDeadlineCoversOnlyTheWaitForASlot(t *testing.T) {
	f := newRunnerFixture(t, 1)
	f.useNoReserve()
	release := make(chan struct{})
	f.calls.hold = map[models.QueryID]chan struct{}{}
	var tasks []metricTask
	for i := 0; i < 4; i++ {
		key := models.MetricKey(fmt.Sprintf("m%d", i))
		f.calls.hold[models.QueryID("metric."+string(key))] = release
		tasks = append(tasks, metricTask{Metric: windowMetric(key, 28), End: baseEnd})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	done := make(chan map[taskKey]MetricResult)
	go func() {
		results, _ := f.runner.Run("alpha", "h", tasks, runOptions{Deadline: ctx})
		done <- results
	}()
	time.Sleep(150 * time.Millisecond)
	close(release)
	results := <-done

	timedOut, ok := 0, 0
	for _, r := range results {
		switch r.State {
		case MetricStateTimedOut:
			timedOut++
			require.Equal(t, "no connection free before the request deadline", r.Err)
		case MetricStateOK:
			ok++
		}
	}
	require.Equal(t, 1, ok, "the one that held the slot finished after the deadline")
	require.Equal(t, 3, timedOut)
	for _, c := range f.calls.ctxs {
		require.NoError(t, c.Err(), "a query that holds a slot is not cancelled by the deadline")
		_, hasDeadline := c.Deadline()
		require.False(t, hasDeadline)
	}
}

func TestRunReleasesTheSlot(t *testing.T) {
	f := newRunnerFixture(t, 1)
	f.calls.errs = map[models.QueryID]errors.Error{"metric.bad": errors.Default.New("boom")}
	var tasks []metricTask
	for _, key := range []models.MetricKey{"bad", "a", "b", "c"} {
		tasks = append(tasks, metricTask{Metric: windowMetric(key, 28), End: baseEnd})
	}
	results, _ := f.runner.Run("alpha", "h", tasks, opts(t))
	for k, r := range results {
		if k.ID != "metric.bad" {
			require.Equal(t, MetricStateOK, r.State, k.ID)
		}
	}
}

func TestRunAddsFactsForEachEnd(t *testing.T) {
	facts := []Metric{
		factMetric(models.FactActivity, 28, "commits", "prs", "ci", "deploys", "issues", "prompts"),
		factMetric(models.FactSprintsPresent, 90), factMetric(models.FactCiOnAws, 0), factMetric(models.FactContributors, 90),
		factMetric(models.FactPrsPerDeploy, 28), factMetric(models.FactPromptsWithRepoURL, 28),
	}
	f := newRunnerFixture(t, 8, facts...)
	later := baseEnd.AddDate(0, 0, -28)
	tasks := []metricTask{
		{Metric: windowMetric("plain", 28), End: baseEnd},
		{Metric: windowMetric("scrum", 28, models.GateScrumOnly, models.GateTeamSize), End: baseEnd},
		{Metric: windowMetric("aws", 28, models.GateAWSOnly), End: later},
		{Metric: windowMetric("batch", 28, models.GateBatch, models.GateNeedsRepoURL), End: later},
	}
	f.runner.Run("alpha", "h", tasks, opts(t))

	ran := func(key models.MetricKey) int { return len(f.calls.callsOf(models.QueryID("fact." + string(key)))) }
	require.Equal(t, 2, ran(models.FactActivity))
	require.Equal(t, 1, ran(models.FactSprintsPresent))
	require.Equal(t, 1, ran(models.FactContributors))
	require.Equal(t, 1, ran(models.FactCiOnAws))
	require.Equal(t, 1, ran(models.FactPrsPerDeploy))
	require.Equal(t, 1, ran(models.FactPromptsWithRepoURL))
	var windows []MetricWindow
	for _, c := range f.calls.callsOf("fact.activity") {
		windows = append(windows, c.window)
	}
	require.ElementsMatch(t, []MetricWindow{
		{From: baseEnd.AddDate(0, 0, -28), To: baseEnd},
		{From: later.AddDate(0, 0, -28), To: later},
	}, windows)
}

func TestFactsAtAndResultFacts(t *testing.T) {
	facts := []Metric{
		factMetric(models.FactActivity, 28, "commits", "prs", "ci", "deploys", "issues", "prompts"),
		factMetric(models.FactContributors, 90), factMetric(models.FactSprintsPresent, 90),
		factMetric(models.FactPromptsWithRepoURL, 28),
	}
	f := newRunnerFixture(t, 8, facts...)
	f.calls.rows = map[models.QueryID]models.MetricRow{
		"fact.activity":              {Value: fp(9), N: 9, Extras: map[string]*float64{"commits": fp(4), "prs": fp(3), "ci": fp(2), "deploys": fp(1), "issues": fp(0), "prompts": fp(5)}},
		"fact.contributors":          {Value: fp(7)},
		"fact.sprints_present":       {},
		"fact.prompts_with_repo_url": {},
	}
	m := windowMetric("a", 28, models.GateTeamSize, models.GateScrumOnly, models.GateNeedsRepoURL)
	results, _ := f.runner.Run("alpha", "h", []metricTask{{Metric: m, End: baseEnd}}, opts(t))

	want := GateFacts{
		Contributors: fp(7), SprintsPresent: fp(0), PromptsWithRepoURL: fp(1),
		Activity: Activity{Commits: 4, Prs: 3, Ci: 2, Deploys: 1, Issues: 0, Prompts: 5, Known: true},
	}
	require.Equal(t, want, factsAt(results, baseEnd))
	require.Equal(t, want, results[taskKey{ID: m.ID(), End: baseEnd}].Facts)
}

func TestFactsAtTreatsFailedFactsAsUnknown(t *testing.T) {
	facts := []Metric{factMetric(models.FactActivity, 28, "commits", "prs", "ci", "deploys", "issues", "prompts"), factMetric(models.FactContributors, 90)}
	f := newRunnerFixture(t, 8, facts...)
	f.calls.errs = map[models.QueryID]errors.Error{
		"fact.contributors": errors.Timeout.New("slow"),
		"fact.activity":     errors.Default.New("boom"),
	}
	m := windowMetric("a", 28, models.GateTeamSize)
	results, _ := f.runner.Run("alpha", "h", []metricTask{{Metric: m, End: baseEnd}}, opts(t))
	got := factsAt(results, baseEnd)
	require.Nil(t, got.Contributors)
	require.False(t, got.Activity.Known)
}

func waitForCalls(t *testing.T, f *fakeMetricRunner, n int) {
	require.Eventually(t, func() bool { return f.total() >= n }, 5*time.Second, time.Millisecond)
}

func TestRunSharesRowsThatAreInFlight(t *testing.T) {
	f := newRunnerFixture(t, 8)
	release := make(chan struct{})
	f.calls.hold = map[models.QueryID]chan struct{}{"metric.a": release, "metric.b": release, "metric.c": release}
	a, b, c := windowMetric("a", 28), windowMetric("b", 28), windowMetric("c", 28)

	type outcome struct {
		results map[taskKey]MetricResult
		ran     bool
	}
	first, second := make(chan outcome, 1), make(chan outcome, 1)
	go func() {
		results, ran := f.runner.Run("alpha", "h", []metricTask{{Metric: a, End: baseEnd}, {Metric: b, End: baseEnd}}, opts(t))
		first <- outcome{results, ran}
	}()
	waitForCalls(t, f.calls, 2)
	go func() {
		results, ran := f.runner.Run("alpha", "h", []metricTask{{Metric: b, End: baseEnd}, {Metric: c, End: baseEnd}}, opts(t))
		second <- outcome{results, ran}
	}()
	waitForCalls(t, f.calls, 3)
	time.Sleep(50 * time.Millisecond)
	close(release)

	one, two := <-first, <-second
	require.Equal(t, 3, f.calls.total(), "the shared row ran once")
	require.Len(t, f.calls.callsOf("metric.b"), 1)
	require.Equal(t, MetricStateOK, one.results[taskKey{ID: "metric.b", End: baseEnd}].State)
	require.Equal(t, MetricStateOK, two.results[taskKey{ID: "metric.b", End: baseEnd}].State)
	require.True(t, one.ran)
	require.True(t, two.ran)
}

func TestRunJoiningAnInFlightRowIsNotQuerying(t *testing.T) {
	f := newRunnerFixture(t, 8)
	release := make(chan struct{})
	f.calls.hold = map[models.QueryID]chan struct{}{"metric.a": release}
	a := windowMetric("a", 28)
	tasks := []metricTask{{Metric: a, End: baseEnd}}

	first, second := make(chan bool, 1), make(chan bool, 1)
	go func() {
		_, ran := f.runner.Run("alpha", "h", tasks, opts(t))
		first <- ran
	}()
	waitForCalls(t, f.calls, 1)
	go func() {
		_, ran := f.runner.Run("alpha", "h", tasks, opts(t))
		second <- ran
	}()
	time.Sleep(50 * time.Millisecond)
	close(release)

	require.True(t, <-first)
	require.False(t, <-second, "the joiner did not query")
	require.Equal(t, 1, f.calls.total())
}

func TestRunSharesInFlightRowsWithoutCaching(t *testing.T) {
	f := newRunnerFixture(t, 8)
	release := make(chan struct{})
	f.calls.hold = map[models.QueryID]chan struct{}{"metric.a": release}
	tasks := []metricTask{{Metric: windowMetric("a", 28), End: baseEnd}}
	noCache := runOptions{Deadline: deadlineCtx(t, time.Minute), NoCache: true}

	done := make(chan struct{}, 2)
	for i := 0; i < 2; i++ {
		go func() {
			f.runner.Run("alpha", "h", tasks, noCache)
			done <- struct{}{}
		}()
		if i == 0 {
			waitForCalls(t, f.calls, 1)
		}
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	<-done
	<-done
	require.Equal(t, 1, f.calls.total())
	require.Empty(t, f.runner.cache.entries, "NoCache still stores nothing")
}

func TestRunFollowerRetriesWhenTheLeaderGotNoSlot(t *testing.T) {
	f := newRunnerFixture(t, 1)
	f.useNoReserve()
	release := make(chan struct{})
	f.calls.hold = map[models.QueryID]chan struct{}{"metric.other": release}
	other := []metricTask{{Metric: windowMetric("other", 28), End: baseEnd}}
	tasks := []metricTask{{Metric: windowMetric("a", 28), End: baseEnd}}
	run := func(tasks []metricTask, o runOptions) chan MetricResult {
		out := make(chan MetricResult, 1)
		go func() {
			results, _ := f.runner.Run("alpha", "h", tasks, o)
			out <- results[keyOf(tasks[0].Metric.ID(), baseEnd)]
		}()
		return out
	}

	holder := run(other, opts(t))
	waitForCalls(t, f.calls, 1)
	leader := run(tasks, runOptions{Deadline: deadlineCtx(t, 50*time.Millisecond)})
	time.Sleep(10 * time.Millisecond)
	follower := run(tasks, runOptions{Deadline: deadlineCtx(t, 2*time.Second)})
	time.Sleep(300 * time.Millisecond)
	close(release)

	first, second := <-leader, <-follower
	<-holder
	require.Equal(t, MetricStateTimedOut, first.State)
	require.Equal(t, MetricStateOK, second.State)
	require.Len(t, f.calls.callsOf("metric.a"), 1)
}

func TestRunFollowerStopsAtItsOwnDeadline(t *testing.T) {
	f := newRunnerFixture(t, 4)
	f.useNoReserve()
	release := make(chan struct{})
	f.calls.hold = map[models.QueryID]chan struct{}{"metric.a": release}
	tasks := []metricTask{{Metric: windowMetric("a", 28), End: baseEnd}}
	run := func(o runOptions) chan MetricResult {
		out := make(chan MetricResult, 1)
		go func() {
			results, _ := f.runner.Run("alpha", "h", tasks, o)
			out <- results[keyOf(tasks[0].Metric.ID(), baseEnd)]
		}()
		return out
	}

	leader := run(runOptions{Deadline: deadlineCtx(t, 5*time.Second)})
	waitForCalls(t, f.calls, 1)
	start := time.Now()
	follower := run(runOptions{Deadline: deadlineCtx(t, 300*time.Millisecond)})
	unblock := time.AfterFunc(2*time.Second, func() { close(release) })
	got := <-follower
	took := time.Since(start)
	if unblock.Stop() {
		close(release)
	}

	require.Less(t, took, 600*time.Millisecond)
	require.Equal(t, MetricStateTimedOut, got.State)
	require.Equal(t, noSlotMessage, got.Err)
	require.Equal(t, MetricStateOK, (<-leader).State)
}

func TestRunDoesNotStartARowThatCannotFinishBeforeTheDeadline(t *testing.T) {
	f := newRunnerFixture(t, 1)
	start := time.Now()
	results, ran := f.runner.Run("alpha", "h", []metricTask{{Metric: windowMetric("a", 28), End: baseEnd}}, runOptions{Deadline: deadlineCtx(t, 100*time.Millisecond)})
	took := time.Since(start)

	got := results[taskKey{ID: "metric.a", End: baseEnd}]
	require.Equal(t, 0, f.calls.total())
	require.False(t, ran)
	require.Equal(t, MetricStateTimedOut, got.State)
	require.Equal(t, noSlotMessage, got.Err)
	require.Less(t, took, 100*time.Millisecond)
}
