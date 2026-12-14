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

package impl

import (
	"encoding/json"
	"time"

	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	coremodels "github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/plugins/insights/api"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/models/migrationscripts"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/apache/incubator-devlake/plugins/insights/tasks"
	"gorm.io/gorm"
)

var _ interface {
	plugin.PluginMeta
	plugin.PluginInit
	plugin.PluginApi
	plugin.PluginModel
	plugin.PluginTask
	plugin.PluginMetric
	plugin.PluginMigration
	plugin.MetricPluginBlueprintV200
	plugin.ProjectRenameHook
	plugin.ProjectDeleteHook
} = (*Insights)(nil)

type Insights struct{}

func (p Insights) Name() string { return "insights" }

func (p Insights) Description() string {
	return "Project-scoped insights queries for the config-ui overview"
}

func (p Insights) RootPkgPath() string {
	return "github.com/apache/incubator-devlake/plugins/insights"
}

// runtime holds what Init opens once for the pipeline step.
type runtime struct {
	reader   *gorm.DB
	registry *service.MetricRegistry
	logger   log.Logger
}

var shared *runtime

func (p Insights) Init(basicRes context.BasicRes) errors.Error {
	reader, err := service.OpenReader(basicRes.GetConfigReader(), basicRes.GetLogger())
	if err != nil {
		return err
	}
	registry, err := service.NewMetricRegistry(append(service.DefaultMetrics(), service.DefaultFacts()...)...)
	if err != nil {
		return err
	}
	shared = &runtime{reader: reader, registry: registry, logger: basicRes.GetLogger()}
	return api.Init(basicRes, reader)
}

func (p Insights) SubTaskMetas() []plugin.SubTaskMeta {
	return []plugin.SubTaskMeta{tasks.StoreDailyValuesMeta}
}

func (p Insights) PrepareTaskData(taskCtx plugin.TaskContext, options map[string]interface{}) (interface{}, errors.Error) {
	op, err := tasks.DecodeAndValidateTaskOptions(options)
	if err != nil {
		return nil, err
	}
	if shared == nil {
		return nil, errors.Default.New("insights plugin is not initialised")
	}
	settings, err := service.NewProjectSettingsStore(taskCtx.GetDal())
	if err != nil {
		return nil, err
	}
	runner, err := service.NewMetricReader(shared.reader, shared.logger, time.Now, settings)
	if err != nil {
		return nil, err
	}
	store, err := service.NewDailyValueStore(taskCtx.GetDal())
	if err != nil {
		return nil, err
	}
	return &tasks.TaskData{
		Options: op,
		Metrics: shared.registry.Stored(),
		Runner:  runner,
		Store:   store,
		Now:     time.Now,
	}, nil
}

func (p Insights) RequiredDataEntities() ([]map[string]interface{}, errors.Error) {
	return []map[string]interface{}{}, nil
}

func (p Insights) IsProjectMetric() bool { return true }

func (p Insights) RunAfter() ([]string, errors.Error) { return []string{}, nil }

func (p Insights) Settings() interface{} { return nil }

func (p Insights) MigrationScripts() []plugin.MigrationScript { return migrationscripts.All() }

func (p Insights) MakeMetricPluginPipelinePlanV200(projectName string, _ json.RawMessage) (coremodels.PipelinePlan, errors.Error) {
	return coremodels.PipelinePlan{
		{
			{
				Plugin:   p.Name(),
				Options:  map[string]interface{}{"projectName": projectName},
				Subtasks: []string{tasks.StoreDailyValuesMeta.Name},
			},
		},
	}, nil
}

func (p Insights) BeforeRenameProject(tx dal.Transaction, oldName string, newName string) errors.Error {
	if err := service.RenameDailyValuesInTransaction(tx, oldName, newName); err != nil {
		return err
	}
	if err := service.RenameProjectSettingsInTransaction(tx, oldName, newName); err != nil {
		return err
	}
	api.ForgetProjectHealth(oldName)
	api.ForgetProjectHealth(newName)
	return nil
}

func (p Insights) BeforeDeleteProject(tx dal.Transaction, projectName string) errors.Error {
	if err := service.DeleteDailyValuesInTransaction(tx, projectName); err != nil {
		return err
	}
	if err := service.DeleteProjectSettingsInTransaction(tx, projectName); err != nil {
		return err
	}
	api.ForgetProjectHealth(projectName)
	return nil
}

func (p Insights) GetTablesInfo() []dal.Tabler { return models.GetTablesInfo() }

func (p Insights) ApiResources() map[string]map[string]plugin.ApiResourceHandler {
	return map[string]map[string]plugin.ApiResourceHandler{
		"projects": {
			"GET": api.ListProjects,
		},
		"query": {
			"GET": api.RunQuery,
		},
		"projects/:project/settings": {
			"GET": api.GetProjectSettings,
			"PUT": api.PutProjectSettings,
		},
		"health/projects/:project": {
			"GET": api.GetHealth,
		},
		"health/projects/:project/axes/:axis/trend": {
			"GET": api.GetAxisTrend,
		},
		"data-trust/projects/:project": {
			"GET": api.GetDataTrust,
		},
		"health/settings": {
			"GET": api.GetHealthSettings,
			"PUT": api.PutHealthSettings,
		},
		"health/settings/:kind/:key": {
			"DELETE": api.DeleteHealthSetting,
		},
	}
}
