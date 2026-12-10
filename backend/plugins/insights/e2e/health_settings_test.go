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

	"github.com/apache/incubator-devlake/core/plugin"
	contextimpl "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/models/migrationscripts"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

func healthRow(kind, key, value string) models.HealthSetting {
	return models.HealthSetting{Kind: kind, Key: key, Value: []byte(value)}
}

func healthStore(t *testing.T, w *world) *service.HealthSettingsStore {
	w.tester.FlushTabler(&models.HealthSetting{})
	store, err := service.NewHealthSettingsStore(w.tester.Dal)
	require.NoError(t, err)
	return store
}

func TestHealthSettingsMigrationCreatesTheTable(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, w.tester.Db.Migrator().DropTable(&models.HealthSetting{}))
	require.False(t, w.tester.Db.Migrator().HasTable(&models.HealthSetting{}))

	var script plugin.MigrationScript
	for _, candidate := range migrationscripts.All() {
		if candidate.Version() == 20261211100000 {
			script = candidate
		}
	}
	require.NotNil(t, script, "migration 20261211100000 is not registered")
	basicRes := contextimpl.NewDefaultBasicRes(w.tester.Cfg, w.tester.Log, w.tester.Dal)
	require.NoError(t, script.Up(basicRes))
	require.True(t, w.tester.Db.Migrator().HasTable(&models.HealthSetting{}))

	row := healthRow(models.HealthKindAxisWeight, "flow", "1.2")
	require.NoError(t, w.tester.Dal.Create(&row))
	duplicate := healthRow(models.HealthKindAxisWeight, "flow", "1.4")
	require.Error(t, w.tester.Dal.Create(&duplicate), "kind and key are the primary key")
}

func TestHealthSettingsStoreApplyListDelete(t *testing.T) {
	w := newWorld(t)
	store := healthStore(t, w)

	empty, err := store.List()
	require.NoError(t, err)
	require.Empty(t, empty)

	require.NoError(t, store.Apply([]models.HealthSetting{
		healthRow(models.HealthKindMetricAnchors, "lead_time_h_p50", "[1,2,3,4]"),
		healthRow(models.HealthKindAxisWeight, "flow", "1.2"),
		healthRow(models.HealthKindGateThreshold, "team_size", "4"),
	}, "boss@example.test"))
	rows, err := store.List()
	require.NoError(t, err)
	require.Len(t, rows, 3)
	require.Equal(t, models.HealthKindAxisWeight, rows[0].Kind)
	require.Equal(t, models.HealthKindGateThreshold, rows[1].Kind)
	require.Equal(t, models.HealthKindMetricAnchors, rows[2].Kind)
	for _, row := range rows {
		require.Equal(t, "boss@example.test", row.UpdatedBy)
	}
	require.JSONEq(t, "[1,2,3,4]", string(rows[2].Value))

	require.NoError(t, store.Apply([]models.HealthSetting{healthRow(models.HealthKindAxisWeight, "flow", "1.4")}, "other@example.test"))
	rows, err = store.List()
	require.NoError(t, err)
	require.Len(t, rows, 3)
	require.JSONEq(t, "1.4", string(rows[0].Value))
	require.Equal(t, "other@example.test", rows[0].UpdatedBy)

	require.NoError(t, store.Delete(models.HealthKindAxisWeight, "flow"))
	require.NoError(t, store.Delete(models.HealthKindAxisWeight, "flow"), "a missing row is not an error")
	rows, err = store.List()
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, models.HealthKindGateThreshold, rows[0].Kind)

	require.NoError(t, store.Apply(nil, "boss@example.test"))
}

func TestHealthSettingsStoreApplyRollsBackOnAFailingRow(t *testing.T) {
	w := newWorld(t)
	store := healthStore(t, w)
	require.NoError(t, store.Apply([]models.HealthSetting{healthRow(models.HealthKindAxisWeight, "flow", "1.2")}, "first@example.test"))

	err := store.Apply([]models.HealthSetting{
		healthRow(models.HealthKindAxisWeight, "flow", "1.9"),
		healthRow(models.HealthKindAxisWeight, "quality", "2"),
		healthRow(models.HealthKindGateThreshold, "team_size", "not json"),
	}, "second@example.test")
	require.Error(t, err)

	rows, listErr := store.List()
	require.NoError(t, listErr)
	require.Len(t, rows, 1)
	require.Equal(t, "flow", rows[0].Key)
	require.JSONEq(t, "1.2", string(rows[0].Value))
	require.Equal(t, "first@example.test", rows[0].UpdatedBy)
}
