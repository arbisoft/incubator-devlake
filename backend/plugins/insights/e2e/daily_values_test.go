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

package e2e

import (
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	coremodels "github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/codequality"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/apache/incubator-devlake/plugins/insights/tasks"
	"github.com/stretchr/testify/require"
)

var fixedNow = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func (w *world) importMetricFixtures() {
	w.tester.ImportCsvIntoTabler("./snapshot_tables/cq_file_metrics.csv", &codequality.CqFileMetrics{})
	w.tester.ImportCsvIntoTabler("./snapshot_tables/project_mapping.csv", &crossdomain.ProjectMapping{})
	w.tester.ImportCsvIntoTabler("./snapshot_tables/refs.csv", &code.Ref{})
	w.tester.ImportCsvIntoTabler("./snapshot_tables/commits.csv", &code.Commit{})
	w.tester.FlushTabler(&models.DailyValue{})
	w.tester.FlushTabler(&coremodels.Project{})
	w.seedNamedProjects("alpha", "beta", "gamma")
}

func (w *world) taskData(project string, now time.Time) *tasks.TaskData {
	registry, err := service.NewMetricRegistry(service.DefaultMetrics()...)
	require.NoError(w.t, err)
	settings, err := service.NewProjectSettingsStore(w.tester.Dal)
	require.NoError(w.t, err)
	runner, err := service.NewMetricReader(w.reader(), w.tester.Log, time.Now, settings)
	require.NoError(w.t, err)
	store, err := service.NewDailyValueStore(w.tester.Dal)
	require.NoError(w.t, err)
	return &tasks.TaskData{
		Options: &tasks.Options{ProjectName: project},
		Metrics: registry.Metrics(),
		Runner:  runner,
		Store:   store,
		Now:     func() time.Time { return now },
	}
}

func (w *world) dailyValues(project string) map[string][]models.DailyValue {
	var rows []models.DailyValue
	require.NoError(w.t, w.tester.Dal.All(&rows, dal.Where("project_name = ?", project), dal.Orderby("day, metric_key")))
	byKey := map[string][]models.DailyValue{}
	for _, row := range rows {
		byKey[string(row.MetricKey)] = append(byKey[string(row.MetricKey)], row)
	}
	return byKey
}

func (w *world) countDailyValues(project string) int64 {
	n, err := w.tester.Dal.Count(dal.From(&models.DailyValue{}), dal.Where("project_name = ?", project))
	require.NoError(w.t, err)
	return n
}

type wantValue struct {
	value, numerator, denominator float64
	n                             int64
}

func requireValue(t *testing.T, want wantValue, got models.DailyValue) {
	require.NotNil(t, got.Value, got.MetricKey)
	require.NotNil(t, got.Numerator, got.MetricKey)
	require.NotNil(t, got.Denominator, got.MetricKey)
	require.InDelta(t, want.value, *got.Value, 1e-6, got.MetricKey)
	require.InDelta(t, want.numerator, *got.Numerator, 1e-6, got.MetricKey)
	require.InDelta(t, want.denominator, *got.Denominator, 1e-6, got.MetricKey)
	require.Equal(t, want.n, got.N, got.MetricKey)
}

func TestStoreDailyValues(t *testing.T) {
	w := newWorld(t)
	w.importMetricFixtures()
	day := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

	w.tester.Subtask(tasks.StoreDailyValuesMeta, w.taskData("alpha", fixedNow))
	alpha := w.dailyValues("alpha")
	require.Len(t, alpha, 5)
	want := map[models.MetricKey]wantValue{
		models.MetricTestCoveragePct:  {value: 75, n: 1, numerator: 150, denominator: 200},
		models.MetricDuplicationPct:   {value: 7.5, n: 2, numerator: 60, denominator: 800},
		models.MetricTechDebtRatio:    {value: 10, n: 2, numerator: 1500, denominator: 15000},
		models.MetricSonarBugDensity:  {value: 16, n: 2, numerator: 8, denominator: 500},
		models.MetricStaleBranchShare: {value: 0.5, n: 2, numerator: 1, denominator: 2},
	}
	for key, wantRow := range want {
		rows := alpha[string(key)]
		require.Len(t, rows, 1, key)
		require.True(t, day.Equal(rows[0].Day.Time), key)
		requireValue(t, wantRow, rows[0])
	}

	w.tester.Subtask(tasks.StoreDailyValuesMeta, w.taskData("gamma", fixedNow))
	gamma := w.dailyValues("gamma")
	require.Len(t, gamma, 5)
	for key, rows := range gamma {
		require.Len(t, rows, 1, key)
		require.Nil(t, rows[0].Value, key)
		require.Zero(t, rows[0].N, key)
	}

	w.tester.Subtask(tasks.StoreDailyValuesMeta, w.taskData("alpha", fixedNow))
	require.EqualValues(t, 5, w.countDailyValues("alpha"))
	for key, wantRow := range want {
		requireValue(t, wantRow, w.dailyValues("alpha")[string(key)][0])
	}

	w.tester.Subtask(tasks.StoreDailyValuesMeta, w.taskData("alpha", fixedNow.AddDate(0, 0, 1)))
	require.EqualValues(t, 10, w.countDailyValues("alpha"))

	w.tester.Subtask(tasks.StoreDailyValuesMeta, w.taskData("ghost", fixedNow))
	require.EqualValues(t, 0, w.countDailyValues("ghost"))
}

func TestStoreDailyValuesPrunesOldRowsPerProject(t *testing.T) {
	w := newWorld(t)
	w.importMetricFixtures()
	day := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	for _, seed := range []struct {
		project string
		age     int
	}{{"alpha", 401}, {"alpha", 399}, {"beta", 500}} {
		require.NoError(t, w.tester.Dal.Create(&models.DailyValue{
			ProjectName: seed.project,
			MetricKey:   models.MetricDuplicationPct,
			Day:         models.NewDay(day.AddDate(0, 0, -seed.age)),
		}))
	}
	w.tester.Subtask(tasks.StoreDailyValuesMeta, w.taskData("alpha", fixedNow))
	rows := w.dailyValues("alpha")[string(models.MetricDuplicationPct)]
	require.Len(t, rows, 2)
	require.True(t, day.AddDate(0, 0, -399).Equal(rows[0].Day.Time))
	require.True(t, day.Equal(rows[1].Day.Time))
	require.EqualValues(t, 1, w.countDailyValues("beta"))
}

func TestDailyValueHooks(t *testing.T) {
	w := newWorld(t)
	w.tester.FlushTabler(&models.DailyValue{})
	day := models.NewDay(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	seed := func() {
		w.tester.FlushTabler(&models.DailyValue{})
		for _, project := range []string{"alpha", "beta"} {
			for _, key := range []models.MetricKey{models.MetricDuplicationPct, models.MetricTechDebtRatio} {
				require.NoError(t, w.tester.Dal.Create(&models.DailyValue{ProjectName: project, MetricKey: key, Day: day}))
			}
		}
	}

	seed()
	for _, key := range []models.MetricKey{models.MetricDuplicationPct, models.MetricTechDebtRatio} {
		require.NoError(t, w.tester.Dal.Create(&models.DailyValue{ProjectName: "renamed", MetricKey: key, Day: day}))
	}
	tx := w.tester.Dal.Begin()
	require.NoError(t, service.RenameDailyValuesInTransaction(tx, "alpha", "renamed"))
	require.NoError(t, tx.Commit())
	require.EqualValues(t, 0, w.countDailyValues("alpha"))
	require.EqualValues(t, 2, w.countDailyValues("renamed"))
	require.EqualValues(t, 2, w.countDailyValues("beta"))

	seed()
	tx = w.tester.Dal.Begin()
	require.NoError(t, service.DeleteDailyValuesInTransaction(tx, "alpha"))
	require.NoError(t, tx.Commit())
	require.EqualValues(t, 0, w.countDailyValues("alpha"))
	require.EqualValues(t, 2, w.countDailyValues("beta"))
}
