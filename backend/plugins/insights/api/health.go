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
)

// ForgetProjectHealth drops what the health service holds for a renamed or deleted project.
func ForgetProjectHealth(project string) {
	if scoreSvc != nil {
		scoreSvc.ForgetProject(project)
	}
}

func GetHealth(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	resp, err := scoreSvc.Health(requestContext(input), healthCaller(input), input.Params["project"], input.Query.Get("asOf"), input.Query.Get("axis"))
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{Body: resp, Status: http.StatusOK}, nil
}

func GetAxisTrend(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	resp, err := scoreSvc.Trend(requestContext(input), healthCaller(input), input.Params["project"], input.Params["axis"], input.Query.Get("asOf"))
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{Body: resp, Status: http.StatusOK}, nil
}
