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
	"context"
	"sort"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const validMetricSQL = "SELECT 1 AS n WHERE 1 IN @projects"

func TestDefaultMetricsRegister(t *testing.T) {
	metrics := DefaultMetrics()
	registry, err := NewMetricRegistry(metrics...)
	require.NoError(t, err)
	keys := make([]string, 0, len(metrics))
	for _, metric := range metrics {
		require.True(t, metric.Stored, metric.Key)
		keys = append(keys, string(metric.Key))
	}
	sort.Strings(keys)
	require.Equal(t, []string{
		string(models.MetricDuplicationPct),
		string(models.MetricSonarBugDensity),
		string(models.MetricStaleBranchShare),
		string(models.MetricTechDebtRatio),
		string(models.MetricTestCoveragePct),
	}, keys)
	require.Len(t, registry.Stored(), 5)
	require.Equal(t, models.QueryID("metric.test_coverage_pct"), Metric{Key: models.MetricTestCoveragePct}.ID())
}

func TestNewMetricRegistryRejects(t *testing.T) {
	cases := []struct {
		name    string
		metrics []Metric
	}{
		{"empty key", []Metric{{Key: "", SQL: validMetricSQL}}},
		{"duplicate key", []Metric{{Key: "a", SQL: validMetricSQL}, {Key: "a", SQL: validMetricSQL}}},
		{"no projects param", []Metric{{Key: "a", SQL: "SELECT 1 AS n"}}},
		{"undeclared param", []Metric{{Key: "a", SQL: validMetricSQL + " AND 2 = @other"}}},
		{"negative timeout", []Metric{{Key: "a", SQL: validMetricSQL, Timeout: -1}}},
		{"timeout below one second", []Metric{{Key: "a", SQL: validMetricSQL, Timeout: 500 * time.Millisecond}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry, err := NewMetricRegistry(tc.metrics...)
			require.Error(t, err)
			require.Nil(t, registry)
		})
	}
}

func TestMetricRegistryAcceptsWindowParams(t *testing.T) {
	_, err := NewMetricRegistry(Metric{Key: "a", SQL: validMetricSQL + " AND NOW() < @to AND NOW() > @from"})
	require.NoError(t, err)
}

func TestMetricRegistryStoredFilters(t *testing.T) {
	registry, err := NewMetricRegistry(
		Metric{Key: "a", SQL: validMetricSQL, Stored: true},
		Metric{Key: "b", SQL: validMetricSQL},
		Metric{Key: "c", SQL: validMetricSQL, Stored: true},
	)
	require.NoError(t, err)
	require.Len(t, registry.All(), 3)
	stored := registry.Stored()
	require.Len(t, stored, 2)
	require.Equal(t, models.MetricKey("a"), stored[0].Key)
	require.Equal(t, models.MetricKey("c"), stored[1].Key)
}

func TestNewMetricReaderRejectsNil(t *testing.T) {
	reader, err := NewMetricReader(nil)
	require.Error(t, err)
	require.Nil(t, reader)
}

func TestMetricReaderRunRejectsBlankProject(t *testing.T) {
	reader, err := NewMetricReader(&gorm.DB{})
	require.NoError(t, err)
	_, err = reader.Run(context.Background(), Metric{Key: "a", SQL: validMetricSQL}, "  ", MetricWindow{})
	require.Error(t, err)
	require.Equal(t, errors.BadInput.GetHttpCode(), err.GetType().GetHttpCode())
}
