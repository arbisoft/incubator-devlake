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
	"crypto/sha256"
	"encoding/hex"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"golang.org/x/sync/singleflight"
)

const (
	rowCacheTTL        = 5 * time.Minute
	rowCacheMaxRows    = 50000
	storedMaxAge       = 7 * 24 * time.Hour
	noSlotMessage      = "no connection free before the request deadline"
	metricPanicMessage = "the metric query failed unexpectedly"
	settingsHashChars  = 16
)

// HealthGate caps how many runs hold a database connection at once; one slot is kept for facts.
type HealthGate struct {
	slots   chan struct{} // every holder
	metrics chan struct{} // metric holders, one fewer than slots so a fact never waits behind them
}

func NewHealthGate(slots int) *HealthGate {
	metrics := slots - 1
	if metrics < 1 {
		metrics = 1
	}
	return &HealthGate{slots: make(chan struct{}, slots), metrics: make(chan struct{}, metrics)}
}

// NewQueryGate caps registered queries at slots, with no slot kept for facts.
func NewQueryGate(slots int) *HealthGate {
	return &HealthGate{slots: make(chan struct{}, slots), metrics: make(chan struct{}, slots)}
}

// Acquire waits for a metric slot, or returns the context's error when it ends first.
func (g *HealthGate) Acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case g.metrics <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case g.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		<-g.metrics
		return ctx.Err()
	}
}

func (g *HealthGate) Release() {
	<-g.slots
	<-g.metrics
}

// AcquireFact waits for any slot, including the one metrics can't take.
func (g *HealthGate) AcquireFact(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case g.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *HealthGate) ReleaseFact() { <-g.slots }

type rowCacheEntry struct {
	result  MetricResult
	expires time.Time
}

// metricRowCache holds successful metric rows for a short time, keyed by project, metric, window and settings.
type metricRowCache struct {
	mu      sync.Mutex
	entries map[string]rowCacheEntry
	now     func() time.Time
	ttl     time.Duration
	max     int
}

func newMetricRowCache(now func() time.Time, ttl time.Duration, maxEntries int) *metricRowCache {
	return &metricRowCache{entries: make(map[string]rowCacheEntry), now: now, ttl: ttl, max: maxEntries}
}

func (c *metricRowCache) get(key string) (MetricResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return MetricResult{}, false
	}
	if !entry.expires.After(c.now()) {
		delete(c.entries, key)
		return MetricResult{}, false
	}
	return entry.result, true
}

func (c *metricRowCache) set(key string, result MetricResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.max {
		c.evict(now)
	}
	c.entries[key] = rowCacheEntry{result: result, expires: now.Add(c.ttl)}
}

// evict drops expired entries, then the one that expires soonest.
func (c *metricRowCache) evict(now time.Time) {
	for key, entry := range c.entries {
		if !entry.expires.After(now) {
			delete(c.entries, key)
		}
	}
	if len(c.entries) < c.max {
		return
	}
	var soonestKey string
	var soonest time.Time
	found := false
	for key, entry := range c.entries {
		if !found || entry.expires.Before(soonest) {
			soonestKey, soonest, found = key, entry.expires, true
		}
	}
	if found {
		delete(c.entries, soonestKey)
	}
}

func shortHash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:settingsHashChars]
}

// settingsHash changes whenever the project settings a metric query reads change.
func settingsHash(s ProjectSettings) string {
	return shortHash(append([]string{s.Timezone}, s.ProductionEnvironments...)...)
}

func rowKey(project string, metric Metric, w MetricWindow, hash string) string {
	return strings.Join([]string{
		project, string(metric.ID()),
		w.From.UTC().Format(time.RFC3339), w.To.UTC().Format(time.RFC3339),
		shortHash(metric.SQL), hash,
	}, "|")
}

// MetricRunner runs one metric for one project over one window.
type MetricRunner interface {
	Run(ctx context.Context, metric Metric, project string, window MetricWindow) (models.MetricRow, errors.Error)
}

// StoredValues looks up the daily values kept for metrics that have no history.
type StoredValues interface {
	LatestAtOrBefore(project string, key models.MetricKey, end time.Time, maxAge time.Duration) (*models.DailyValue, errors.Error)
}

type metricTask struct {
	Metric Metric
	End    time.Time
	Live   bool // a stored metric computes live instead of reading its stored value
}

type taskKey struct {
	ID  models.QueryID
	End time.Time
}

func keyOf(id models.QueryID, end time.Time) taskKey { return taskKey{ID: id, End: end.UTC().Round(0)} }

// runOptions carries the request deadline, which bounds when a row may start.
type runOptions struct {
	Deadline context.Context
	NoCache  bool
}

type healthRunnerDeps struct {
	Gate   *HealthGate
	Runner MetricRunner
	Stored StoredValues
	Facts  []Metric
	Now    func() time.Time
	Logger log.Logger

	SlotReserve func(Metric) time.Duration // nil means defaultSlotReserve
}

type HealthRunner struct {
	gate   *HealthGate
	runner MetricRunner
	stored StoredValues
	facts  map[models.MetricKey]Metric
	cache  *metricRowCache
	logger log.Logger
	flying singleflight.Group

	reserve func(Metric) time.Duration
}

type rowFlight struct {
	result  MetricResult
	queried bool
}

func newHealthRunner(deps healthRunnerDeps) *HealthRunner {
	facts := make(map[models.MetricKey]Metric, len(deps.Facts))
	for _, fact := range deps.Facts {
		facts[fact.Key] = fact
	}
	reserve := deps.SlotReserve
	if reserve == nil {
		reserve = defaultSlotReserve
	}
	return &HealthRunner{
		reserve: reserve,
		gate:    deps.Gate, runner: deps.Runner, stored: deps.Stored, facts: facts, logger: deps.Logger,
		cache: newMetricRowCache(deps.Now, rowCacheTTL, rowCacheMaxRows),
	}
}

// defaultSlotReserve is the longest a row can run once it holds a slot.
func defaultSlotReserve(m Metric) time.Duration {
	timeout := m.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	return timeout + defaultAcquireWait + statementSlack
}

// fact looks up a registered gate fact by key.
func (r *HealthRunner) fact(key models.MetricKey) (Metric, bool) {
	metric, ok := r.facts[key]
	return metric, ok
}

// gateFacts maps each gate to the fact its metrics need.
var gateFacts = map[models.Gate]models.MetricKey{
	models.GateScrumOnly:    models.FactSprintsPresent,
	models.GateAWSOnly:      models.FactCiOnAws,
	models.GateTeamSize:     models.FactContributors,
	models.GateBatch:        models.FactPrsPerDeploy,
	models.GateNeedsRepoURL: models.FactPromptsWithRepoURL,
}

// Run computes the tasks and the facts their gates need; ran is true when any query ran.
func (r *HealthRunner) Run(project, hash string, tasks []metricTask, opts runOptions) (results map[taskKey]MetricResult, ran bool) {
	all := r.withFacts(dedupe(tasks))
	results = make(map[taskKey]MetricResult, len(all))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, task := range all {
		wg.Add(1)
		go func(task metricTask) {
			defer wg.Done()
			result, queried := r.safeRunTask(project, hash, task, opts)
			mu.Lock()
			results[keyOf(task.Metric.ID(), task.End)] = result
			ran = ran || queried
			mu.Unlock()
		}(task)
	}
	wg.Wait()
	for _, task := range all {
		if task.Metric.Kind == models.KindFact {
			continue
		}
		key := keyOf(task.Metric.ID(), task.End)
		result := results[key]
		result.Facts = factsAt(results, task.End)
		results[key] = result
	}
	return results, ran
}

func dedupe(tasks []metricTask) []metricTask {
	index := make(map[taskKey]int, len(tasks))
	out := make([]metricTask, 0, len(tasks))
	for _, task := range tasks {
		key := keyOf(task.Metric.ID(), task.End)
		if i, seen := index[key]; seen {
			out[i].Live = out[i].Live || task.Live
			continue
		}
		index[key] = len(out)
		out = append(out, task)
	}
	return out
}

// withFacts adds, for each end, the activity fact and the facts behind the gates of the tasks at that end.
func (r *HealthRunner) withFacts(tasks []metricTask) []metricTask {
	needed := map[time.Time]map[models.MetricKey]bool{}
	for _, task := range tasks {
		end := task.End.UTC().Round(0)
		if needed[end] == nil {
			needed[end] = map[models.MetricKey]bool{models.FactActivity: true}
		}
		for _, gate := range task.Metric.Gates {
			if key, ok := gateFacts[gate]; ok {
				needed[end][key] = true
			}
		}
	}
	out := tasks
	for end, keys := range needed {
		for key := range keys {
			if fact, ok := r.facts[key]; ok {
				out = append(out, metricTask{Metric: fact, End: end})
			}
		}
	}
	return dedupe(out)
}

// safeRunTask runs one task and turns a panic in it into a failed metric.
func (r *HealthRunner) safeRunTask(project, hash string, task metricTask, opts runOptions) (result MetricResult, queried bool) {
	defer func() {
		if p := recover(); p != nil {
			result, queried = r.panicked(project, task, p), true
		}
	}()
	return r.runTask(project, hash, task, opts)
}

// panicked logs a panic in a metric task and gives the failed result it stands for.
func (r *HealthRunner) panicked(project string, task metricTask, p interface{}) MetricResult {
	r.logger.Error(nil, "insights metric %s for project %s panicked: %v\n%s", task.Metric.ID(), project, p, debug.Stack())
	return MetricResult{State: MetricStateError, Err: metricPanicMessage}
}

func (r *HealthRunner) runTask(project, hash string, task metricTask, opts runOptions) (MetricResult, bool) {
	if task.Metric.Kind == models.KindStored && !task.Live {
		return r.storedResult(project, task), false
	}
	window := MetricWindow{From: task.End.AddDate(0, 0, -task.Metric.WindowDays), To: task.End}
	key := rowKey(project, task.Metric, window, hash)
	if !opts.NoCache {
		if cached, ok := r.cache.get(key); ok {
			return cached, false
		}
	}
	for {
		var led atomic.Bool
		ch := r.flying.DoChan(key, func() (v interface{}, _ error) {
			led.Store(true)
			// DoChan re-panics on its own goroutine, out of reach of the caller's recover
			defer func() {
				if p := recover(); p != nil {
					v = rowFlight{result: r.panicked(project, task, p), queried: true}
				}
			}()
			result, queried := r.queryRow(key, project, task, window, opts)
			return rowFlight{result: result, queried: queried}, nil
		})
		var out rowFlight
		select {
		case res := <-ch:
			out = res.Val.(rowFlight)
		case <-opts.Deadline.Done():
			if !led.Load() {
				// a follower stops at its own deadline; the leader's row still finishes and is cached
				return MetricResult{State: MetricStateTimedOut, Err: noSlotMessage}, false
			}
			out = (<-ch).Val.(rowFlight)
		}
		// a follower whose leader gave up on a slot tries again under its own deadline
		noSlot := out.result.State == MetricStateTimedOut && out.result.Err == noSlotMessage
		if led.Load() || !noSlot || opts.Deadline.Err() != nil {
			return out.result, out.queried && led.Load()
		}
	}
}

func (r *HealthRunner) queryRow(key, project string, task metricTask, window MetricWindow, opts runOptions) (MetricResult, bool) {
	if err := r.acquireSlot(opts.Deadline, task.Metric); err != nil {
		return MetricResult{State: MetricStateTimedOut, Err: noSlotMessage}, false
	}
	if task.Metric.Kind == models.KindFact {
		defer r.gate.ReleaseFact()
	} else {
		defer r.gate.Release()
	}
	// a query that holds a slot is not cancelled by the request deadline; its own statement limit applies
	row, err := r.runner.Run(context.Background(), task.Metric, project, window)
	if err != nil {
		return failedResult(err), true
	}
	result := MetricResult{Row: row, State: MetricStateOK}
	if !opts.NoCache {
		r.cache.set(key, result)
	}
	return result, true
}

// acquireSlot stops waiting once the metric could no longer finish before the deadline.
func (r *HealthRunner) acquireSlot(deadline context.Context, metric Metric) error {
	ctx := deadline
	if d, ok := deadline.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(deadline, d.Add(-r.reserve(metric)))
		defer cancel()
	}
	if metric.Kind == models.KindFact {
		return r.gate.AcquireFact(ctx)
	}
	return r.gate.Acquire(ctx)
}

func (r *HealthRunner) storedResult(project string, task metricTask) MetricResult {
	value, err := r.stored.LatestAtOrBefore(project, task.Metric.Key, task.End, storedMaxAge)
	if err != nil {
		r.logger.Warn(err, "insights stored value of %s for project %s not read", task.Metric.Key, project)
		return failedResult(err)
	}
	if value == nil {
		return MetricResult{State: MetricStateNoData}
	}
	return MetricResult{
		State: MetricStateOK,
		Row:   models.MetricRow{Value: value.Value, N: value.N, Numerator: value.Numerator, Denominator: value.Denominator},
	}
}

func failedResult(err errors.Error) MetricResult {
	state := MetricStateError
	if err.GetType() == errors.Timeout {
		state = MetricStateTimedOut
	}
	return MetricResult{State: state, Err: err.Error()}
}

// factsAt builds the gate facts at one end from the fact results; a fact that did not succeed is nil.
func factsAt(results map[taskKey]MetricResult, end time.Time) GateFacts {
	okRow := func(key models.MetricKey) (models.MetricRow, bool) {
		r, found := results[keyOf(models.QueryID("fact."+string(key)), end)]
		return r.Row, found && r.State == MetricStateOK
	}
	fact := func(key models.MetricKey) *float64 {
		row, ok := okRow(key)
		if !ok {
			return nil
		}
		v := 0.0
		if row.Value != nil {
			v = *row.Value
		} else if key == models.FactPromptsWithRepoURL {
			// no prompts at all: let the metric's own null value decide
			v = 1
		}
		return &v
	}
	facts := GateFacts{
		Contributors:       fact(models.FactContributors),
		SprintsPresent:     fact(models.FactSprintsPresent),
		PrsPerDeploy:       fact(models.FactPrsPerDeploy),
		CiOnAws:            fact(models.FactCiOnAws),
		PromptsWithRepoURL: fact(models.FactPromptsWithRepoURL),
	}
	if row, ok := okRow(models.FactActivity); ok {
		extra := func(name string) float64 {
			if v := row.Extras[name]; v != nil {
				return *v
			}
			return 0
		}
		facts.Activity = Activity{
			Commits: extra("commits"), Prs: extra("prs"), Ci: extra("ci"),
			Deploys: extra("deploys"), Issues: extra("issues"), Prompts: extra("prompts"),
			Known: true,
		}
	}
	return facts
}
