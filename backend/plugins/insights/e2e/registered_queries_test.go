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
	"database/sql"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func sampleParams(spec service.Spec) map[string]string {
	params := make(map[string]string, len(spec.Params))
	for _, param := range spec.Params {
		switch param.Kind {
		case service.ParamTime:
			params[param.Name] = "2026-11-02"
		case service.ParamEnum:
			params[param.Name] = param.Allowed[0]
		case service.ParamInt:
			params[param.Name] = "1"
			if param.Min != 1 {
				params[param.Name] = strconv.FormatInt(param.Min, 10)
			}
		}
	}
	if spec.Range != nil {
		params[spec.Range.To] = "2026-11-09"
	}
	return params
}

func TestRegisteredQueryColumns(t *testing.T) {
	w := newWorld(t)
	w.flushTokenTables()
	reader := w.reader()
	for _, runner := range service.DefaultQueries() {
		spec := runner.Spec()
		t.Run(string(spec.ID), func(t *testing.T) {
			args, err := service.Bind(spec, sampleParams(spec), []string{"none"})
			require.NoError(t, err)
			var got []string
			txErr := service.ReadOnlyTx(context.Background(), reader, service.TxLimits{Acquire: 5 * time.Second, Statement: 10 * time.Second}, func(tx *gorm.DB) error {
				cursor, queryErr := tx.Raw(spec.SQL, args.Named()...).Rows()
				if queryErr != nil {
					return queryErr
				}
				defer cursor.Close()
				cols, colErr := cursor.Columns()
				got = cols
				return colErr
			})
			require.NoError(t, txErr)
			want := runner.Columns()
			sort.Strings(got)
			sort.Strings(want)
			require.Equal(t, want, got)
		})
	}
}

func TestMetricQueries(t *testing.T) {
	w := newWorld(t)
	w.importMetricFixtures()
	reader := w.reader()
	metricReader, err := service.NewMetricReader(reader, w.tester.Log, time.Now)
	require.NoError(t, err)
	for _, metric := range service.DefaultMetrics() {
		t.Run(string(metric.Key), func(t *testing.T) {
			_, runErr := metricReader.Run(context.Background(), metric, "none", fixedNow)
			require.NoError(t, runErr)
			txErr := service.ReadOnlyTx(context.Background(), reader, service.TxLimits{Acquire: 5 * time.Second, Statement: 10 * time.Second}, func(tx *gorm.DB) error {
				cursor, queryErr := tx.Raw(metric.SQL, sql.Named("projects", []string{"alpha", "beta"}), sql.Named("to", fixedNow)).Rows()
				if queryErr != nil {
					return queryErr
				}
				return cursor.Close()
			})
			require.NoError(t, txErr)
		})
	}
}

func TestMetricReaderRejectsBadShape(t *testing.T) {
	w := newWorld(t)
	w.importMetricFixtures()
	metricReader, err := service.NewMetricReader(w.reader())
	require.NoError(t, err)
	cases := []struct {
		name string
		sql  string
	}{
		{"misnamed column", "SELECT 1 AS val, COUNT(*) AS n, NULL AS numerator, NULL AS denominator FROM project_mapping WHERE project_name IN @projects"},
		{"two rows", "SELECT NULL AS value, COUNT(*) AS n, NULL AS numerator, NULL AS denominator FROM project_mapping WHERE project_name IN @projects GROUP BY row_id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, runErr := metricReader.Run(context.Background(), service.Metric{Key: "bad", SQL: tc.sql}, "alpha", fixedNow)
			require.Error(t, runErr)
		})
	}
}
