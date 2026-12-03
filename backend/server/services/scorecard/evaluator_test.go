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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/impls/logruslog"
)

type fakeProjects struct {
	names []string
	err   errors.Error
}

func (f fakeProjects) ProjectNames() ([]string, errors.Error) { return f.names, f.err }

type fakeSeen struct {
	seen map[string]LastSeen
	err  errors.Error
}

func (f fakeSeen) LastSeen() (map[string]LastSeen, errors.Error) { return f.seen, f.err }

type fakeSyncs struct {
	failing map[string]string
	err     errors.Error
}

func (f fakeSyncs) FailingSyncs(time.Time) (map[string]string, errors.Error) { return f.failing, f.err }

type savedLevel struct {
	seen    LastSeen
	failing string
	now     time.Time
}

type fakeLevels struct {
	saved   map[string]savedLevel
	failFor string
}

func (f *fakeLevels) Save(project string, seen LastSeen, failing string, now time.Time) errors.Error {
	if project == f.failFor {
		return errors.Default.New("db down")
	}
	if f.saved == nil {
		f.saved = map[string]savedLevel{}
	}
	f.saved[project] = savedLevel{seen: seen, failing: failing, now: now}
	return nil
}

func newTestEvaluator(t *testing.T, projects fakeProjects, seen fakeSeen, syncs fakeSyncs, levels *fakeLevels) *Evaluator {
	t.Helper()
	evaluator, err := NewEvaluator(projects, seen, syncs, levels, logruslog.Global, WithEvaluatorClock(func() time.Time { return testNow }))
	require.Nil(t, err)
	return evaluator
}

func TestNewEvaluatorRejectsNil(t *testing.T) {
	_, err := NewEvaluator(nil, fakeSeen{}, fakeSyncs{}, &fakeLevels{}, logruslog.Global)
	assert.NotNil(t, err)
	_, err = NewEvaluator(fakeProjects{}, nil, fakeSyncs{}, &fakeLevels{}, logruslog.Global)
	assert.NotNil(t, err)
	_, err = NewEvaluator(fakeProjects{}, fakeSeen{}, nil, &fakeLevels{}, logruslog.Global)
	assert.NotNil(t, err)
	_, err = NewEvaluator(fakeProjects{}, fakeSeen{}, fakeSyncs{}, nil, logruslog.Global)
	assert.NotNil(t, err)
	_, err = NewEvaluator(fakeProjects{}, fakeSeen{}, fakeSyncs{}, &fakeLevels{}, nil)
	assert.NotNil(t, err)
}

func TestEvaluateAllSavesEveryProject(t *testing.T) {
	levels := &fakeLevels{}
	evaluator := newTestEvaluator(t,
		fakeProjects{names: []string{"beta", "alpha", "empty"}},
		fakeSeen{seen: map[string]LastSeen{"alpha": allSeen(1), "beta": allSeen(2)}},
		fakeSyncs{failing: map[string]string{"beta": "Jira failing since 2026-12-19"}},
		levels)

	err := evaluator.EvaluateAll(context.Background())

	require.Nil(t, err)
	assert.Equal(t, map[string]savedLevel{
		"alpha": {seen: allSeen(1), failing: "", now: testNow},
		"beta":  {seen: allSeen(2), failing: "Jira failing since 2026-12-19", now: testNow},
		"empty": {seen: nil, failing: "", now: testNow},
	}, levels.saved, "a project with no data is still evaluated, and every project gets the same run time")
}

func TestEvaluateAllSyncFailureReadDoesNotStopTheRun(t *testing.T) {
	levels := &fakeLevels{}
	evaluator := newTestEvaluator(t,
		fakeProjects{names: []string{"alpha"}},
		fakeSeen{seen: map[string]LastSeen{"alpha": allSeen(1)}},
		fakeSyncs{err: errors.Default.New("db down")},
		levels)

	err := evaluator.EvaluateAll(context.Background())

	require.Nil(t, err)
	assert.Contains(t, levels.saved, "alpha")
}

func TestEvaluateAllErrors(t *testing.T) {
	cases := []struct {
		name      string
		projects  fakeProjects
		seen      fakeSeen
		failFor   string
		wantSaved []string
	}{
		{"projects can't be listed", fakeProjects{err: errors.Default.New("db down")}, fakeSeen{}, "", nil},
		{"data can't be read", fakeProjects{names: []string{"alpha"}}, fakeSeen{err: errors.Default.New("db down")}, "", nil},
		{"one project fails to save", fakeProjects{names: []string{"alpha", "beta", "gamma"}}, fakeSeen{}, "beta", []string{"alpha", "gamma"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			levels := &fakeLevels{failFor: tc.failFor}
			evaluator := newTestEvaluator(t, tc.projects, tc.seen, fakeSyncs{}, levels)

			err := evaluator.EvaluateAll(context.Background())

			assert.NotNil(t, err)
			var saved []string
			for _, name := range []string{"alpha", "beta", "gamma"} {
				if _, ok := levels.saved[name]; ok {
					saved = append(saved, name)
				}
			}
			assert.Equal(t, tc.wantSaved, saved, "one bad row doesn't hold back the others")
		})
	}
}

func TestEvaluateAllStopsWhenCancelled(t *testing.T) {
	levels := &fakeLevels{}
	evaluator := newTestEvaluator(t, fakeProjects{names: []string{"alpha"}}, fakeSeen{}, fakeSyncs{}, levels)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := evaluator.EvaluateAll(ctx)

	assert.NotNil(t, err)
	assert.Empty(t, levels.saved)
}

type fakePluck struct {
	names []string
	err   errors.Error
}

func (f fakePluck) Pluck(column string, dest interface{}, _ ...dal.Clause) errors.Error {
	if f.err != nil {
		return f.err
	}
	*dest.(*[]string) = f.names
	return nil
}

func TestProjectReaderListsNames(t *testing.T) {
	reader, err := NewProjectReader(fakePluck{names: []string{"alpha", "beta"}})
	require.Nil(t, err)

	names, err := reader.ProjectNames()

	require.Nil(t, err)
	assert.Equal(t, []string{"alpha", "beta"}, names)
}

func TestProjectReaderRejectsNilAndReturnsErrors(t *testing.T) {
	_, err := NewProjectReader(nil)
	assert.NotNil(t, err)

	reader, err := NewProjectReader(fakePluck{err: errors.Default.New("db down")})
	require.Nil(t, err)

	_, err = reader.ProjectNames()

	assert.NotNil(t, err)
}
