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
	"net/url"
	"testing"

	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

type stubRow struct {
	N int64 `json:"n"`
}

func TestRunQueryRequiresQuery(t *testing.T) {
	fake := &fakeService{}
	useFake(t, fake)
	out, err := RunQuery(&plugin.ApiResourceInput{Query: url.Values{"projects": {"Alpha"}}})
	require.Nil(t, out)
	require.Error(t, err)
	require.Equal(t, 400, err.GetType().GetHttpCode())
	require.Zero(t, fake.queryCall)
}

func TestRunQueryReachesService(t *testing.T) {
	user := &common.User{Email: "dev@example.test"}
	resp := service.Result[stubRow]{Rows: []stubRow{{N: 1}}}
	fake := &fakeService{queryResp: resp}
	useFake(t, fake)
	query := url.Values{
		"query":    {"landing.tokens_by_model"},
		"projects": {"Alpha", "", "Beta"},
		"bucket":   {"week", "month"},
		"from":     {"2026-11-02"},
	}
	out, err := RunQuery(&plugin.ApiResourceInput{Query: query, User: user, IsCustomerAdmin: true})
	require.NoError(t, err)
	require.Equal(t, 200, out.Status)
	require.Equal(t, resp, out.Body)
	require.Equal(t, 1, fake.queryCall)
	require.Same(t, user, fake.queryCaller.User)
	require.True(t, fake.queryCaller.Admin)
	require.Equal(t, models.QueryRequest{
		Query:    models.QueryTokensByModel,
		Projects: []string{"Alpha", "Beta"},
		Params:   map[string]string{"bucket": "week", "from": "2026-11-02"},
	}, fake.gotReq)
}
