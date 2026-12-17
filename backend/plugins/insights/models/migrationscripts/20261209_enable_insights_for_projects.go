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

package migrationscripts

import (
	"time"

	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
)

var _ plugin.MigrationScript = (*enableInsightsForProjects)(nil)

const insightsPluginName = "insights"

type enableInsightsForProjects struct{}

func (*enableInsightsForProjects) Up(basicRes context.BasicRes) errors.Error {
	now := time.Now()
	return basicRes.GetDal().Exec(`
INSERT INTO project_metric_settings (project_name, plugin_name, plugin_option, enable, created_at, updated_at)
SELECT p.name, ?, ?, ?, ?, ? FROM projects p
WHERE NOT EXISTS (SELECT 1 FROM project_metric_settings s WHERE s.project_name = p.name AND s.plugin_name = ?)`,
		insightsPluginName, "{}", true, now, now, insightsPluginName)
}

func (*enableInsightsForProjects) Version() uint64 { return 20261209100001 }

func (*enableInsightsForProjects) Name() string {
	return "enable insights daily values for existing projects"
}
