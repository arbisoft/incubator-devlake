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
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/core/models"
)

// storeDB is what Store needs from the DAL. dal.Dal satisfies it.
type storeDB interface {
	Begin() dal.Transaction
	Create(entity interface{}, clauses ...dal.Clause) errors.Error
	All(dst interface{}, clauses ...dal.Clause) errors.Error
	First(dst interface{}, clauses ...dal.Clause) errors.Error
	IsDuplicationError(err error) bool
}

var _ storeDB = (dal.Dal)(nil)

// Store reads and writes team_levels, which holds exactly one row per project.
type Store struct {
	db     storeDB
	logger log.Logger
}

// NewStore returns a store over db. Neither argument may be nil.
func NewStore(db storeDB, logger log.Logger) (*Store, errors.Error) {
	if db == nil || logger == nil {
		return nil, errors.Default.New("scorecard store: nil dependency")
	}
	return &Store{db: db, logger: logger}, nil
}

// Save records one evaluation of project. The first time a project is seen it inserts a row. Afterwards it
// updates that row in place, and only a change of level moves previous_level and level_changed_at. The level is
// worked out here from the row's current level, so two overlapping runs can't disagree: the insert is guarded by
// the unique project_name index, and the update by a row lock.
func (s *Store) Save(project string, seen LastSeen, failing string, now time.Time) errors.Error {
	err := s.db.Create(newTeamLevel(project, seen, failing, now))
	if err == nil {
		return nil
	}
	if !s.db.IsDuplicationError(err) {
		return errors.Default.Wrap(err, "insert the team level of "+project)
	}
	return s.update(project, seen, failing, now)
}

func (s *Store) update(project string, seen LastSeen, failing string, now time.Time) (err errors.Error) {
	tx := s.db.Begin()
	defer func() {
		if err == nil {
			return
		}
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			s.logger.Warn(rollbackErr, "scorecard: roll back the team level update of %s", project)
		}
	}()
	var row models.TeamLevel
	if err = tx.First(&row, dal.Where("project_name = ?", project), dal.Lock(true, false)); err != nil {
		return errors.Default.Wrap(err, "read the team level of "+project)
	}
	applyEvaluation(&row, seen, failing, now)
	if err = tx.Update(&row); err != nil {
		return errors.Default.Wrap(err, "update the team level of "+project)
	}
	if err = tx.Commit(); err != nil {
		return errors.Default.Wrap(err, "commit the team level of "+project)
	}
	return nil
}

// List returns every team's row, sorted by project name.
func (s *Store) List() ([]*models.TeamLevel, errors.Error) {
	var rows []*models.TeamLevel
	if err := s.db.All(&rows, dal.Orderby("project_name ASC")); err != nil {
		return nil, errors.Default.Wrap(err, "list the team levels")
	}
	return rows, nil
}

// LastEvaluatedAt returns when the newest evaluation ran, or nil when nothing was evaluated yet.
func (s *Store) LastEvaluatedAt() (*time.Time, errors.Error) {
	var rows []*models.TeamLevel
	err := s.db.All(&rows,
		dal.Where("last_evaluated_at IS NOT NULL"),
		dal.Orderby("last_evaluated_at DESC"),
		dal.Limit(1),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "read the last evaluation time")
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0].LastEvaluatedAt, nil
}

// newTeamLevel is the row of a project seen for the first time.
func newTeamLevel(project string, seen LastSeen, failing string, now time.Time) *models.TeamLevel {
	row := &models.TeamLevel{ProjectName: project, LevelChangedAt: now}
	applyEvaluation(row, seen, failing, now)
	return row
}

// applyEvaluation writes an evaluation into row. A new row holds level 0. When the level moves, previous_level
// takes the old level and level_changed_at is now. Otherwise those two columns are left alone.
func applyEvaluation(row *models.TeamLevel, seen LastSeen, failing string, now time.Time) {
	result := Evaluate(row.Level, seen, now)
	if result.Level != row.Level {
		row.PreviousLevel = row.Level
		row.Level = result.Level
		row.LevelChangedAt = now
	}
	evaluatedAt := now
	row.LastEvaluatedAt = &evaluatedAt
	row.MissingCategories = JoinCategories(result.Missing)
	row.FailingSyncs = nil
	if failing != "" {
		row.FailingSyncs = &failing
	}
	row.SonarLastSeen = seenPointer(seen, CategorySonar)
	row.PmLastSeen = seenPointer(seen, CategoryPM)
	row.VcsLastSeen = seenPointer(seen, CategoryVCS)
	row.AiLastSeen = seenPointer(seen, CategoryAI)
	row.DevopsLastSeen = seenPointer(seen, CategoryDevOps)
}

func seenPointer(seen LastSeen, category Category) *time.Time {
	t, ok := seen[category]
	if !ok {
		return nil
	}
	return &t
}

// Seen returns the row's newest data dates as a LastSeen.
func Seen(row *models.TeamLevel) LastSeen {
	seen := LastSeen{}
	for category, t := range map[Category]*time.Time{
		CategorySonar:  row.SonarLastSeen,
		CategoryPM:     row.PmLastSeen,
		CategoryVCS:    row.VcsLastSeen,
		CategoryAI:     row.AiLastSeen,
		CategoryDevOps: row.DevopsLastSeen,
	} {
		if t != nil {
			seen[category] = *t
		}
	}
	return seen
}
