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

package plugin

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/plugin"
	implcontext "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/impls/logruslog"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
	"github.com/apache/incubator-devlake/server/services/remote/models"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// scopeConfigAPI returns a plugin API with a fake scope config type, reading and writing through db.
func scopeConfigAPI(t *testing.T, db *mockdal.Dal) *pluginAPI {
	t.Helper()
	configType, err := models.LoadTableModel("_tool_fake_scope_configs", map[string]any{"properties": map[string]any{}}, models.ScopeConfigModel{})
	require.Nil(t, err)
	previous := basicRes
	basicRes = implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db)
	t.Cleanup(func() { basicRes = previous })
	return &pluginAPI{scopeConfigType: configType}
}

func TestListScopeConfigsOfOneConnection(t *testing.T) {
	db := new(mockdal.Dal)
	var clauses []dal.Clause
	db.On("All", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		clauses = args.Get(1).([]dal.Clause)
	}).Return(nil)
	pa := scopeConfigAPI(t, db)

	_, err := pa.ListScopeConfigs(&plugin.ApiResourceInput{Params: map[string]string{"connectionId": "3"}})

	require.Nil(t, err)
	assert.Contains(t, clauses, dal.Where("connection_id = ?", uint64(3)))
}

func TestListScopeConfigsNeedsAConnection(t *testing.T) {
	for _, id := range []string{"", "0", "x"} {
		t.Run(id, func(t *testing.T) {
			db := new(mockdal.Dal)
			pa := scopeConfigAPI(t, db)

			_, err := pa.ListScopeConfigs(&plugin.ApiResourceInput{Params: map[string]string{"connectionId": id}})

			if assert.NotNil(t, err) {
				assert.Equal(t, http.StatusBadRequest, err.GetType().GetHttpCode())
			}
			db.AssertNotCalled(t, "All", mock.Anything, mock.Anything)
		})
	}
}

func TestPatchScopeConfigKeepsItsID(t *testing.T) {
	db := new(mockdal.Dal)
	db.On("First", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		reflect.ValueOf(args.Get(0)).Elem().FieldByName("ID").SetUint(7)
	}).Return(nil)
	var saved any
	db.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { saved = args.Get(0) }).Return(nil)
	pa := scopeConfigAPI(t, db)

	_, err := pa.PatchScopeConfig(&plugin.ApiResourceInput{
		Params: map[string]string{"connectionId": "1", "id": "7"},
		Body:   map[string]interface{}{"name": "changed", "Model": map[string]interface{}{"id": 9}},
	})

	require.Nil(t, err)
	require.NotNil(t, saved)
	assert.Equal(t, uint64(7), reflect.ValueOf(saved).Elem().FieldByName("ID").Uint())
}

func TestScopeConfigStaysOnTheConnectionInTheURL(t *testing.T) {
	for _, key := range []string{"connectionId", "ConnectionId", "CONNECTIONID"} {
		for _, method := range []string{http.MethodPost, http.MethodPatch} {
			t.Run(method+" "+key, func(t *testing.T) {
				db := new(mockdal.Dal)
				var saved any
				save := func(args mock.Arguments) { saved = args.Get(0) }
				db.On("First", mock.Anything, mock.Anything).Return(nil)
				db.On("Create", mock.Anything, mock.Anything).Run(save).Return(nil)
				db.On("Update", mock.Anything, mock.Anything).Run(save).Return(nil)
				pa := scopeConfigAPI(t, db)
				handler := pa.PostScopeConfigs
				if method == http.MethodPatch {
					handler = pa.PatchScopeConfig
				}

				_, err := handler(&plugin.ApiResourceInput{
					Params: map[string]string{"connectionId": "1", "id": "7"},
					Body:   map[string]interface{}{"name": "n", key: 5},
				})

				require.Nil(t, err)
				require.NotNil(t, saved)
				// the model has the connection twice: its own field and that of the embedded common.ScopeConfig
				model := reflect.ValueOf(saved).Elem()
				assert.Equal(t, uint64(1), model.FieldByName("ConnectionId").Uint())
				assert.Equal(t, uint64(1), model.FieldByName("ScopeConfig").FieldByName("ConnectionId").Uint())
			})
		}
	}
}
