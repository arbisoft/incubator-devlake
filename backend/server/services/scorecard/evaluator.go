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
	"fmt"
	"sort"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
)

// projectLister lists the names of the projects, which are the teams.
type projectLister interface {
	ProjectNames() ([]string, errors.Error)
}

// seenSource reads the newest data date of every category for every project.
type seenSource interface {
	LastSeen() (map[string]LastSeen, errors.Error)
}

// syncSource reads the failing syncs of every project, as a readable list per project.
type syncSource interface {
	FailingSyncs(now time.Time) (map[string]string, errors.Error)
}

// levelStore records one evaluation.
type levelStore interface {
	Save(project string, seen LastSeen, failing string, now time.Time) errors.Error
}

var (
	_ seenSource = (*SeenReader)(nil)
	_ syncSource = (*SyncReader)(nil)
	_ levelStore = (*Store)(nil)
)

// Evaluator works out the level of every project.
type Evaluator struct {
	projects projectLister
	seen     seenSource
	syncs    syncSource
	store    levelStore
	logger   log.Logger
	now      func() time.Time
}

// EvaluatorOption changes an Evaluator's defaults.
type EvaluatorOption func(*Evaluator)

// WithEvaluatorClock replaces the clock, which defaults to time.Now. Tests pass a fixed time.
func WithEvaluatorClock(now func() time.Time) EvaluatorOption {
	return func(e *Evaluator) { e.now = now }
}

// NewEvaluator returns an evaluator. No dependency may be nil.
func NewEvaluator(projects projectLister, seen seenSource, syncs syncSource, store levelStore, logger log.Logger, opts ...EvaluatorOption) (*Evaluator, errors.Error) {
	if projects == nil || seen == nil || syncs == nil || store == nil || logger == nil {
		return nil, errors.Default.New("scorecard evaluator: nil dependency")
	}
	e := &Evaluator{projects: projects, seen: seen, syncs: syncs, store: store, logger: logger, now: time.Now}
	for _, opt := range opts {
		opt(e)
	}
	return e, nil
}

// EvaluateAll evaluates every project once. A project that fails to save is logged and skipped, so one bad
// row doesn't hold back the others; the returned error then names how many failed. A failure to read the
// data stops the run, because no level can be worked out without it. A broken sync read is only logged:
// failing syncs are shown, they never change a level.
func (e *Evaluator) EvaluateAll(ctx context.Context) errors.Error {
	now := e.now()
	names, err := e.projects.ProjectNames()
	if err != nil {
		return errors.Default.Wrap(err, "list the projects to evaluate")
	}
	seen, err := e.seen.LastSeen()
	if err != nil {
		return err
	}
	failing, err := e.syncs.FailingSyncs(now)
	if err != nil {
		e.logger.Warn(err, "scorecard: failing syncs are left out of this run")
		failing = map[string]string{}
	}
	sort.Strings(names)
	failed := 0
	for _, name := range names {
		if ctx.Err() != nil {
			return errors.Default.Wrap(ctx.Err(), "scorecard evaluation stopped")
		}
		if saveErr := e.store.Save(name, seen[name], failing[name], now); saveErr != nil {
			failed++
			e.logger.Error(saveErr, "scorecard: save the level of project %s", name)
		}
	}
	if failed > 0 {
		return errors.Default.New(fmt.Sprintf("scorecard: %d of %d projects could not be saved", failed, len(names)))
	}
	e.logger.Info("scorecard: evaluated %d projects", len(names))
	return nil
}
