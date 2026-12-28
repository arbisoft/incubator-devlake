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
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/mitchellh/mapstructure"
)

func healthCaller(input *plugin.ApiResourceInput) service.Caller {
	return service.Caller{User: input.User, Admin: input.IsCustomerAdmin}
}

func GetHealthSettings(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	resp, err := healthSvc.GetHealthSettings(requestContext(input), healthCaller(input))
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{Body: resp, Status: http.StatusOK}, nil
}

// decodeSettingsBody rejects fields the request type does not have.
func decodeSettingsBody(body map[string]interface{}, into *models.HealthSettingsRequest) error {
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{ErrorUnused: true, Result: into})
	if err != nil {
		return err
	}
	return decoder.Decode(body)
}

func PutHealthSettings(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	if !input.IsCustomerAdmin {
		return nil, errors.Forbidden.New(plugin.CustomerAdminRequiredMessage)
	}
	var body models.HealthSettingsRequest
	if err := decodeSettingsBody(input.Body, &body); err != nil {
		return nil, errors.BadInput.New("the request body is not valid scoring settings JSON")
	}
	resp, err := healthSvc.PutHealthSettings(requestContext(input), healthCaller(input), body)
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{Body: resp, Status: http.StatusOK}, nil
}

func DeleteHealthSetting(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	resp, err := healthSvc.ResetHealthSetting(requestContext(input), healthCaller(input), input.Params["kind"], input.Params["key"])
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{Body: resp, Status: http.StatusOK}, nil
}
