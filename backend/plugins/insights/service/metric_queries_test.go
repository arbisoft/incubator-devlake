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
	require.Len(t, registry.Metrics(), 5)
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
		{"from param", []Metric{{Key: "a", SQL: validMetricSQL + " AND NOW() > @from"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry, err := NewMetricRegistry(tc.metrics...)
			require.Error(t, err)
			require.Nil(t, registry)
		})
	}
}

func TestMetricRegistryAcceptsToParam(t *testing.T) {
	_, err := NewMetricRegistry(Metric{Key: "a", SQL: validMetricSQL + " AND NOW() < @to"})
	require.NoError(t, err)
}

func TestMetricRegistryMetricsKeepsOrder(t *testing.T) {
	registry, err := NewMetricRegistry(
		Metric{Key: "a", SQL: validMetricSQL},
		Metric{Key: "b", SQL: validMetricSQL},
		Metric{Key: "c", SQL: validMetricSQL},
	)
	require.NoError(t, err)
	metrics := registry.Metrics()
	require.Len(t, metrics, 3)
	require.Equal(t, models.MetricKey("a"), metrics[0].Key)
	require.Equal(t, models.MetricKey("b"), metrics[1].Key)
	require.Equal(t, models.MetricKey("c"), metrics[2].Key)
}

func TestNewMetricReaderRejectsNil(t *testing.T) {
	reader, err := NewMetricReader(nil)
	require.Error(t, err)
	require.Nil(t, reader)
}

func TestMetricReaderRunRejectsBlankProject(t *testing.T) {
	reader, err := NewMetricReader(&gorm.DB{})
	require.NoError(t, err)
	_, err = reader.Run(context.Background(), Metric{Key: "a", SQL: validMetricSQL}, "  ", time.Time{})
	require.Error(t, err)
	require.Equal(t, errors.BadInput.GetHttpCode(), err.GetType().GetHttpCode())
}
