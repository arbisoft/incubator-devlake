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

package projectguard

import (
	"strconv"
	"strings"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
)

// PlanProjects returns the names of the projects whose hand-written plans run a task on the connection. The plan of a
// NORMAL blueprint is made from its connections, which ConnectionProjects covers, so only an ADVANCED one's counts. The
// plans are encrypted, so they are read and decoded here and not searched in SQL.
func (o *DBOwners) PlanProjects(pluginName string, connectionID uint64) ([]string, errors.Error) {
	var blueprints []models.Blueprint
	if err := o.db.All(&blueprints, dal.Select("id, project_name, mode, plan, before_plan, after_plan")); err != nil {
		return nil, errors.Default.Wrap(err, "look up the plans that use a connection")
	}
	seen := make(map[string]bool)
	var names []string
	for i := range blueprints {
		blueprint := &blueprints[i]
		uses := planUses(blueprint.BeforePlan, pluginName, connectionID) ||
			planUses(blueprint.AfterPlan, pluginName, connectionID) ||
			(blueprint.Mode == models.BLUEPRINT_MODE_ADVANCED && planUses(blueprint.Plan, pluginName, connectionID))
		if uses && !seen[blueprint.ProjectName] {
			seen[blueprint.ProjectName] = true
			names = append(names, blueprint.ProjectName)
		}
	}
	return names, nil
}

func planUses(plan models.PipelinePlan, pluginName string, connectionID uint64) bool {
	for _, stage := range plan {
		for _, task := range stage {
			if task != nil && namesPlugin(task, pluginName) && namesConnection(task, connectionID) {
				return true
			}
		}
	}
	return false
}

// namesPlugin reports whether a task works on connections of the plugin: its own, those of github for github_graphql, and
// those of the plugin in the pluginName option, which gitextractor has.
func namesPlugin(task *models.PipelineTask, pluginName string) bool {
	if task.Plugin == pluginName || (task.Plugin == "github_graphql" && pluginName == "github") {
		return true
	}
	for key, value := range task.Options {
		if name, ok := value.(string); ok && strings.EqualFold(key, "pluginName") && name == pluginName {
			return true
		}
	}
	return false
}

// namesConnection reports whether the connectionId option of a task is the connection. Plugins decode their options
// ignoring the case of a key and accept the number as text, also in another base ("0x5").
func namesConnection(task *models.PipelineTask, connectionID uint64) bool {
	for key, value := range task.Options {
		if !strings.EqualFold(key, "connectionId") {
			continue
		}
		switch id := value.(type) {
		case float64:
			if id == float64(connectionID) {
				return true
			}
		case string:
			if parsed, err := strconv.ParseUint(strings.TrimSpace(id), 0, 64); err == nil && parsed == connectionID {
				return true
			}
		}
	}
	return false
}
