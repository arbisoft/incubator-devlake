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

package tasks

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/helpers/unithelper"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
	mockplugin "github.com/apache/incubator-devlake/mocks/core/plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func asanaListPage(t *testing.T, body string) *http.Response {
	req, err := http.NewRequest(http.MethodGet, "https://app.asana.com/api/1.0/tasks/1/stories", nil)
	assert.Nil(t, err)
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

func TestSetAsanaPageQuery(t *testing.T) {
	first := url.Values{}
	setAsanaPageQuery(first, &api.RequestData{Pager: &api.Pager{Page: 1, Size: asanaPageSize}})
	assert.Equal(t, "100", first.Get("limit"))
	assert.False(t, first.Has("offset"))

	next := url.Values{}
	setAsanaPageQuery(next, &api.RequestData{Pager: &api.Pager{Page: 2, Size: asanaPageSize}, CustomData: "eyJ0eXAiOJiKV1iQLCJhbGciOiJIUzI1NiJ9"})
	assert.Equal(t, "100", next.Get("limit"))
	assert.Equal(t, "eyJ0eXAiOJiKV1iQLCJhbGciOiJIUzI1NiJ9", next.Get("offset"))
}

func TestGetNextAsanaPageOffset(t *testing.T) {
	offset, err := getNextAsanaPageOffset(nil, asanaListPage(t, `{
		"data": [{"gid": "1"}],
		"next_page": {"offset": "eyJ0eXAiOJiKV1iQLCJhbGciOiJIUzI1NiJ9", "path": "/tasks/1/stories?limit=100&offset=eyJ0eXAiOJiKV1iQLCJhbGciOiJIUzI1NiJ9", "uri": "https://app.asana.com/api/1.0/tasks/1/stories?limit=100&offset=eyJ0eXAiOJiKV1iQLCJhbGciOiJIUzI1NiJ9"}
	}`))
	assert.Nil(t, err)
	assert.Equal(t, "eyJ0eXAiOJiKV1iQLCJhbGciOiJIUzI1NiJ9", offset)

	// A full last page has "next_page": null. Going on without an offset
	// would request page 1 again, so the collection must end here.
	_, err = getNextAsanaPageOffset(nil, asanaListPage(t, `{"data": [{"gid": "1"}], "next_page": null}`))
	assert.ErrorIs(t, err, api.ErrFinishCollect)
}

func TestCollectSectionPagesThroughAllSections(t *testing.T) {
	const total = 250
	var limits []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limits = append(limits, r.URL.Query().Get("limit"))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		count, nextPage := total-offset, "null"
		if count > asanaPageSize {
			count = asanaPageSize
			nextPage = fmt.Sprintf(`{"offset": "%d"}`, offset+count)
		}
		sections := strings.TrimSuffix(strings.Repeat(`{"gid": "1"},`, count), ",")
		fmt.Fprintf(w, `{"data": [%s], "next_page": %s}`, sections, nextPage)
	}))
	defer server.Close()

	rows := 0
	mockDal := new(mockdal.Dal)
	mockDal.On("AutoMigrate", mock.Anything, mock.Anything).Return(nil)
	mockDal.On("Delete", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockDal.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		rows += len(args.Get(0).([]*api.RawData))
	}).Return(nil)

	taskCtx := new(mockplugin.TaskContext)
	taskCtx.On("GetConfig", mock.Anything).Return("")
	taskCtx.On("GetContext").Return(context.Background())
	taskCtx.On("GetLogger").Return(unithelper.DummyLogger())
	client := &api.ApiClient{}
	client.Setup(server.URL, nil, 10*time.Second)
	asyncClient, err := api.CreateAsyncApiClient(taskCtx, client, nil)
	assert.Nil(t, err)

	subTaskCtx := unithelper.DummySubTaskContext(mockDal)
	subTaskCtx.On("GetData").Return(&AsanaTaskData{
		Options:   &AsanaOptions{ConnectionId: 1, ProjectId: "1"},
		ApiClient: asyncClient,
	})
	assert.Nil(t, CollectSection(subTaskCtx))
	assert.Equal(t, total, rows)
	assert.Equal(t, []string{"100", "100", "100"}, limits)
}
