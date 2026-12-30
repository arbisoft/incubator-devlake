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
	"context"
	"sync"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	coremodels "github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type countRow struct {
	N int64 `gorm:"column:n"`
}

type nameRow struct {
	Name string `gorm:"column:name"`
}

// reader opens the world's read-only pool once and closes it when the test ends.
func (w *world) reader() *gorm.DB {
	if w.db == nil {
		reader, err := service.OpenReader(w.tester.Cfg, w.tester.Log)
		require.NoError(w.t, err)
		w.db = reader
		w.t.Cleanup(func() { closePool(reader) })
	}
	return w.db
}

func closePool(db *gorm.DB) {
	if pool, err := db.DB(); err == nil {
		_ = pool.Close()
	}
}

func (w *world) seedNamedProjects(names ...string) {
	for _, name := range names {
		require.NoError(w.t, w.tester.Dal.Create(&coremodels.Project{BaseProject: coremodels.BaseProject{Name: name}}))
	}
}

func bindProjects(t *testing.T, spec service.Spec, projects ...string) service.BoundArgs {
	args, err := service.Bind(spec, nil, projects, service.ServerValues{})
	require.NoError(t, err)
	return args
}

func TestReadOnlyTxRefusesWrites(t *testing.T) {
	w := newWorld(t)
	err := service.ReadOnlyTx(context.Background(), w.reader(), service.TxLimits{Acquire: time.Second, Statement: time.Second}, func(tx *gorm.DB) error {
		return tx.Exec("INSERT INTO projects (name) VALUES ('should-not-exist')").Error
	})
	require.Error(t, err)
	n, countErr := w.tester.Dal.Count(dal.From(&coremodels.Project{}), dal.Where("name = ?", "should-not-exist"))
	require.NoError(t, countErr)
	require.Zero(t, n)
}

func runSleepers(t *testing.T, acquire time.Duration, callers int) []errors.Error {
	w := newWorld(t)
	db := w.reader()
	pool, dbErr := db.DB()
	require.NoError(t, dbErr)
	pool.SetMaxOpenConns(2)
	limits := service.TxLimits{Acquire: acquire, Statement: time.Second}
	results := make([]errors.Error, callers)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = service.ReadOnlyTx(context.Background(), db, limits, func(tx *gorm.DB) error {
				return tx.Exec("SELECT SLEEP(0.9)").Error
			})
		}(i)
	}
	wg.Wait()
	return results
}

func TestReadOnlyTxWaitDoesNotCountAgainstTheLimit(t *testing.T) {
	for i, err := range runSleepers(t, 5*time.Second, 8) {
		require.NoError(t, err, "caller %d", i)
	}
}

func TestReadOnlyTxBusyPool(t *testing.T) {
	ok, busy := 0, 0
	for _, err := range runSleepers(t, 100*time.Millisecond, 4) {
		if err == nil {
			ok++
			continue
		}
		require.Equal(t, errors.Unavailable.GetHttpCode(), err.GetType().GetHttpCode())
		busy++
	}
	require.Equal(t, 2, ok)
	require.Equal(t, 2, busy)
}

func TestQueryTimeLimit(t *testing.T) {
	w := newWorld(t)
	spec := service.Spec{
		ID:      "test.slow",
		SQL:     "SELECT COUNT(*) AS n FROM information_schema.columns a, information_schema.columns b, information_schema.columns c WHERE 'x' IN @projects",
		MaxRows: 10,
		Timeout: 300 * time.Millisecond,
	}
	runner := service.DefineQuery[countRow](spec)
	started := time.Now()
	_, err := runner.Run(context.Background(), w.reader(), spec.SQL, spec.MaxRows, bindProjects(t, spec, "x"))
	require.Error(t, err)
	require.Equal(t, errors.Timeout.GetHttpCode(), err.GetType().GetHttpCode())
	require.Less(t, time.Since(started), 4*time.Second)
}

func TestQueryRowCap(t *testing.T) {
	w := newWorld(t)
	w.seedNamedProjects("Alpha", "Beta", "Gamma")
	cases := []struct {
		name      string
		maxRows   int
		wantRows  int
		truncated bool
	}{
		{"cap below row count truncates", 2, 2, true},
		{"cap at row count does not", 3, 3, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := service.Spec{
				ID:      models.QueryID("test.cap"),
				SQL:     "SELECT name FROM projects WHERE name IN @projects ORDER BY name",
				MaxRows: tc.maxRows,
			}
			runner := service.DefineQuery[nameRow](spec)
			resp, err := runner.Run(context.Background(), w.reader(), spec.SQL, spec.MaxRows, bindProjects(t, spec, "Alpha", "Beta", "Gamma"))
			require.NoError(t, err)
			result, ok := resp.(service.Result[nameRow])
			require.True(t, ok)
			require.Len(t, result.Rows, tc.wantRows)
			require.Equal(t, tc.truncated, result.Meta.Truncated)
		})
	}
}

func TestRunUsesPassedSQLAndCap(t *testing.T) {
	w := newWorld(t)
	w.seedNamedProjects("Alpha", "Beta", "Gamma")
	spec := service.Spec{
		ID:      models.QueryID("test.passed"),
		SQL:     "SELECT name FROM projects WHERE name IN @projects AND name = 'none' ORDER BY name",
		MaxRows: 10,
	}
	runner := service.DefineQuery[nameRow](spec)
	sqlText := "SELECT name FROM projects WHERE name IN @projects ORDER BY name"
	resp, err := runner.Run(context.Background(), w.reader(), sqlText, 2, bindProjects(t, spec, "Alpha", "Beta", "Gamma"))
	require.NoError(t, err)
	result, ok := resp.(service.Result[nameRow])
	require.True(t, ok)
	require.Equal(t, []nameRow{{Name: "Alpha"}, {Name: "Beta"}}, result.Rows)
	require.True(t, result.Meta.Truncated)
}

func TestReadOnlyTxAfterACancelledQueryOnTheOnlyConnection(t *testing.T) {
	w := newWorld(t)
	db := w.reader()
	pool, dbErr := db.DB()
	require.NoError(t, dbErr)
	pool.SetMaxOpenConns(1)
	limits := service.TxLimits{Acquire: 5 * time.Second, Statement: time.Second}

	// the server limit is lifted so only the Go context, at the limit plus the slack, ends the statement
	slow := service.ReadOnlyTx(context.Background(), db, limits, func(tx *gorm.DB) error {
		if err := tx.Exec("SET SESSION max_execution_time = 0").Error; err != nil {
			return err
		}
		return tx.Exec("SELECT SLEEP(5)").Error
	})
	require.Error(t, slow)
	t.Logf("slow query: %v", slow)

	quick := service.ReadOnlyTx(context.Background(), db, limits, func(tx *gorm.DB) error {
		return tx.Exec("SELECT 1").Error
	})
	if quick != nil {
		t.Logf("quick query after it: %v", quick)
	}
	require.NoError(t, quick)
}
