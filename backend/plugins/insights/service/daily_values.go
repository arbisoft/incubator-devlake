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
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	coremodels "github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/plugins/insights/models"
)

type DailyValueStore struct{ db dal.Dal }

func NewDailyValueStore(db dal.Dal) (*DailyValueStore, errors.Error) {
	if db == nil {
		return nil, errors.Default.New("daily value store needs a database")
	}
	return &DailyValueStore{db: db}, nil
}

func (s *DailyValueStore) Upsert(value *models.DailyValue) errors.Error {
	if err := s.db.CreateOrUpdate(value); err != nil {
		return errors.Default.Wrap(err, "store daily value")
	}
	return nil
}

func (s *DailyValueStore) ProjectExists(project string) (bool, errors.Error) {
	n, err := s.db.Count(dal.From(&coremodels.Project{}), dal.Where("name = ?", project))
	if err != nil {
		return false, errors.Default.Wrap(err, "check project")
	}
	return n > 0, nil
}

func (s *DailyValueStore) PruneBefore(project string, cutoff models.Day) errors.Error {
	err := s.db.Delete(&models.DailyValue{}, dal.Where("project_name = ? AND day < ?", project, cutoff))
	if err != nil {
		return errors.Default.Wrap(err, "prune daily values")
	}
	return nil
}

func RenameDailyValuesInTransaction(tx dal.Transaction, oldName, newName string) errors.Error {
	// core refuses renames onto an existing project, so rows under newName are orphans
	if err := tx.Delete(&models.DailyValue{}, dal.Where("project_name = ?", newName)); err != nil {
		return errors.Default.Wrap(err, "clear orphan daily values")
	}
	err := tx.UpdateColumn(&models.DailyValue{}, "project_name", newName, dal.Where("project_name = ?", oldName))
	if err != nil {
		return errors.Default.Wrap(err, "rename daily values")
	}
	return nil
}

func DeleteDailyValuesInTransaction(tx dal.Transaction, projectName string) errors.Error {
	err := tx.Delete(&models.DailyValue{}, dal.Where("project_name = ?", projectName))
	if err != nil {
		return errors.Default.Wrap(err, "delete daily values")
	}
	return nil
}

// LatestAtOrBefore returns the newest row on or before end's UTC date and within maxAge of it, or nil.
func (s *DailyValueStore) LatestAtOrBefore(project string, key models.MetricKey, end time.Time, maxAge time.Duration) (*models.DailyValue, errors.Error) {
	latest := models.NewDay(end)
	oldest := models.NewDay(end.Add(-maxAge))
	var row models.DailyValue
	err := s.db.First(&row,
		dal.Where("project_name = ? AND metric_key = ? AND day <= ? AND day >= ?", project, key, latest, oldest),
		dal.Orderby("day DESC"),
	)
	if err != nil {
		if s.db.IsErrorNotFound(err) {
			return nil, nil
		}
		return nil, errors.Default.Wrap(err, "load the latest daily value")
	}
	return &row, nil
}
