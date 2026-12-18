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

package api

import (
	"net/http"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	helper "github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/plugins/insights/service"
)

type projectSettingsRequest struct {
	Timezone               *string   `json:"timezone" mapstructure:"timezone"`
	ProductionEnvironments *[]string `json:"productionEnvironments" mapstructure:"productionEnvironments"`
}

func GetProjectSettings(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	resp, err := svc.GetProjectSettings(requestContext(input), service.Caller{User: input.User, Admin: input.IsCustomerAdmin}, input.Params["project"])
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{Body: resp, Status: http.StatusOK}, nil
}

func PutProjectSettings(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	var body projectSettingsRequest
	if err := helper.Decode(input.Body, &body, nil); err != nil {
		return nil, errors.BadInput.New("the request body is not valid settings JSON")
	}
	if body.Timezone == nil || body.ProductionEnvironments == nil {
		return nil, errors.BadInput.New("timezone and productionEnvironments are required")
	}
	settings := service.ProjectSettings{Timezone: *body.Timezone, ProductionEnvironments: *body.ProductionEnvironments}
	resp, err := svc.PutProjectSettings(requestContext(input), service.Caller{User: input.User, Admin: input.IsCustomerAdmin}, input.Params["project"], settings)
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{Body: resp, Status: http.StatusOK}, nil
}
