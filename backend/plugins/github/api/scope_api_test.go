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
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/plugin"
	implcontext "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/impls/logruslog"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
	mockplugin "github.com/apache/incubator-devlake/mocks/core/plugin"
	"github.com/apache/incubator-devlake/plugins/github/models"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// countingServer answers every request with an empty repository and counts the requests.
func countingServer(t *testing.T, hits *int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"html_url":"https://github.com/a/b","clone_url":"https://github.com/a/b.git"}`))
	}))
	t.Cleanup(server.Close)
	return server
}

// TestPutScopesIgnoresAConnectionAddressInTheBody checks that the stored token is only ever sent to the stored host.
func TestPutScopesIgnoresAConnectionAddressInTheBody(t *testing.T) {
	var storedHits, sentHits int32
	stored, sent := countingServer(t, &storedHits), countingServer(t, &sentHits)

	id := new(mockdal.ColumnMeta)
	id.On("Name").Return("id")
	db := new(mockdal.Dal)
	db.On("GetColumns", mock.Anything, mock.Anything).Return([]dal.ColumnMeta{id}, nil)
	db.On("First", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		if connection, ok := args.Get(0).(*models.GithubConnection); ok {
			connection.GithubConn = newGithubTokenTestConn(stored.URL+"/", "stored-token")
		}
	}).Return(nil)
	db.On("CreateOrUpdate", mock.Anything, mock.Anything).Return(nil)
	meta := new(mockplugin.PluginMeta)
	meta.On("Name").Return("github")

	previousBasicRes, previousHelper, previousValidator := basicRes, dsHelper, vld
	t.Cleanup(func() { basicRes, dsHelper, vld = previousBasicRes, previousHelper, previousValidator })
	Init(implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db), meta)

	_, err := PutScopes(&plugin.ApiResourceInput{
		Params: map[string]string{"plugin": "github", "connectionId": "1"},
		Body: map[string]interface{}{
			"endpoint": sent.URL + "/",
			"data": []interface{}{
				map[string]interface{}{"githubId": 1, "name": "b", "fullName": "a/b"},
			},
		},
	})

	assert.Nil(t, err)
	assert.Equal(t, int32(0), atomic.LoadInt32(&sentHits), "the body's endpoint must not be called")
	assert.Equal(t, int32(1), atomic.LoadInt32(&storedHits))
}
