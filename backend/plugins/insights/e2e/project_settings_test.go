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

	"github.com/apache/incubator-devlake/plugins/insights/impl"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

func TestProjectSettingsStoreRoundTrip(t *testing.T) {
	w := newWorld(t)
	w.tester.FlushTabler(&models.ProjectSetting{})
	store, err := service.NewProjectSettingsStore(w.tester.Dal)
	require.NoError(t, err)

	got, err := store.Get("alpha")
	require.NoError(t, err)
	require.True(t, got.IsDefault)
	require.Equal(t, service.ProjectSettings{Timezone: "Asia/Karachi", ProductionEnvironments: []string{"prod"}}, got.Settings)
	require.Nil(t, got.UpdatedAt)

	first := service.ProjectSettings{Timezone: "Europe/Paris", ProductionEnvironments: []string{"live", "eu.prod"}}
	require.NoError(t, store.Put("alpha", first, "one@example.test"))
	got, err = store.Get("alpha")
	require.NoError(t, err)
	require.False(t, got.IsDefault)
	require.Equal(t, first, got.Settings)
	require.Equal(t, "one@example.test", got.UpdatedBy)
	require.NotNil(t, got.UpdatedAt)
	require.WithinDuration(t, time.Now(), *got.UpdatedAt, time.Minute)

	second := service.ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod"}}
	require.NoError(t, store.Put("alpha", second, "two@example.test"))
	got, err = store.Get("alpha")
	require.NoError(t, err)
	require.Equal(t, second, got.Settings)
	require.Equal(t, "two@example.test", got.UpdatedBy)

	other, err := store.Get("beta")
	require.NoError(t, err)
	require.True(t, other.IsDefault)
}

func TestProjectSettingsHooks(t *testing.T) {
	w := newWorld(t)
	w.tester.FlushTabler(&models.ProjectSetting{})
	w.tester.FlushTabler(&models.DailyValue{})
	store, err := service.NewProjectSettingsStore(w.tester.Dal)
	require.NoError(t, err)
	day := models.NewDay(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	seed := func() {
		w.tester.FlushTabler(&models.ProjectSetting{})
		w.tester.FlushTabler(&models.DailyValue{})
		for _, project := range []string{"alpha", "beta"} {
			require.NoError(t, store.Put(project, service.ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{project}}, "dev@example.test"))
			require.NoError(t, w.tester.Dal.Create(&models.DailyValue{ProjectName: project, MetricKey: models.MetricDuplicationPct, Day: day}))
		}
	}
	isDefault := func(project string) bool {
		got, getErr := store.Get(project)
		require.NoError(t, getErr)
		return got.IsDefault
	}

	seed()
	tx := w.tester.Dal.Begin()
	require.NoError(t, impl.Insights{}.BeforeRenameProject(tx, "alpha", "renamed"))
	require.NoError(t, tx.Commit())
	require.True(t, isDefault("alpha"))
	renamed, err := store.Get("renamed")
	require.NoError(t, err)
	require.False(t, renamed.IsDefault)
	require.Equal(t, []string{"alpha"}, renamed.Settings.ProductionEnvironments)
	require.False(t, isDefault("beta"))
	require.EqualValues(t, 0, w.countDailyValues("alpha"))
	require.EqualValues(t, 1, w.countDailyValues("renamed"))

	seed()
	tx = w.tester.Dal.Begin()
	require.NoError(t, impl.Insights{}.BeforeDeleteProject(tx, "alpha"))
	require.NoError(t, tx.Commit())
	require.True(t, isDefault("alpha"))
	require.False(t, isDefault("beta"))
	require.EqualValues(t, 0, w.countDailyValues("alpha"))
	require.EqualValues(t, 1, w.countDailyValues("beta"))
}

func TestRenameProjectSettingsOntoALeftoverRow(t *testing.T) {
	w := newWorld(t)
	w.tester.FlushTabler(&models.ProjectSetting{})
	store, err := service.NewProjectSettingsStore(w.tester.Dal)
	require.NoError(t, err)
	require.NoError(t, store.Put("alpha", service.ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"alpha"}}, "dev@example.test"))
	require.NoError(t, store.Put("renamed", service.ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"leftover"}}, "dev@example.test"))

	tx := w.tester.Dal.Begin()
	require.NoError(t, service.RenameProjectSettingsInTransaction(tx, "alpha", "renamed"))
	require.NoError(t, tx.Commit())
	got, err := store.Get("renamed")
	require.NoError(t, err)
	require.Equal(t, []string{"alpha"}, got.Settings.ProductionEnvironments)
}
