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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/impls/logruslog"
)

func timePtr(t time.Time) *time.Time { return &t }

func TestNewTeamLevel(t *testing.T) {
	cases := []struct {
		name        string
		seen        LastSeen
		failing     string
		wantLevel   int
		wantMissing string
	}{
		{"a team with all data starts at level 1", allSeen(2), "", LevelOne, ""},
		{"a team missing a category starts at level 0", withSeen(allSeen(2), CategoryAI, -1), "", LevelZero, "ai"},
		{"failing syncs are stored", allSeen(2), "Jira (connection \"J\") failing since 2026-12-19", LevelOne, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := newTeamLevel("alpha", tc.seen, tc.failing, testNow)

			assert.Equal(t, "alpha", row.ProjectName)
			assert.Equal(t, tc.wantLevel, row.Level)
			assert.Equal(t, LevelZero, row.PreviousLevel, "a first insert has no previous level")
			assert.Equal(t, testNow, row.LevelChangedAt, "level_changed_at is the first evaluation")
			assert.Equal(t, timePtr(testNow), row.LastEvaluatedAt)
			assert.Equal(t, tc.wantMissing, row.MissingCategories)
			if tc.failing == "" {
				assert.Nil(t, row.FailingSyncs)
			} else {
				require.NotNil(t, row.FailingSyncs)
				assert.Equal(t, tc.failing, *row.FailingSyncs)
			}
		})
	}
}

func TestApplyEvaluation(t *testing.T) {
	earlier := testNow.Add(-72 * time.Hour)
	existing := func(level, previous int) *models.TeamLevel {
		return &models.TeamLevel{
			ProjectName: "alpha", Level: level, PreviousLevel: previous, LevelChangedAt: earlier,
			LastEvaluatedAt: timePtr(earlier), MissingCategories: "ai",
		}
	}
	t.Run("an unchanged level leaves previous_level and level_changed_at alone", func(t *testing.T) {
		row := existing(LevelOne, 7)

		applyEvaluation(row, withSeen(allSeen(1), CategoryAI, 16), "", testNow)

		assert.Equal(t, LevelOne, row.Level)
		assert.Equal(t, 7, row.PreviousLevel)
		assert.Equal(t, earlier, row.LevelChangedAt)
		assert.Equal(t, timePtr(testNow), row.LastEvaluatedAt)
		assert.Equal(t, "ai", row.MissingCategories)
		assert.Equal(t, timePtr(daysAgo(16)), row.AiLastSeen)
		assert.Equal(t, timePtr(daysAgo(1)), row.SonarLastSeen)
	})
	t.Run("a promotion records the old level and the time", func(t *testing.T) {
		row := existing(LevelZero, 0)

		applyEvaluation(row, allSeen(1), "", testNow)

		assert.Equal(t, LevelOne, row.Level)
		assert.Equal(t, LevelZero, row.PreviousLevel)
		assert.Equal(t, testNow, row.LevelChangedAt)
		assert.Equal(t, "", row.MissingCategories)
	})
	t.Run("a demotion records the old level and the time", func(t *testing.T) {
		row := existing(LevelOne, 0)

		applyEvaluation(row, withSeen(allSeen(1), CategorySonar, 30), "", testNow)

		assert.Equal(t, LevelZero, row.Level)
		assert.Equal(t, LevelOne, row.PreviousLevel)
		assert.Equal(t, testNow, row.LevelChangedAt)
		assert.Equal(t, "sonar", row.MissingCategories)
	})
	t.Run("a category with no data clears its last seen date", func(t *testing.T) {
		row := existing(LevelOne, 0)
		row.AiLastSeen = timePtr(daysAgo(2))

		applyEvaluation(row, withSeen(allSeen(1), CategoryAI, -1), "", testNow)

		assert.Nil(t, row.AiLastSeen)
	})
	t.Run("failing syncs are replaced, and cleared when healthy", func(t *testing.T) {
		failing := "Jira failing since 2026-12-19"
		row := existing(LevelOne, 0)
		row.FailingSyncs = &failing

		applyEvaluation(row, allSeen(1), "", testNow)

		assert.Nil(t, row.FailingSyncs)
		assert.Equal(t, LevelOne, row.Level, "a sync failure never changes the level")
	})
}

// fakeTx is a transaction whose row is read with a lock, updated and committed. Embedding the interface leaves
// every method this test doesn't use to panic.
type fakeTx struct {
	dal.Transaction
	row         *models.TeamLevel // what First loads; nil leaves the destination empty
	updateErr   errors.Error
	updated     *models.TeamLevel
	committed   bool
	rolledBack  bool
	lockedWrite bool
}

func (f *fakeTx) First(dst interface{}, clauses ...dal.Clause) errors.Error {
	for _, c := range clauses {
		if c.Type == dal.LockClause {
			f.lockedWrite = true
		}
	}
	if f.row != nil {
		*dst.(*models.TeamLevel) = *f.row
	}
	return nil
}

func (f *fakeTx) Update(entity interface{}, _ ...dal.Clause) errors.Error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.updated = entity.(*models.TeamLevel)
	return nil
}

func (f *fakeTx) Commit() errors.Error   { f.committed = true; return nil }
func (f *fakeTx) Rollback() errors.Error { f.rolledBack = true; return nil }

// fakeStoreDB is the DAL a Store reads and writes through.
type fakeStoreDB struct {
	createErr  errors.Error
	duplicate  bool // whether createErr is a duplicate-key error
	created    *models.TeamLevel
	tx         *fakeTx
	listed     []*models.TeamLevel
	allErr     errors.Error
	allClauses []dal.Clause
}

func (f *fakeStoreDB) Begin() dal.Transaction { return f.tx }

func (f *fakeStoreDB) Create(entity interface{}, _ ...dal.Clause) errors.Error {
	if f.createErr != nil {
		return f.createErr
	}
	f.created = entity.(*models.TeamLevel)
	return nil
}

func (f *fakeStoreDB) All(dst interface{}, clauses ...dal.Clause) errors.Error {
	f.allClauses = clauses
	if f.allErr != nil {
		return f.allErr
	}
	*dst.(*[]*models.TeamLevel) = f.listed
	return nil
}

func (f *fakeStoreDB) First(interface{}, ...dal.Clause) errors.Error {
	panic("Store reads rows through its transaction")
}

func (f *fakeStoreDB) IsDuplicationError(error) bool { return f.duplicate }

func TestNewStoreRejectsNil(t *testing.T) {
	_, err := NewStore(nil, logruslog.Global)
	assert.NotNil(t, err)
	_, err = NewStore(&fakeStoreDB{}, nil)
	assert.NotNil(t, err)
}

func TestStoreSave(t *testing.T) {
	duplicate := errors.Default.New("duplicate")
	t.Run("inserts a project seen for the first time", func(t *testing.T) {
		db := &fakeStoreDB{}
		store, err := NewStore(db, logruslog.Global)
		require.Nil(t, err)

		err = store.Save("alpha", allSeen(1), "", testNow)

		require.Nil(t, err)
		require.NotNil(t, db.created)
		assert.Equal(t, "alpha", db.created.ProjectName)
		assert.Equal(t, LevelOne, db.created.Level)
	})
	t.Run("updates the locked row in place when the project already has one", func(t *testing.T) {
		tx := &fakeTx{row: &models.TeamLevel{ProjectName: "alpha", Level: LevelOne, LevelChangedAt: testNow.Add(-48 * time.Hour)}}
		db := &fakeStoreDB{createErr: duplicate, duplicate: true, tx: tx}
		store, err := NewStore(db, logruslog.Global)
		require.Nil(t, err)

		err = store.Save("alpha", withSeen(allSeen(1), CategoryAI, 30), "", testNow)

		require.Nil(t, err)
		require.NotNil(t, tx.updated)
		assert.True(t, tx.lockedWrite, "the row is read with a write lock")
		assert.True(t, tx.committed)
		assert.Equal(t, LevelZero, tx.updated.Level, "the level comes from the locked row, not from a stale read")
		assert.Equal(t, LevelOne, tx.updated.PreviousLevel)
	})
	t.Run("rolls back when the update fails", func(t *testing.T) {
		tx := &fakeTx{row: &models.TeamLevel{ProjectName: "alpha"}, updateErr: errors.Default.New("db down")}
		db := &fakeStoreDB{createErr: duplicate, duplicate: true, tx: tx}
		store, err := NewStore(db, logruslog.Global)
		require.Nil(t, err)

		err = store.Save("alpha", allSeen(1), "", testNow)

		assert.NotNil(t, err)
		assert.True(t, tx.rolledBack)
		assert.False(t, tx.committed)
	})
	t.Run("a failed insert that is not a duplicate is returned", func(t *testing.T) {
		db := &fakeStoreDB{createErr: errors.Default.New("db down")}
		store, err := NewStore(db, logruslog.Global)
		require.Nil(t, err)

		err = store.Save("alpha", allSeen(1), "", testNow)

		assert.NotNil(t, err)
	})
}

func TestStoreList(t *testing.T) {
	rows := []*models.TeamLevel{{ProjectName: "alpha"}, {ProjectName: "beta"}}
	store, err := NewStore(&fakeStoreDB{listed: rows}, logruslog.Global)
	require.Nil(t, err)

	got, err := store.List()

	require.Nil(t, err)
	assert.Equal(t, rows, got)

	failing, err := NewStore(&fakeStoreDB{allErr: errors.Default.New("db down")}, logruslog.Global)
	require.Nil(t, err)
	_, err = failing.List()
	assert.NotNil(t, err)
}

func TestStoreLastEvaluatedAt(t *testing.T) {
	cases := []struct {
		name   string
		listed []*models.TeamLevel
		want   *time.Time
	}{
		{"nothing evaluated yet", nil, nil},
		{"returns the newest evaluation", []*models.TeamLevel{{LastEvaluatedAt: timePtr(testNow)}}, timePtr(testNow)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, err := NewStore(&fakeStoreDB{listed: tc.listed}, logruslog.Global)
			require.Nil(t, err)

			got, err := store.LastEvaluatedAt()

			require.Nil(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSeenSkipsMissingDates(t *testing.T) {
	row := &models.TeamLevel{SonarLastSeen: timePtr(daysAgo(1)), AiLastSeen: timePtr(daysAgo(2))}

	assert.Equal(t, LastSeen{CategorySonar: daysAgo(1), CategoryAI: daysAgo(2)}, Seen(row))
}
