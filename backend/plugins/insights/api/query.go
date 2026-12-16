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
	"context"
	"net/http"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
)

func requestContext(input *plugin.ApiResourceInput) context.Context {
	if input.Request != nil {
		return input.Request.Context()
	}
	return context.Background()
}

func RunQuery(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	req := models.QueryRequest{
		Query:    models.QueryID(input.Query.Get("query")),
		Projects: make([]string, 0),
		Params:   make(map[string]string),
	}
	if req.Query == "" {
		return nil, errors.BadInput.New("query is required")
	}
	for key, values := range input.Query {
		switch key {
		case "query":
		case "projects":
			for _, name := range values {
				if name != "" {
					req.Projects = append(req.Projects, name)
				}
			}
		default:
			if len(values) > 0 {
				req.Params[key] = values[0]
			}
		}
	}
	caller := service.Caller{User: input.User, Admin: input.IsCustomerAdmin}
	resp, err := svc.RunQuery(requestContext(input), caller, req)
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{Body: resp, Status: http.StatusOK}, nil
}
