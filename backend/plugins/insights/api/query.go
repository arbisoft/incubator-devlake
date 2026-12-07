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
	helperapi "github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/plugins/insights/models"
)

func RunQuery(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	if input.Body == nil {
		return nil, errors.BadInput.New("a request body is required")
	}
	req := models.QueryRequest{}
	if err := helperapi.Decode(input.Body, &req, nil); err != nil {
		return nil, errors.BadInput.New("the request body is not a valid query request")
	}
	if req.Query == "" {
		return nil, errors.BadInput.New("query is required")
	}
	resp, err := svc.RunQuery(context.Background(), input.User, req)
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{Body: resp, Status: http.StatusOK}, nil
}
