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

// scopeConfigHelper returns a helper over a database in which scope config 7 belongs to the connection storedOn, or
// does not exist when storedOn is 0.
func scopeConfigHelper(t *testing.T, storedOn uint64) (*api.DsScopeConfigApiHelper[fakeConnection, fakeScope, fakeScopeConfig], *mockdal.Dal) {
	t.Helper()
	id := new(mockdal.ColumnMeta)
	id.On("Name").Return("id")
	db := new(mockdal.Dal)
	db.On("GetColumns", mock.Anything, mock.Anything).Return([]dal.ColumnMeta{id}, nil)
	if storedOn == 0 {
		db.On("First", mock.Anything, mock.Anything).Return(errors.NotFound.New("no rows"))
		db.On("IsErrorNotFound", mock.Anything).Return(true)
	} else {
		db.On("First", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			stored := args.Get(0).(*fakeScopeConfig)
			stored.ID, stored.ConnectionId, stored.Name = 7, storedOn, "stored"
		}).Return(nil)
	}
	basicRes := implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db)
	return api.NewDsScopeConfigApiHelper[fakeConnection, fakeScope, fakeScopeConfig](
		basicRes, srvhelper.NewScopeConfigSrvHelper[fakeConnection, fakeScope, fakeScopeConfig](basicRes, nil), nil), db
}

// scopeConfigCases are requests for scope config 7, on its own connection and on others.
var scopeConfigCases = []struct {
	name         string
	connectionID string
	storedOn     uint64 // 0 means there is no such scope config
	wantStatus   int    // of the error; 0 means it succeeds
	wantMessage  string
}{
	{name: "its own connection", connectionID: "1", storedOn: 1},
	{name: "another connection's", connectionID: "1", storedOn: 2, wantStatus: http.StatusNotFound, wantMessage: "scope config not found"},
	{name: "an unknown id", connectionID: "1", wantStatus: http.StatusNotFound},
	{name: "a connection id that is not a number", connectionID: "x", storedOn: 1, wantStatus: http.StatusBadRequest},
}

func scopeConfigInput(connectionID string) *plugin.ApiResourceInput {
	return &plugin.ApiResourceInput{
		Params: map[string]string{"connectionId": connectionID, "scopeConfigId": "7"},
		Body:   map[string]interface{}{"name": "changed"},
	}
}

func assertConfigRefused(t *testing.T, err errors.Error, status int, message string) {
	t.Helper()
	if assert.NotNil(t, err) {
		assert.Equal(t, status, err.GetType().GetHttpCode())
		assert.Contains(t, err.Error(), message)
	}
}

func TestScopeConfigPatchStaysOnItsConnection(t *testing.T) {
	for _, tc := range scopeConfigCases {
		t.Run(tc.name, func(t *testing.T) {
			helper, db := scopeConfigHelper(t, tc.storedOn)
			var saved *fakeScopeConfig
			db.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				saved = args.Get(0).(*fakeScopeConfig)
			}).Return(nil)

			output, err := helper.Patch(scopeConfigInput(tc.connectionID))

			if tc.wantStatus == 0 {
				assert.Nil(t, err)
				assert.Zero(t, output.Status, "the router answers 200")
				assert.Equal(t, "changed", saved.Name)
				assert.Equal(t, uint64(1), saved.ConnectionId)
				return
			}
			assertConfigRefused(t, err, tc.wantStatus, tc.wantMessage)
			db.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
		})
	}
}

func TestScopeConfigGetStaysOnItsConnection(t *testing.T) {
	for _, tc := range scopeConfigCases {
		t.Run(tc.name, func(t *testing.T) {
			helper, _ := scopeConfigHelper(t, tc.storedOn)

			output, err := helper.GetDetail(scopeConfigInput(tc.connectionID))

			if tc.wantStatus == 0 {
				if assert.Nil(t, err) {
					assert.Equal(t, "stored", output.Body.(*fakeScopeConfig).Name)
				}
				return
			}
			assertConfigRefused(t, err, tc.wantStatus, tc.wantMessage)
		})
	}
}

func TestScopeConfigDeleteStaysOnItsConnection(t *testing.T) {
	for _, tc := range scopeConfigCases {
		if tc.wantStatus == 0 {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			helper, db := scopeConfigHelper(t, tc.storedOn)

			_, err := helper.Delete(scopeConfigInput(tc.connectionID))

			assertConfigRefused(t, err, tc.wantStatus, tc.wantMessage)
			db.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
		})
	}
}
