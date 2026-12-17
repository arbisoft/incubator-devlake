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
	"encoding/json"
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	coremodels "github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/helpers/e2ehelper"
	contextimpl "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/plugins/insights/models/migrationscripts"
	"github.com/stretchr/testify/require"
)

func projectSettings(t *testing.T, tester *e2ehelper.DataFlowTester) []coremodels.ProjectMetricSetting {
	var rows []coremodels.ProjectMetricSetting
	require.NoError(t, tester.Dal.All(&rows, dal.Orderby("project_name, plugin_name")))
	return rows
}

func TestEnableInsightsForProjects(t *testing.T) {
	tester := newWorld(t).tester
	tester.FlushTabler(&coremodels.Project{})
	tester.FlushTabler(&coremodels.ProjectMetricSetting{})
	basicRes := contextimpl.NewDefaultBasicRes(tester.Cfg, tester.Log, tester.Dal)
	for _, name := range []string{"fresh", "enabled", "disabled"} {
		require.NoError(t, tester.Dal.Create(&coremodels.Project{BaseProject: coremodels.BaseProject{Name: name}}))
	}
	option := json.RawMessage(`{"keep":"me"}`)
	for _, row := range []coremodels.ProjectMetricSetting{
		{BaseProjectMetricSetting: coremodels.BaseProjectMetricSetting{ProjectName: "enabled", BaseMetric: coremodels.BaseMetric{PluginName: "insights", PluginOption: option, Enable: true}}},
		{BaseProjectMetricSetting: coremodels.BaseProjectMetricSetting{ProjectName: "disabled", BaseMetric: coremodels.BaseMetric{PluginName: "insights", Enable: false}}},
		{BaseProjectMetricSetting: coremodels.BaseProjectMetricSetting{ProjectName: "fresh", BaseMetric: coremodels.BaseMetric{PluginName: "dora", Enable: true}}},
	} {
		row := row
		require.NoError(t, tester.Dal.Create(&row))
	}
	before := projectSettings(t, tester)
	require.Len(t, before, 3)

	var script = migrationscripts.All()[1]
	require.Equal(t, uint64(20261209100001), script.Version())
	require.NoError(t, script.Up(basicRes))

	after := projectSettings(t, tester)
	require.Len(t, after, 4)
	byKey := map[string]coremodels.ProjectMetricSetting{}
	for _, row := range after {
		byKey[row.ProjectName+"/"+row.PluginName] = row
	}
	added := byKey["fresh/insights"]
	require.True(t, added.Enable)
	require.JSONEq(t, "{}", string(added.PluginOption))
	for _, old := range before {
		require.Equal(t, old, byKey[old.ProjectName+"/"+old.PluginName])
	}

	require.NoError(t, script.Up(basicRes))
	require.Len(t, projectSettings(t, tester), 4)
}
