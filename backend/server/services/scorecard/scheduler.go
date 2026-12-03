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

package scorecard

import (
	"context"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
)

const (
	day = 24 * time.Hour
	// defaultCheckInterval is how often the scheduler looks at whether a run is due. A restart, a failed run or
	// a server that was busy migrating is picked up within this time.
	defaultCheckInterval = time.Hour
)

// allEvaluator evaluates every project once.
type allEvaluator interface {
	EvaluateAll(ctx context.Context) errors.Error
}

// lastRunReader says when the newest evaluation ran.
type lastRunReader interface {
	LastEvaluatedAt() (*time.Time, errors.Error)
}

var (
	_ allEvaluator  = (*Evaluator)(nil)
	_ lastRunReader = (*Store)(nil)
)

// Scheduler runs the evaluation once a day. A run is due when the newest evaluation is from an earlier UTC day, or
// there is none. Deciding from the stored time, not from a timer alone, keeps a restart from running twice.
type Scheduler struct {
	evaluator allEvaluator
	lastRun   lastRunReader
	ready     func() bool
	logger    log.Logger
	now       func() time.Time
	ticks     <-chan time.Time
}

// SchedulerOption changes a Scheduler's defaults.
type SchedulerOption func(*Scheduler)

// WithSchedulerClock replaces the clock, which defaults to time.Now. Tests pass a fixed time.
func WithSchedulerClock(now func() time.Time) SchedulerOption {
	return func(s *Scheduler) { s.now = now }
}

// WithSchedulerTicks replaces the hourly check with ticks. Tests send on it to run a check.
func WithSchedulerTicks(ticks <-chan time.Time) SchedulerOption {
	return func(s *Scheduler) { s.ticks = ticks }
}

// NewScheduler returns a scheduler. ready says whether the database is migrated and can be used; a run is skipped
// until it is. No argument may be nil.
func NewScheduler(evaluator allEvaluator, lastRun lastRunReader, ready func() bool, logger log.Logger, opts ...SchedulerOption) (*Scheduler, errors.Error) {
	if evaluator == nil || lastRun == nil || ready == nil || logger == nil {
		return nil, errors.Default.New("scorecard scheduler: nil dependency")
	}
	s := &Scheduler{evaluator: evaluator, lastRun: lastRun, ready: ready, logger: logger, now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

// Run checks at once and then on every tick, until ctx is cancelled. It runs in its own goroutine, which the
// caller owns and stops through ctx.
func (s *Scheduler) Run(ctx context.Context) {
	ticks := s.ticks
	if ticks == nil {
		ticker := time.NewTicker(defaultCheckInterval)
		defer ticker.Stop()
		ticks = ticker.C
	}
	s.logger.Info("scorecard scheduler started")
	for {
		s.runIfDue(ctx)
		select {
		case <-ctx.Done():
			s.logger.Info("scorecard scheduler stopped")
			return
		case <-ticks:
		}
	}
}

// runIfDue evaluates every project when no evaluation ran yet today.
func (s *Scheduler) runIfDue(ctx context.Context) {
	if !s.ready() {
		return
	}
	last, err := s.lastRun.LastEvaluatedAt()
	if err != nil {
		s.logger.Warn(err, "scorecard: read the last evaluation time")
		return
	}
	if !due(last, s.now()) {
		return
	}
	if err := s.evaluator.EvaluateAll(ctx); err != nil {
		s.logger.Error(err, "scorecard: daily evaluation failed")
	}
}

// due reports whether a run is needed: none ran yet, or the last one is from an earlier UTC day.
func due(last *time.Time, now time.Time) bool {
	if last == nil {
		return true
	}
	return last.UTC().Truncate(day).Before(now.UTC().Truncate(day))
}
