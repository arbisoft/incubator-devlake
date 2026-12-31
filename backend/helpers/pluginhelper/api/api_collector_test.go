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
	"bytes"
	"database/sql/driver"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/unithelper"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
	mockplugin "github.com/apache/incubator-devlake/mocks/core/plugin"
	mockapi "github.com/apache/incubator-devlake/mocks/helpers/pluginhelper/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type TestOpts struct{}

func (t TestOpts) GetParams() any {
	return struct {
		Name string
	}{Name: "testparams"}
}

func TestFetchPageUndetermined(t *testing.T) {
	mockDal := new(mockdal.Dal)
	mockDal.On("AutoMigrate", mock.Anything, mock.Anything).Return(nil).Once()
	mockDal.On("Delete", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	mockDal.On("Create", mock.Anything, mock.Anything).Return(nil).Once()

	mockCtx := unithelper.DummySubTaskContext(mockDal)

	mockInput := new(mockapi.Iterator)
	mockInput.On("HasNext").Return(true).Once()
	mockInput.On("HasNext").Return(false).Twice()
	mockInput.On("Fetch").Return(nil, nil).Once()
	mockInput.On("Close").Return(nil)

	// simulate fetching all pages of jira changelogs for 1 issue id with 1 concurrency,
	// assuming api doesn't return total number of pages.
	// then, we are expecting 2 calls for DoGetAsync and NextTick each, otherwise, deadlock happens
	getAsyncCounter := 0
	mockApi := new(mockapi.RateLimitedApiClient)
	mockApi.On("DoGetAsync", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		// fake records for first page, no records for second page
		body := "[1,2,3]"
		if getAsyncCounter > 0 {
			body = "[]"
		}
		getAsyncCounter += 1
		res := &http.Response{
			Request: &http.Request{
				URL: &url.URL{},
			},
			Body: io.NopCloser(bytes.NewBufferString(body)),
		}
		handler := args.Get(3).(plugin.ApiAsyncCallback)
		handler(res)
	}).Twice()
	mockApi.On("NextTick", mock.Anything).Run(func(args mock.Arguments) {
		handler := args.Get(0).(func() errors.Error)
		assert.Nil(t, handler())
	}).Twice()
	mockApi.On("HasError").Return(false)
	mockApi.On("WaitAsync").Return(nil)
	mockApi.On("GetAfterFunction", mock.Anything).Return(nil)
	mockApi.On("SetAfterFunction", mock.Anything).Return()
	mockApi.On("SetSyncPolicy", mock.Anything).Return()
	mockApi.On("Release").Return()

	collector, err := NewApiCollector(ApiCollectorArgs{
		RawDataSubTaskArgs: RawDataSubTaskArgs{
			Ctx:     mockCtx,
			Table:   "whatever rawtable",
			Options: &TestOpts{},
		},
		ApiClient:      mockApi,
		Input:          mockInput,
		UrlTemplate:    "whatever url",
		Concurrency:    1,
		PageSize:       3,
		ResponseParser: GetRawMessageArrayFromResponse,
	})

	assert.Nil(t, err)
	assert.Nil(t, collector.Execute())

	mockDal.AssertExpectations(t)
}

func TestFetchPagesSequentiallySubmitsFirstPageDirectly(t *testing.T) {
	mockDal := new(mockdal.Dal)
	mockDal.On("AutoMigrate", mock.Anything, mock.Anything).Return(nil)
	mockDal.On("Delete", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockDal.On("Create", mock.Anything, mock.Anything).Return(nil)
	mockInput := new(mockapi.Iterator)
	mockInput.On("HasNext").Return(true).Twice()
	mockInput.On("HasNext").Return(false)
	var calls []string
	mockInput.On("Fetch").Run(func(mock.Arguments) { calls = append(calls, "read") }).Return(nil, nil)
	mockInput.On("Close").Return(nil)

	bodies := []string{"[1,2]", "[3]", "[4]"}
	mockApi := new(mockapi.RateLimitedApiClient)
	mockApi.On("DoGetAsync", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		calls = append(calls, "request")
		body := bodies[0]
		bodies = bodies[1:]
		handler := args.Get(3).(plugin.ApiAsyncCallback)
		assert.Nil(t, handler(&http.Response{Request: &http.Request{URL: &url.URL{}}, Body: io.NopCloser(bytes.NewBufferString(body))}))
	})
	mockApi.On("NextTick", mock.Anything).Run(func(args mock.Arguments) {
		calls = append(calls, "nextTick")
		assert.Nil(t, args.Get(0).(func() errors.Error)())
	})
	mockApi.On("HasError").Return(false)
	mockApi.On("WaitAsync").Return(nil)
	mockApi.On("SetAfterFunction", mock.Anything).Return()

	collector, err := NewApiCollector(ApiCollectorArgs{
		RawDataSubTaskArgs: RawDataSubTaskArgs{Ctx: unithelper.DummySubTaskContext(mockDal), Table: "whatever rawtable", Options: &TestOpts{}},
		ApiClient:          mockApi,
		Input:              mockInput,
		UrlTemplate:        "whatever url",
		PageSize:           2,
		GetNextPageCustomData: func(*RequestData, *http.Response) (interface{}, errors.Error) {
			return "next", nil
		},
		ResponseParser: GetRawMessageArrayFromResponse,
	})
	assert.Nil(t, err)
	assert.Nil(t, collector.Execute())
	// inputs are read before the first request, and only page 2 of the first input goes through NextTick
	assert.Equal(t, []string{"read", "read", "request", "nextTick", "request", "request"}, calls)
}

// droppedInput returns a cursor iterator that reads the given number of rows before the database drops it
func droppedInput(t *testing.T, mockDal *mockdal.Dal, rowsRead int) Iterator {
	mockRows := new(mockdal.Rows)
	if rowsRead > 0 {
		mockRows.On("Next").Return(true).Times(rowsRead)
	}
	mockRows.On("Next").Return(false)
	mockRows.On("Err").Return(driver.ErrBadConn)
	mockRows.On("Close").Return(nil)
	mockDal.On("Fetch", mock.Anything, mock.Anything).Return(nil)
	iterator, err := NewDalCursorIterator(mockDal, mockRows, reflect.TypeOf(struct{ Id int }{}))
	assert.Nil(t, err)
	return iterator
}

func TestExecuteFailsWhenInputCursorIsDropped(t *testing.T) {
	sequential := func(*RequestData, *http.Response) (interface{}, errors.Error) { return nil, ErrFinishCollect }
	cases := []struct {
		name     string
		rowsRead int
		nextPage func(*RequestData, *http.Response) (interface{}, errors.Error)
	}{
		{name: "one request per input, first row", rowsRead: 0},
		{name: "one request per input, partway", rowsRead: 2},
		{name: "sequential pages, first row", rowsRead: 0, nextPage: sequential},
		{name: "sequential pages, partway", rowsRead: 2, nextPage: sequential},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockDal := new(mockdal.Dal)
			mockDal.On("AutoMigrate", mock.Anything, mock.Anything).Return(nil)
			mockDal.On("Delete", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			mockApi := new(mockapi.RateLimitedApiClient)
			mockApi.On("DoGetAsync", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return()
			mockApi.On("HasError").Return(false)
			mockApi.On("WaitAsync").Return(nil)
			mockApi.On("SetAfterFunction", mock.Anything).Return()

			args := ApiCollectorArgs{
				RawDataSubTaskArgs:    RawDataSubTaskArgs{Ctx: unithelper.DummySubTaskContext(mockDal), Table: "whatever rawtable", Options: &TestOpts{}},
				ApiClient:             mockApi,
				Input:                 droppedInput(t, mockDal, tc.rowsRead),
				UrlTemplate:           "whatever url",
				GetNextPageCustomData: tc.nextPage,
				ResponseParser:        GetRawMessageArrayFromResponse,
			}
			if tc.nextPage != nil {
				args.PageSize = 2
			}
			collector, err := NewApiCollector(args)
			assert.Nil(t, err)
			assert.ErrorIs(t, collector.Execute(), driver.ErrBadConn)
		})
	}
}

func TestExecuteFlushesRawDataUnlessPreserved(t *testing.T) {
	cases := []struct {
		name        string
		incremental bool
		fullSync    bool
		preserve    bool
		wantDelete  bool
	}{
		{name: "full collection flushes", wantDelete: true},
		{name: "incremental keeps", incremental: true},
		{name: "full sync overrides incremental", incremental: true, fullSync: true, wantDelete: true},
		{name: "preserved on full collection", preserve: true},
		{name: "preserved on full sync", incremental: true, fullSync: true, preserve: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockDal := new(mockdal.Dal)
			mockDal.On("AutoMigrate", mock.Anything, mock.Anything).Return(nil).Once()
			if tc.wantDelete {
				mockDal.On("Delete", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
			}

			mockCtx := new(mockplugin.SubTaskContext)
			mockCtx.On("GetDal").Return(mockDal)
			mockCtx.On("GetLogger").Return(unithelper.DummyLogger())
			mockCtx.On("SetProgress", mock.Anything, mock.Anything)
			mockCtx.On("GetName").Return("test")
			policy := &models.SyncPolicy{}
			policy.FullSync = tc.fullSync
			mockTaskCtx := new(mockplugin.TaskContext)
			mockTaskCtx.On("SyncPolicy").Return(policy)
			mockCtx.On("TaskContext").Return(mockTaskCtx)

			mockInput := new(mockapi.Iterator)
			mockInput.On("HasNext").Return(false)
			mockInput.On("Close").Return(nil)

			mockApi := new(mockapi.RateLimitedApiClient)
			mockApi.On("HasError").Return(false)
			mockApi.On("WaitAsync").Return(nil)
			mockApi.On("SetAfterFunction", mock.Anything).Return()

			collector, err := NewApiCollector(ApiCollectorArgs{
				RawDataSubTaskArgs: RawDataSubTaskArgs{
					Ctx:     mockCtx,
					Table:   "whatever rawtable",
					Options: &TestOpts{},
				},
				ApiClient:       mockApi,
				Input:           mockInput,
				UrlTemplate:     "whatever url",
				Incremental:     tc.incremental,
				PreserveRawData: tc.preserve,
				ResponseParser:  GetRawMessageArrayFromResponse,
			})
			assert.Nil(t, err)
			assert.Nil(t, collector.Execute())
			mockDal.AssertExpectations(t)
			if !tc.wantDelete {
				mockDal.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
}
