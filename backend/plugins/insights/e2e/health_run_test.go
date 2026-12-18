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
	"testing"
	"time"

	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

const (
	contractSelect = "CAST(1 AS DOUBLE) AS value, CAST(1 AS SIGNED) AS n, NULL AS numerator, NULL AS denominator"
	scopedFrom     = " FROM (SELECT 1) one WHERE 'Alpha' IN @projects"
)

func healthMetric(key models.MetricKey, axis models.Axis, sqlText string, timeout time.Duration) service.Metric {
	return service.Metric{
		Key: key, Axis: axis, Label: string(key), Direction: 1, Anchors: [4]float64{4, 3, 2, 1}, Weight: 1,
		Kind: models.KindWindow, SQL: sqlText, Timeout: timeout,
	}
}

func (w *world) healthService(metrics []service.Metric, facts []service.Metric, slots int) *service.Insights {
	registry, err := service.NewRegistry(service.DefaultQueries()...)
	require.NoError(w.t, err)
	settingsStore, err := service.NewProjectSettingsStore(w.tester.Dal)
	require.NoError(w.t, err)
	healthStore, err := service.NewHealthSettingsStore(w.tester.Dal)
	require.NoError(w.t, err)
	reader, err := service.NewMetricReader(w.reader(), w.tester.Log, time.Now, settingsStore)
	require.NoError(w.t, err)
	dailyValues, err := service.NewDailyValueStore(w.tester.Dal)
	require.NoError(w.t, err)
	svc, err := service.NewInsights(service.Deps{
		Scope: service.NewMappingScope(w.tester.Dal), Reader: w.reader(), Registry: registry,
		Cache: service.NewCache(time.Now, 10), Now: time.Now, Settings: settingsStore, Logger: w.tester.Log,
		HealthSettings: healthStore, Metrics: metrics, Facts: facts, MetricRunner: reader, StoredValues: dailyValues,
		Gate: service.NewHealthGate(slots), QueryGate: service.NewHealthGate(4), PipelineState: service.NewPipelineStateReader(w.reader()),
	})
	require.NoError(w.t, err)
	return svc
}

func TestHealthWaitForASlotDoesNotCountAgainstTheMetricLimit(t *testing.T) {
	w := newWorld(t)
	w.seedNamedProjects("Alpha")
	w.tester.FlushTabler(&models.HealthSetting{})
	activity := service.Metric{
		Key: models.FactActivity, Kind: models.KindFact, Extras: []string{"commits", "prs", "ci", "deploys", "issues", "prompts"},
		SQL: "SELECT " + contractSelect + ", 1 AS commits, 0 AS prs, 0 AS ci, 0 AS deploys, 0 AS issues, 0 AS prompts" + scopedFrom,
	}
	metrics := []service.Metric{
		healthMetric("slow", models.AxisThroughput, "SELECT CAST(1 + SLEEP(1.2) * 0 AS DOUBLE) AS value, CAST(1 AS SIGNED) AS n, NULL AS numerator, NULL AS denominator"+scopedFrom, 0),
		healthMetric("fast_a", models.AxisStability, "SELECT "+contractSelect+scopedFrom, time.Second),
		healthMetric("fast_b", models.AxisQuality, "SELECT "+contractSelect+scopedFrom, time.Second),
		healthMetric("fast_c", models.AxisFlow, "SELECT "+contractSelect+scopedFrom, time.Second),
	}
	svc := w.healthService(metrics, []service.Metric{activity}, 1)

	started := time.Now()
	resp, err := svc.Health(context.Background(), service.Caller{Admin: true}, "Alpha", "", "")
	require.NoError(t, err)
	require.Greater(t, time.Since(started), 2*time.Second, "the single slot made the metrics queue behind the slow one")

	seen := 0
	for _, axis := range resp.Axes {
		for _, m := range axis.Metrics {
			seen++
			require.Equal(t, "ok", m.Current.State, m.Key)
			require.Equal(t, "ok", m.Previous.State, m.Key)
		}
	}
	require.Equal(t, 4, seen)
}
