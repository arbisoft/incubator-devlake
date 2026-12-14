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

package api_test

import (
	"net/http"
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/helpers/srvhelper"
	implcontext "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/impls/logruslog"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type fakeConnection struct{ common.Model }

func (fakeConnection) TableName() string      { return "fake_connections" }
func (c fakeConnection) ConnectionId() uint64 { return c.ID }

type fakeScope struct {
	common.Scope `mapstructure:",squash"`
}

func (fakeScope) TableName() string        { return "fake_scopes" }
func (fakeScope) ScopeId() string          { return "" }
func (fakeScope) ScopeName() string        { return "" }
func (fakeScope) ScopeFullName() string    { return "" }
func (fakeScope) ScopeParams() interface{} { return nil }

type fakeScopeConfig struct {
	common.ScopeConfig `mapstructure:",squash"`
}

func (fakeScopeConfig) TableName() string { return "fake_scope_configs" }

func TestScopeConfigPatchStaysOnItsConnection(t *testing.T) {
	cases := []struct {
		name         string
		connectionID string
		storedOn     uint64 // 0 means there is no such scope config
		wantStatus   int    // of the error; 0 means saved
		wantMessage  string
	}{
		{name: "its own connection", connectionID: "1", storedOn: 1},
		{name: "another connection's", connectionID: "1", storedOn: 2, wantStatus: http.StatusNotFound, wantMessage: "scope config not found"},
		{name: "an unknown id", connectionID: "1", wantStatus: http.StatusNotFound},
		{name: "a connection id that is not a number", connectionID: "x", storedOn: 1, wantStatus: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := new(mockdal.ColumnMeta)
			id.On("Name").Return("id")
			db := new(mockdal.Dal)
			db.On("GetColumns", mock.Anything, mock.Anything).Return([]dal.ColumnMeta{id}, nil)
			if tc.storedOn == 0 {
				db.On("First", mock.Anything, mock.Anything).Return(errors.NotFound.New("no rows"))
				db.On("IsErrorNotFound", mock.Anything).Return(true)
			} else {
				db.On("First", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					stored := args.Get(0).(*fakeScopeConfig)
					stored.ID, stored.ConnectionId, stored.Name = 7, tc.storedOn, "stored"
				}).Return(nil)
			}
			var saved *fakeScopeConfig
			db.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				saved = args.Get(0).(*fakeScopeConfig)
			}).Return(nil)
			basicRes := implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db)
			helper := api.NewDsScopeConfigApiHelper[fakeConnection, fakeScope, fakeScopeConfig](
				basicRes, srvhelper.NewScopeConfigSrvHelper[fakeConnection, fakeScope, fakeScopeConfig](basicRes, nil), nil)

			output, err := helper.Patch(&plugin.ApiResourceInput{
				Params: map[string]string{"connectionId": tc.connectionID, "scopeConfigId": "7"},
				Body:   map[string]interface{}{"name": "changed"},
			})

			if tc.wantStatus == 0 {
				assert.Nil(t, err)
				assert.Zero(t, output.Status, "the router answers 200")
				assert.Equal(t, "changed", saved.Name)
				assert.Equal(t, uint64(1), saved.ConnectionId)
				return
			}
			if assert.NotNil(t, err) {
				assert.Equal(t, tc.wantStatus, err.GetType().GetHttpCode())
				assert.Contains(t, err.Error(), tc.wantMessage)
			}
			db.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
		})
	}
}
