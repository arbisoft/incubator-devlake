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
	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/plugins/insights/api"
	"github.com/apache/incubator-devlake/plugins/insights/models"
)

var _ interface {
	plugin.PluginMeta
	plugin.PluginInit
	plugin.PluginApi
	plugin.PluginModel
} = (*Insights)(nil)

type Insights struct{}

func (p Insights) Name() string { return "insights" }

func (p Insights) Description() string {
	return "Project-scoped insights queries for the config-ui overview"
}

func (p Insights) RootPkgPath() string {
	return "github.com/apache/incubator-devlake/plugins/insights"
}

func (p Insights) Init(basicRes context.BasicRes) errors.Error {
	return api.Init(basicRes)
}

func (p Insights) GetTablesInfo() []dal.Tabler { return models.GetTablesInfo() }

func (p Insights) ApiResources() map[string]map[string]plugin.ApiResourceHandler {
	return map[string]map[string]plugin.ApiResourceHandler{
		"projects": {
			"GET": api.ListProjects,
		},
		"query": {
			"POST": api.RunQuery,
		},
	}
}
