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

package tasks

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/unithelper"
	mocklog "github.com/apache/incubator-devlake/mocks/core/log"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// DummyLogger stubs Warn with two arguments; the generated mock records three
func testLogger() *mocklog.Logger {
	l := unithelper.DummyLogger()
	l.On("Warn", mock.Anything, mock.Anything, mock.Anything).Maybe()
	return l
}

type fakeRunner struct {
	failKey  models.MetricKey
	failAll  bool
	cancelAt models.MetricKey
	cancel   context.CancelFunc
	rows     map[models.MetricKey]models.MetricRow
	calls    []models.MetricKey
	tos      []time.Time
}

func (f *fakeRunner) Run(_ context.Context, metric service.Metric, _ string, window service.MetricWindow) (models.MetricRow, errors.Error) {
	f.calls = append(f.calls, metric.Key)
	f.tos = append(f.tos, window.To)
	if metric.Key == f.cancelAt {
		f.cancel()
		return models.MetricRow{}, errors.Default.Wrap(context.Canceled, "query cancelled")
	}
	if f.failAll || metric.Key == f.failKey {
		return models.MetricRow{}, errors.Default.New("boom")
	}
	return f.rows[metric.Key], nil
}

type fakeStore struct {
	failKey   models.MetricKey
	pruneErr  errors.Error
	upserts   []models.DailyValue
	pruned    []time.Time
	prunedFor []string
	missing   bool
}

func (f *fakeStore) Upsert(value *models.DailyValue) errors.Error {
	if value.MetricKey == f.failKey {
		return errors.Default.New("write failed")
	}
	f.upserts = append(f.upserts, *value)
	return nil
}

func (f *fakeStore) ProjectExists(string) (bool, errors.Error) { return !f.missing, nil }

func (f *fakeStore) PruneBefore(project string, cutoff models.Day) errors.Error {
	f.pruned = append(f.pruned, cutoff.Time)
	f.prunedFor = append(f.prunedFor, project)
	return f.pruneErr
}

func fiveMetrics() []service.Metric {
	metrics := make([]service.Metric, 0, 5)
	for i := 1; i <= 5; i++ {
		metrics = append(metrics, service.Metric{Key: models.MetricKey(fmt.Sprintf("m%d", i)), Kind: models.KindStored})
	}
	return metrics
}

func newData(now time.Time, runner *fakeRunner, store *fakeStore) *TaskData {
	return &TaskData{
		Options: &Options{ProjectName: "alpha"},
		Metrics: fiveMetrics(),
		Runner:  runner,
		Store:   store,
		Now:     func() time.Time { return now },
	}
}

func storedKeys(store *fakeStore) []string {
	keys := make([]string, 0, len(store.upserts))
	for _, v := range store.upserts {
		keys = append(keys, string(v.MetricKey))
	}
	return keys
}

func TestStoreProjectValuesSkipsFailedMetric(t *testing.T) {
	runner := &fakeRunner{failKey: "m3"}
	store := &fakeStore{}
	require.NoError(t, storeProjectValues(context.Background(), testLogger(), newData(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), runner, store)))
	require.Equal(t, []string{"m1", "m2", "m4", "m5"}, storedKeys(store))
	require.Len(t, runner.calls, 5)
}

func TestStoreProjectValuesKeepsGoingAfterUpsertError(t *testing.T) {
	store := &fakeStore{failKey: "m2"}
	err := storeProjectValues(context.Background(), testLogger(), newData(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), &fakeRunner{}, store))
	require.Equal(t, []string{"m1", "m3", "m4", "m5"}, storedKeys(store))
	require.Error(t, err)
	require.Contains(t, err.Error(), "not stored: m2")
}

func TestStoreProjectValuesStoresNoDataRow(t *testing.T) {
	store := &fakeStore{}
	require.NoError(t, storeProjectValues(context.Background(), testLogger(), newData(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), &fakeRunner{}, store)))
	require.Len(t, store.upserts, 5)
	for _, v := range store.upserts {
		require.Nil(t, v.Value)
		require.Zero(t, v.N)
		require.Equal(t, "alpha", v.ProjectName)
	}
}

func TestStoreProjectValuesCopiesRow(t *testing.T) {
	value, num, den := 12.5, 5.0, 40.0
	runner := &fakeRunner{rows: map[models.MetricKey]models.MetricRow{"m1": {Value: &value, N: 3, Numerator: &num, Denominator: &den}}}
	store := &fakeStore{}
	require.NoError(t, storeProjectValues(context.Background(), testLogger(), newData(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), runner, store)))
	got := store.upserts[0]
	require.Equal(t, models.MetricKey("m1"), got.MetricKey)
	require.Equal(t, &value, got.Value)
	require.Equal(t, int64(3), got.N)
	require.Equal(t, &num, got.Numerator)
	require.Equal(t, &den, got.Denominator)
}

func TestStoreProjectValuesDayIsUTC(t *testing.T) {
	zone := time.FixedZone("plus5", 5*3600)
	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"late evening local is same UTC day", time.Date(2026, 12, 9, 23, 30, 0, 0, zone), time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)},
		{"early morning local is previous UTC day", time.Date(2026, 12, 10, 2, 0, 0, 0, zone), time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{}
			require.NoError(t, storeProjectValues(context.Background(), testLogger(), newData(tc.now, &fakeRunner{}, store)))
			require.Len(t, store.upserts, 5)
			for _, v := range store.upserts {
				require.True(t, tc.want.Equal(v.Day.Time), "%s != %s", tc.want, v.Day.Time)
			}
		})
	}
}

func TestStoreProjectValuesPassesEndOfStoredDay(t *testing.T) {
	want := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	for _, now := range []time.Time{time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC), time.Date(2026, 12, 9, 23, 0, 0, 0, time.UTC)} {
		runner := &fakeRunner{}
		require.NoError(t, storeProjectValues(context.Background(), testLogger(), newData(now, runner, &fakeStore{})))
		require.Len(t, runner.tos, 5)
		for _, to := range runner.tos {
			require.True(t, want.Equal(to), "%s != %s", want, to)
		}
	}
}

func TestStoreProjectValuesPrunes(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	t.Run("once at the retention cutoff", func(t *testing.T) {
		store := &fakeStore{}
		require.NoError(t, storeProjectValues(context.Background(), testLogger(), newData(now, &fakeRunner{}, store)))
		require.Len(t, store.pruned, 1)
		require.Equal(t, []string{"alpha"}, store.prunedFor)
		require.True(t, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -400).Equal(store.pruned[0]))
	})
	t.Run("error is returned", func(t *testing.T) {
		store := &fakeStore{pruneErr: errors.Default.New("prune failed")}
		err := storeProjectValues(context.Background(), testLogger(), newData(now, &fakeRunner{}, store))
		require.Error(t, err)
		require.Contains(t, err.Error(), "old values not pruned")
		require.Len(t, store.upserts, 5)
	})
}

func TestStoreProjectValuesFailsWhenEveryMetricFails(t *testing.T) {
	store := &fakeStore{}
	err := storeProjectValues(context.Background(), testLogger(), newData(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), &fakeRunner{failAll: true}, store))
	require.Error(t, err)
	require.Contains(t, err.Error(), "every metric query failed")
	require.Empty(t, store.upserts)
	require.Len(t, store.pruned, 1)
}

func TestStoreProjectValuesStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runner := &fakeRunner{cancelAt: "m3", cancel: cancel}
	store := &fakeStore{}
	err := storeProjectValues(ctx, testLogger(), newData(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), runner, store))
	require.Error(t, err)
	require.True(t, errors.Is(err, context.Canceled))
	require.Equal(t, []string{"m1", "m2"}, storedKeys(store))
	require.Equal(t, []models.MetricKey{"m1", "m2", "m3"}, runner.calls)
	require.Empty(t, store.pruned)
}

func TestStoreProjectValuesSkipsMissingProject(t *testing.T) {
	runner := &fakeRunner{}
	store := &fakeStore{missing: true}
	require.NoError(t, storeProjectValues(context.Background(), testLogger(), newData(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), runner, store)))
	require.Empty(t, runner.calls)
	require.Empty(t, store.upserts)
	require.Empty(t, store.pruned)
}

type wrongDataCtx struct{ plugin.SubTaskContext }

func (wrongDataCtx) GetData() interface{} { return "not task data" }

func TestStoreDailyValuesRejectsWrongTaskData(t *testing.T) {
	require.Error(t, StoreDailyValues(wrongDataCtx{}))
}

func TestDecodeAndValidateTaskOptions(t *testing.T) {
	op, err := DecodeAndValidateTaskOptions(map[string]interface{}{"projectName": "alpha"})
	require.NoError(t, err)
	require.Equal(t, "alpha", op.ProjectName)
	for _, options := range []map[string]interface{}{{}, {"projectName": "  "}} {
		_, err = DecodeAndValidateTaskOptions(options)
		require.Error(t, err)
		require.Equal(t, errors.BadInput.GetHttpCode(), err.GetType().GetHttpCode())
	}
}
