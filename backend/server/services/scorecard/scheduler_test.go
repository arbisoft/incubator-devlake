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
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/impls/logruslog"
)

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 5, 0, 0, time.UTC)
	cases := []struct {
		name string
		last *time.Time
		want bool
	}{
		{"never evaluated", nil, true},
		{"evaluated earlier today", timePtr(time.Date(2026, 12, 20, 0, 1, 0, 0, time.UTC)), false},
		{"evaluated 23 hours ago but on the previous day", timePtr(time.Date(2026, 12, 19, 1, 5, 0, 0, time.UTC)), true},
		{"evaluated late yesterday", timePtr(time.Date(2026, 12, 19, 23, 59, 0, 0, time.UTC)), true},
		{"evaluated today in another zone", timePtr(time.Date(2026, 12, 20, 4, 0, 0, 0, time.FixedZone("PKT", 5*3600))), true},
		{"evaluated in the future", timePtr(time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, due(tc.last, now))
		})
	}
}

type fakeLastRun struct {
	last *time.Time
	err  errors.Error
}

func (f fakeLastRun) LastEvaluatedAt() (*time.Time, errors.Error) { return f.last, f.err }

// countingEvaluator counts runs and tells the test through ran each time one finishes.
type countingEvaluator struct {
	mu   sync.Mutex
	runs int
	ran  chan struct{}
	err  errors.Error
}

func (c *countingEvaluator) EvaluateAll(context.Context) errors.Error {
	c.mu.Lock()
	c.runs++
	c.mu.Unlock()
	c.ran <- struct{}{}
	return c.err
}

func (c *countingEvaluator) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.runs
}

func TestNewSchedulerRejectsNil(t *testing.T) {
	ready := func() bool { return true }
	_, err := NewScheduler(nil, fakeLastRun{}, ready, logruslog.Global)
	assert.NotNil(t, err)
	_, err = NewScheduler(&countingEvaluator{}, nil, ready, logruslog.Global)
	assert.NotNil(t, err)
	_, err = NewScheduler(&countingEvaluator{}, fakeLastRun{}, nil, logruslog.Global)
	assert.NotNil(t, err)
	_, err = NewScheduler(&countingEvaluator{}, fakeLastRun{}, ready, nil)
	assert.NotNil(t, err)
}

func TestSchedulerRunIfDue(t *testing.T) {
	now := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		last     fakeLastRun
		ready    bool
		wantRuns int
	}{
		{"due and ready", fakeLastRun{}, true, 1},
		{"already ran today", fakeLastRun{last: timePtr(now.Add(-time.Hour))}, true, 0},
		{"ran yesterday", fakeLastRun{last: timePtr(now.Add(-24 * time.Hour))}, true, 1},
		{"database not migrated yet", fakeLastRun{}, false, 0},
		{"last run time unreadable", fakeLastRun{err: errors.Default.New("db down")}, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			evaluator := &countingEvaluator{ran: make(chan struct{}, 1)}
			scheduler, err := NewScheduler(evaluator, tc.last, func() bool { return tc.ready }, logruslog.Global,
				WithSchedulerClock(func() time.Time { return now }))
			require.Nil(t, err)

			scheduler.runIfDue(context.Background())

			assert.Equal(t, tc.wantRuns, evaluator.count())
		})
	}
}

func TestSchedulerRunChecksAtStartAndOnEveryTickUntilCancelled(t *testing.T) {
	now := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	evaluator := &countingEvaluator{ran: make(chan struct{}), err: errors.Default.New("evaluation failed")}
	ticks := make(chan time.Time)
	scheduler, err := NewScheduler(evaluator, fakeLastRun{}, func() bool { return true }, logruslog.Global,
		WithSchedulerClock(func() time.Time { return now }), WithSchedulerTicks(ticks))
	require.Nil(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		scheduler.Run(ctx)
		close(done)
	}()

	<-evaluator.ran // the check at start; a failed run is only logged
	ticks <- now
	<-evaluator.ran // the next check, still due because the last run never saved
	cancel()
	<-done

	assert.Equal(t, 2, evaluator.count())
}
