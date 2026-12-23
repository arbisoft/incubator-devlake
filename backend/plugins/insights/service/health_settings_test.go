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
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
)

func hrow(kind, key, value string) models.HealthSetting {
	return models.HealthSetting{Kind: kind, Key: key, Value: []byte(value)}
}

// sharedHealthStore keeps real rows, so one save sees what another stored.
type sharedHealthStore struct {
	mu   sync.Mutex
	rows map[[2]string]models.HealthSetting
}

func (s *sharedHealthStore) List() ([]models.HealthSetting, errors.Error) {
	s.mu.Lock()
	rows := make([]models.HealthSetting, 0, len(s.rows))
	for _, row := range s.rows {
		rows = append(rows, row)
	}
	s.mu.Unlock()
	// stands in for the database round trip between a read and the write that follows it
	time.Sleep(time.Millisecond)
	return rows, nil
}

func (s *sharedHealthStore) Apply(overrides []models.HealthSetting, _ string) errors.Error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, row := range overrides {
		s.rows[[2]string{row.Kind, row.Key}] = row
	}
	return nil
}

func (s *sharedHealthStore) Delete(kind, key string) errors.Error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rows, [2]string{kind, key})
	return nil
}

func settingsRequest(t *testing.T, body string) models.HealthSettingsRequest {
	var req models.HealthSettingsRequest
	require.NoError(t, json.Unmarshal([]byte(body), &req))
	return req
}

func TestPutHealthSettingsConcurrentSavesStayValid(t *testing.T) {
	const rounds = 50
	svc, _, _ := newServiceWithClock(t, nil, time.Now)
	requests := []models.HealthSettingsRequest{
		settingsRequest(t, `{"axisWeights":{"throughput":0,"stability":0,"quality":0}}`),
		settingsRequest(t, `{"axisWeights":{"ci_health":0,"flow":0,"predictability":0}}`),
	}
	defaults, err := DefaultHealthRows(svc.metrics)
	require.NoError(t, err)
	broken := 0
	for round := 0; round < rounds; round++ {
		store := &sharedHealthStore{rows: map[[2]string]models.HealthSetting{}}
		svc.healthSettings = store
		results := make([]errors.Error, len(requests))
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range requests {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				_, results[i] = svc.PutHealthSettings(context.Background(), Caller{Admin: true}, requests[i])
			}(i)
		}
		close(start)
		wg.Wait()

		stored, err := store.List()
		require.NoError(t, err)
		merged, err := Merge(defaults, stored)
		require.NoError(t, err)
		rejected := 0
		for _, err := range results {
			if err != nil {
				require.Equal(t, 400, err.GetType().GetHttpCode())
				rejected++
			}
		}
		if ValidateScoringSettings(merged, svc.metrics) != nil || rejected != 1 {
			broken++
		}
	}
	require.Zero(t, broken, "rounds out of %d that stored invalid settings or did not reject exactly one save", rounds)
}

func TestPutHealthSettingsRejectsNullAndEmpty(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"a null axis weight", `{"axisWeights":{"flow":null}}`},
		{"a null anchor", `{"metrics":{"lead_time_h_p50":{"anchors":[null,1,2,3]}}}`},
		{"a null gate threshold", `{"gateThresholds":{"low_activity_commits":null}}`},
		{"an empty request", `{}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, _ := newServiceWithClock(t, nil, time.Now)
			_, err := svc.PutHealthSettings(context.Background(), Caller{Admin: true}, settingsRequest(t, tc.body))
			require.Error(t, err)
			require.Equal(t, 400, err.GetType().GetHttpCode())
			require.Empty(t, svc.healthSettings.(*fakeHealthStore).applied)
		})
	}
}

func TestHealthSettingsDropOnlyTheOverridesTheCatalogNoLongerAccepts(t *testing.T) {
	svc, _, _ := newServiceWithClock(t, nil, time.Now)
	svc.healthSettings.(*fakeHealthStore).rows = []models.HealthSetting{
		// lead time is lower-is-better, so ascending from worst to best is rejected
		hrow(models.HealthKindMetricAnchors, "lead_time_h_p50", "[4320,720,168,24]"),
		hrow(models.HealthKindMetricWeight, "deploy_freq_per_day", "0.4"),
	}
	defaults := DefaultScoringSettings(svc.metrics)

	effective := svc.EffectiveScoringSettings()
	require.Equal(t, 0.4, effective.Metrics[models.MetricDeployFreqPerDay].Weight)
	require.Equal(t, defaults.Metrics[models.MetricLeadTimeHP50].Anchors, effective.Metrics[models.MetricLeadTimeHP50].Anchors)

	resp, err := svc.GetHealthSettings(context.Background(), Caller{})
	require.NoError(t, err)
	overridden := map[models.MetricKey]models.HealthMetricOverridden{}
	for _, m := range resp.Metrics {
		overridden[m.Key] = m.Overridden
	}
	require.True(t, overridden[models.MetricDeployFreqPerDay].Weight)
	require.False(t, overridden[models.MetricLeadTimeHP50].Anchors)

	_, err = svc.PutHealthSettings(context.Background(), Caller{Admin: true}, settingsRequest(t, `{"axisWeights":{"flow":2}}`))
	require.NoError(t, err)
}

func TestDefaultScoringSettings(t *testing.T) {
	metrics := DefaultMetrics()
	settings := DefaultScoringSettings(metrics)

	require.Equal(t, map[models.Axis]float64{
		models.AxisThroughput: 1, models.AxisStability: 1.25, models.AxisQuality: 1.25, models.AxisCIHealth: 1,
		models.AxisFlow: 1, models.AxisPredictability: 0.75, models.AxisSustainability: 1, models.AxisAILeverage: 1,
	}, settings.AxisWeights)
	require.Equal(t, map[string]float64{
		"team_size": 6, "batch_prs_per_deploy": 1.5, "low_activity_commits": 5, "low_activity_prs": 2,
	}, settings.Thresholds)
	require.Len(t, settings.Metrics, len(metrics))
	for _, metric := range metrics {
		got := settings.Metrics[metric.Key]
		require.Equal(t, MetricSettings{Weight: metric.Weight, Enabled: true, Anchors: metric.Anchors, MinN: metric.MinN}, got, metric.Key)
	}
	require.Empty(t, settings.Overridden.Axes)
	require.Empty(t, settings.Overridden.Metrics)
	require.Empty(t, settings.Overridden.Thresholds)
}

func TestGateThresholdBounds(t *testing.T) {
	require.Equal(t, []GateThreshold{
		{Key: "team_size", Default: 6, Min: 1, Max: 50},
		{Key: "batch_prs_per_deploy", Default: 1.5, Min: 1, Max: 20},
		{Key: "low_activity_commits", Default: 5, Min: 0, Max: 100},
		{Key: "low_activity_prs", Default: 2, Min: 0, Max: 100},
	}, GateThresholds())
}

func TestMergeOfDefaultRowsEqualsDefaults(t *testing.T) {
	metrics := DefaultMetrics()
	rows, err := DefaultHealthRows(metrics)
	require.NoError(t, err)
	merged, err := Merge(rows, nil)
	require.NoError(t, err)
	require.Equal(t, DefaultScoringSettings(metrics), merged)
}

func TestMergeAppliesOverridesAndMarksThem(t *testing.T) {
	metrics := DefaultMetrics()
	defaults, err := DefaultHealthRows(metrics)
	require.NoError(t, err)
	merged, err := Merge(defaults, []models.HealthSetting{
		hrow(models.HealthKindAxisWeight, "flow", "1.2"),
		hrow(models.HealthKindMetricWeight, "lead_time_h_p50", "0.4"),
		hrow(models.HealthKindMetricEnabled, "lead_time_h_p50", "false"),
		hrow(models.HealthKindMetricAnchors, "lead_time_h_p50", "[1,2,3,4]"),
		hrow(models.HealthKindMetricMinN, "lead_time_h_p50", "3"),
		hrow(models.HealthKindGateThreshold, "team_size", "4"),
		hrow(models.HealthKindAxisWeight, "flow", "1.4"),
	})
	require.NoError(t, err)
	require.Equal(t, 1.4, merged.AxisWeights[models.AxisFlow])
	require.Equal(t, MetricSettings{Weight: 0.4, Enabled: false, Anchors: [4]float64{1, 2, 3, 4}, MinN: 3}, merged.Metrics[models.MetricLeadTimeHP50])
	require.Equal(t, 4.0, merged.Thresholds["team_size"])
	require.Equal(t, map[models.Axis]bool{models.AxisFlow: true}, merged.Overridden.Axes)
	require.Equal(t, map[models.MetricKey]models.HealthMetricOverridden{
		models.MetricLeadTimeHP50: {Weight: true, Enabled: true, Anchors: true, MinN: true},
	}, merged.Overridden.Metrics)
	require.Equal(t, map[string]bool{"team_size": true}, merged.Overridden.Thresholds)
	require.Equal(t, DefaultScoringSettings(metrics).AxisWeights[models.AxisStability], merged.AxisWeights[models.AxisStability])
}

func TestMergeRejectsBadRows(t *testing.T) {
	cases := []struct {
		name string
		row  models.HealthSetting
	}{
		{"unknown kind", hrow("bogus", "flow", "1")},
		{"unknown axis", hrow(models.HealthKindAxisWeight, "bogus", "1")},
		{"unknown metric for a weight", hrow(models.HealthKindMetricWeight, "bogus", "1")},
		{"unknown metric for enabled", hrow(models.HealthKindMetricEnabled, "bogus", "true")},
		{"unknown metric for anchors", hrow(models.HealthKindMetricAnchors, "bogus", "[1,2,3,4]")},
		{"unknown metric for min n", hrow(models.HealthKindMetricMinN, "bogus", "1")},
		{"unknown threshold", hrow(models.HealthKindGateThreshold, "bogus", "1")},
		{"axis weight not a number", hrow(models.HealthKindAxisWeight, "flow", `"x"`)},
		{"axis weight null", hrow(models.HealthKindAxisWeight, "flow", "null")},
		{"axis weight empty", hrow(models.HealthKindAxisWeight, "flow", "")},
		{"metric weight not a number", hrow(models.HealthKindMetricWeight, "lead_time_h_p50", "true")},
		{"enabled not a bool", hrow(models.HealthKindMetricEnabled, "lead_time_h_p50", "1")},
		{"anchors too short", hrow(models.HealthKindMetricAnchors, "lead_time_h_p50", "[1,2,3]")},
		{"anchors too long", hrow(models.HealthKindMetricAnchors, "lead_time_h_p50", "[1,2,3,4,5]")},
		{"anchors not numbers", hrow(models.HealthKindMetricAnchors, "lead_time_h_p50", `["a",2,3,4]`)},
		{"min n fractional", hrow(models.HealthKindMetricMinN, "lead_time_h_p50", "1.5")},
		{"threshold not a number", hrow(models.HealthKindGateThreshold, "team_size", `"six"`)},
	}
	defaults, err := DefaultHealthRows(DefaultMetrics())
	require.NoError(t, err)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Merge(defaults, []models.HealthSetting{tc.row})
			require.Error(t, err)
			require.Equal(t, 400, err.GetType().GetHttpCode())
		})
	}
}

func TestMergeRejectsBadDefaults(t *testing.T) {
	_, err := Merge([]models.HealthSetting{hrow("bogus", "x", "1")}, nil)
	require.Error(t, err)
	require.Equal(t, 400, err.GetType().GetHttpCode())
}

func TestValidateScoringSettings(t *testing.T) {
	metrics := append(DefaultMetrics(), testMetric("descriptive", models.AxisThroughput, 0, 0))
	valid := func() ScoringSettings { return DefaultScoringSettings(metrics) }
	setMetric := func(s *ScoringSettings, key models.MetricKey, edit func(m *MetricSettings)) {
		m := s.Metrics[key]
		edit(&m)
		s.Metrics[key] = m
	}
	cases := []struct {
		name    string
		mutate  func(s *ScoringSettings)
		wantMsg string
	}{
		{"defaults are valid", func(s *ScoringSettings) {}, ""},
		{"axis weight above 5", func(s *ScoringSettings) { s.AxisWeights[models.AxisFlow] = 5.01 }, "flow"},
		{"axis weight below 0", func(s *ScoringSettings) { s.AxisWeights[models.AxisFlow] = -0.01 }, "flow"},
		{"axis weight at 5 is fine", func(s *ScoringSettings) { s.AxisWeights[models.AxisFlow] = 5 }, ""},
		{"metric weight above 5", func(s *ScoringSettings) {
			setMetric(s, models.MetricLeadTimeHP50, func(m *MetricSettings) { m.Weight = 6 })
		}, "lead_time_h_p50"},
		{"metric weight below 0", func(s *ScoringSettings) {
			setMetric(s, models.MetricLeadTimeHP50, func(m *MetricSettings) { m.Weight = -1 })
		}, "lead_time_h_p50"},
		{
			"anchors not ordered for a lower-is-better metric",
			func(s *ScoringSettings) {
				setMetric(s, models.MetricLeadTimeHP50, func(m *MetricSettings) { m.Anchors = [4]float64{10, 5, 20, 30} })
			},
			"lead_time_h_p50",
		},
		{
			"anchors reversed for a higher-is-better metric",
			func(s *ScoringSettings) {
				setMetric(s, models.MetricDeployFreqPerDay, func(m *MetricSettings) { m.Anchors = [4]float64{1, 2, 3, 4} })
			},
			"deploy_freq_per_day",
		},
		{
			"anchors that tie",
			func(s *ScoringSettings) {
				setMetric(s, models.MetricDeployFreqPerDay, func(m *MetricSettings) { m.Anchors = [4]float64{4, 3, 3, 1} })
			},
			"deploy_freq_per_day",
		},
		{
			"a descriptive metric's anchors can't be overridden",
			func(s *ScoringSettings) {
				s.Overridden.Metrics["descriptive"] = models.HealthMetricOverridden{Anchors: true}
			},
			"descriptive",
		},
		{
			"a descriptive metric's weight can't be overridden",
			func(s *ScoringSettings) {
				s.Overridden.Metrics["descriptive"] = models.HealthMetricOverridden{Weight: true}
			},
			"descriptive",
		},
		{
			"a descriptive metric may still be disabled or given a min n",
			func(s *ScoringSettings) {
				s.Overridden.Metrics["descriptive"] = models.HealthMetricOverridden{Enabled: true, MinN: true}
			},
			"",
		},
		{"min n below 0", func(s *ScoringSettings) {
			setMetric(s, models.MetricLeadTimeHP50, func(m *MetricSettings) { m.MinN = -1 })
		}, "lead_time_h_p50"},
		{"min n above 10000", func(s *ScoringSettings) {
			setMetric(s, models.MetricLeadTimeHP50, func(m *MetricSettings) { m.MinN = 10001 })
		}, "lead_time_h_p50 minN 10001"},
		{"min n of 10000 is fine", func(s *ScoringSettings) {
			setMetric(s, models.MetricLeadTimeHP50, func(m *MetricSettings) { m.MinN = 10000 })
		}, ""},
		{"min n of 0 is fine", func(s *ScoringSettings) {
			setMetric(s, models.MetricLeadTimeHP50, func(m *MetricSettings) { m.MinN = 0 })
		}, ""},
		{"team size below its minimum", func(s *ScoringSettings) { s.Thresholds["team_size"] = 0 }, "team_size"},
		{"team size above its maximum", func(s *ScoringSettings) { s.Thresholds["team_size"] = 51 }, "team_size"},
		{"batch below its minimum", func(s *ScoringSettings) { s.Thresholds["batch_prs_per_deploy"] = 0.9 }, "batch_prs_per_deploy"},
		{"batch above its maximum", func(s *ScoringSettings) { s.Thresholds["batch_prs_per_deploy"] = 20.1 }, "batch_prs_per_deploy"},
		{"low commits below its minimum", func(s *ScoringSettings) { s.Thresholds["low_activity_commits"] = -1 }, "low_activity_commits"},
		{"low commits above its maximum", func(s *ScoringSettings) { s.Thresholds["low_activity_commits"] = 101 }, "low_activity_commits"},
		{"low prs below its minimum", func(s *ScoringSettings) { s.Thresholds["low_activity_prs"] = -1 }, "low_activity_prs"},
		{"low prs above its maximum", func(s *ScoringSettings) { s.Thresholds["low_activity_prs"] = 101 }, "low_activity_prs"},
		{"threshold at its bound is fine", func(s *ScoringSettings) { s.Thresholds["team_size"] = 50 }, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := valid()
			tc.mutate(&s)
			err := ValidateScoringSettings(s, metrics)
			if tc.wantMsg == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			require.Equal(t, 400, err.GetType().GetHttpCode())
			require.Contains(t, err.Error(), tc.wantMsg)
		})
	}
}

func TestValidateScoringSettingsNeedsFiveWeightedAxes(t *testing.T) {
	metrics := DefaultMetrics()
	axes := models.Axes()
	cases := []struct {
		name     string
		disabled int
		wantErr  bool
	}{
		{"three axes at weight 0 leaves five", 3, false},
		{"four axes at weight 0 leaves four", 4, true},
		{"all axes at weight 0", 8, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := DefaultScoringSettings(metrics)
			for _, axis := range axes[:tc.disabled] {
				s.AxisWeights[axis] = 0
			}
			err := ValidateScoringSettings(s, metrics)
			if !tc.wantErr {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			require.Equal(t, 400, err.GetType().GetHttpCode())
			require.Contains(t, err.Error(), "at least 5 axes")
		})
	}

	emptied := []struct {
		name  string
		empty func(m *MetricSettings)
	}{
		{"every metric disabled on four axes", func(m *MetricSettings) { m.Enabled = false }},
		{"every metric at weight 0 on four axes", func(m *MetricSettings) { m.Weight = 0 }},
	}
	for _, tc := range emptied {
		t.Run(tc.name, func(t *testing.T) {
			s := DefaultScoringSettings(metrics)
			for _, metric := range metrics {
				for _, axis := range axes[:4] {
					if metric.Axis == axis {
						m := s.Metrics[metric.Key]
						tc.empty(&m)
						s.Metrics[metric.Key] = m
					}
				}
			}
			err := ValidateScoringSettings(s, metrics)
			require.Error(t, err)
			require.Equal(t, 400, err.GetType().GetHttpCode())
			require.Contains(t, err.Error(), "at least 5 axes need a weight above 0 and an enabled, weighted metric, got 4")
		})
	}
}

func TestValidateScoringSettingsReportsEveryProblemTogether(t *testing.T) {
	metrics := DefaultMetrics()
	s := DefaultScoringSettings(metrics)
	s.AxisWeights[models.AxisFlow] = 9
	s.Thresholds["team_size"] = 99
	m := s.Metrics[models.MetricLeadTimeHP50]
	m.MinN = -3
	s.Metrics[models.MetricLeadTimeHP50] = m
	err := ValidateScoringSettings(s, metrics)
	require.Error(t, err)
	for _, want := range []string{"flow", "team_size", "lead_time_h_p50"} {
		require.Contains(t, err.Error(), want)
	}
}

func TestStoredRowsForRemovedKeysAreDropped(t *testing.T) {
	ctx := context.Background()
	stale := []models.HealthSetting{
		hrow(models.HealthKindMetricWeight, "metric_that_is_gone", "1"),
		hrow("kind_that_is_gone", "flow", "1"),
		hrow(models.HealthKindAxisWeight, "flow", "2"),
	}

	t.Run("get works and the other rows still apply", func(t *testing.T) {
		svc, _, logger := newServiceWithClock(t, nil, time.Now)
		svc.healthSettings.(*fakeHealthStore).rows = stale
		resp, err := svc.GetHealthSettings(ctx, Caller{})
		require.NoError(t, err)
		for _, axis := range resp.Axes {
			if axis.Key == models.AxisFlow {
				require.Equal(t, 2.0, axis.Weight)
			} else {
				require.Equal(t, axis.DefaultWeight, axis.Weight, axis.Key)
			}
		}
		require.Contains(t, strings.Join(logger.warned(), "\n"), "metric_that_is_gone")
		require.Contains(t, strings.Join(logger.warned(), "\n"), "kind_that_is_gone")
	})

	t.Run("put and delete work", func(t *testing.T) {
		svc, _, _ := newServiceWithClock(t, nil, time.Now)
		svc.healthSettings.(*fakeHealthStore).rows = stale
		_, err := svc.PutHealthSettings(ctx, Caller{Admin: true}, models.HealthSettingsRequest{AxisWeights: map[models.Axis]*float64{models.AxisStability: fp(1)}})
		require.NoError(t, err)
		_, err = svc.ResetHealthSetting(ctx, Caller{Admin: true}, models.HealthKindAxisWeight, "flow")
		require.NoError(t, err)
	})

	t.Run("a request row for an unknown key is still rejected", func(t *testing.T) {
		svc, _, _ := newServiceWithClock(t, nil, time.Now)
		weight := 1.0
		_, err := svc.PutHealthSettings(ctx, Caller{Admin: true}, models.HealthSettingsRequest{Metrics: map[models.MetricKey]models.HealthMetricPatch{"metric_that_is_gone": {Weight: &weight}}})
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
	})

	t.Run("scoring uses the defaults for everything else", func(t *testing.T) {
		svc, _, _ := newServiceWithClock(t, nil, time.Now)
		svc.healthSettings.(*fakeHealthStore).rows = stale
		got := svc.EffectiveScoringSettings()
		want := DefaultScoringSettings(svc.metrics)
		require.Equal(t, 2.0, got.AxisWeights[models.AxisFlow])
		got.AxisWeights[models.AxisFlow] = want.AxisWeights[models.AxisFlow]
		got.Overridden, want.Overridden = Overridden{}, Overridden{}
		require.Equal(t, want, got)
	})
}

func TestEffectiveScoringSettingsFallBackToDefaults(t *testing.T) {
	invalid := []models.HealthSetting{
		hrow(models.HealthKindAxisWeight, "flow", "0"),
		hrow(models.HealthKindAxisWeight, "quality", "0"),
		hrow(models.HealthKindAxisWeight, "stability", "0"),
		hrow(models.HealthKindAxisWeight, "ci_health", "0"),
	}
	cases := []struct {
		name  string
		store *fakeHealthStore
	}{
		{"validation fails", &fakeHealthStore{rows: invalid}},
		{"a stored value is malformed", &fakeHealthStore{rows: []models.HealthSetting{hrow(models.HealthKindAxisWeight, "flow", `"x"`)}}},
		{"the read fails", &fakeHealthStore{listError: errors.Default.New("db down")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, logger := newServiceWithClock(t, nil, time.Now)
			svc.healthSettings = tc.store
			require.Equal(t, DefaultScoringSettings(svc.metrics), svc.EffectiveScoringSettings())
			require.NotEmpty(t, logger.warned())
		})
	}
}
