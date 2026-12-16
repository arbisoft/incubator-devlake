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
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/helpers/srvhelper"
	implcontext "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/impls/logruslog"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
	remoteModels "github.com/apache/incubator-devlake/server/services/remote/models"
	"github.com/go-playground/validator/v10"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

const foreignScopeConfig = "The scope config does not belong to this connection."

// scopeConfigOwners gives the connection of each scope config there is. Id 7 is connection 1's, id 8 connection 2's.
var scopeConfigOwners = map[uint64]uint64{7: 1, 8: 2}

// scopeConfigTestCases are the values of scopeConfigId that a save on connection 1 meets.
var scopeConfigTestCases = []struct {
	name    string
	body    map[string]interface{}
	refused string // part of the 400 message; empty means saved
	wantID  uint64
}{
	{name: "its own connection's", body: map[string]interface{}{"scopeConfigId": float64(7)}, wantID: 7},
	{name: "a string", body: map[string]interface{}{"scopeConfigId": "7"}, wantID: 7},
	{name: "a string with a leading zero is read as decimal", body: map[string]interface{}{"scopeConfigId": "007"}, wantID: 7},
	{name: "zero", body: map[string]interface{}{"scopeConfigId": float64(0)}},
	{name: "missing", body: map[string]interface{}{}},
	{name: "another connection's", body: map[string]interface{}{"scopeConfigId": float64(8)}, refused: foreignScopeConfig},
	{name: "another spelling", body: map[string]interface{}{"ScopeConfigID": float64(8)}, refused: foreignScopeConfig},
	{name: "an unknown id", body: map[string]interface{}{"scopeConfigId": float64(99)}, refused: foreignScopeConfig},
	{name: "a negative number", body: map[string]interface{}{"scopeConfigId": float64(-1)}, refused: "invalid data row"},
	{name: "a fraction", body: map[string]interface{}{"scopeConfigId": 7.5}, refused: "invalid data row"},
	{name: "a boolean", body: map[string]interface{}{"scopeConfigId": true}, refused: "invalid data row"},
}

func copyBody(body map[string]interface{}) map[string]interface{} {
	copied := map[string]interface{}{}
	for key, value := range body {
		copied[key] = value
	}
	return copied
}

// storedScope is a scope of connection 1 that uses the given scope config.
func storedScope(scopeConfigID uint64) *fakeScope {
	scope := &fakeScope{}
	scope.ConnectionId, scope.ScopeConfigId = 1, scopeConfigID
	return scope
}

// scopeDB is a database that holds the scope configs of scopeConfigOwners and the scope stored, which may be nil, and
// records the scopes saved.
func scopeDB(saved *[]fakeScope, stored *fakeScope) *mockdal.Dal {
	var columns []dal.ColumnMeta
	for _, name := range []string{"connection_id", "scope_id"} {
		column := new(mockdal.ColumnMeta)
		column.On("Name").Return(name)
		columns = append(columns, column)
	}
	db := new(mockdal.Dal)
	db.On("GetColumns", mock.Anything, mock.Anything).Return(columns, nil)
	db.On("IsErrorNotFound", mock.Anything).Return(true)
	db.On("First", mock.AnythingOfType("*api_test.fakeScopeConfig"), mock.Anything).Return(func(dst interface{}, clauses ...dal.Clause) errors.Error {
		id := clauses[0].Data.(dal.DalClause).Params[0].(uint64)
		owner, ok := scopeConfigOwners[id]
		if !ok {
			return errors.NotFound.New("no rows")
		}
		config := dst.(*fakeScopeConfig)
		config.ID, config.ConnectionId = id, owner
		return nil
	})
	db.On("First", mock.AnythingOfType("*api_test.fakeScope"), mock.Anything).Return(func(dst interface{}, _ ...dal.Clause) errors.Error {
		if stored == nil {
			return errors.NotFound.New("no rows")
		}
		*dst.(*fakeScope) = *stored
		return nil
	})
	db.On("IsDuplicationError", mock.Anything).Return(false)
	save := func(args mock.Arguments) { *saved = append(*saved, *args.Get(0).(*fakeScope)) }
	db.On("CreateOrUpdate", mock.Anything, mock.Anything).Run(save).Return(nil)
	db.On("Update", mock.Anything, mock.Anything).Run(save).Return(nil)
	return db
}

func scopeHelperOver[SC plugin.ToolLayerScopeConfig](db dal.Dal) *api.DsScopeApiHelper[fakeConnection, fakeScope, SC] {
	basicRes := implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db)
	return api.NewDsScopeApiHelper[fakeConnection, fakeScope, SC](
		basicRes, srvhelper.NewScopeSrvHelper[fakeConnection, fakeScope, SC](basicRes, "fake", nil), nil)
}

func assertRefused(t *testing.T, err errors.Error, message string) {
	t.Helper()
	if assert.NotNil(t, err) {
		assert.Equal(t, http.StatusBadRequest, err.GetType().GetHttpCode())
		assert.Contains(t, err.Error(), message)
	}
}

func TestPutScopesKeepsAScopeOnItsConnectionsConfigs(t *testing.T) {
	for _, tc := range scopeConfigTestCases {
		t.Run(tc.name, func(t *testing.T) {
			var saved []fakeScope
			helper := scopeHelperOver[fakeScopeConfig](scopeDB(&saved, storedScope(0)))

			_, err := helper.PutMultiple(&plugin.ApiResourceInput{
				Params: map[string]string{"connectionId": "1"},
				Body:   map[string]interface{}{"data": []interface{}{copyBody(tc.body)}},
			})

			if tc.refused != "" {
				assertRefused(t, err, tc.refused)
				assert.Empty(t, saved)
				return
			}
			assert.Nil(t, err)
			if assert.Len(t, saved, 1) {
				assert.Equal(t, tc.wantID, saved[0].ScopeConfigId)
			}
		})
	}
}

func TestPutScopesSavesNothingWhenOneRowIsRefused(t *testing.T) {
	var saved []fakeScope
	helper := scopeHelperOver[fakeScopeConfig](scopeDB(&saved, storedScope(0)))

	_, err := helper.PutMultiple(&plugin.ApiResourceInput{
		Params: map[string]string{"connectionId": "1"},
		Body: map[string]interface{}{"data": []interface{}{
			map[string]interface{}{"scopeConfigId": float64(7)},
			map[string]interface{}{"scopeConfigId": float64(8)},
		}},
	})

	assertRefused(t, err, foreignScopeConfig)
	assert.Empty(t, saved)
}

func TestPatchScopeKeepsAScopeOnItsConnectionsConfigs(t *testing.T) {
	for _, tc := range scopeConfigTestCases {
		t.Run(tc.name, func(t *testing.T) {
			var saved []fakeScope
			db := scopeDB(&saved, storedScope(0))
			helper := scopeHelperOver[fakeScopeConfig](db)

			_, err := helper.Patch(&plugin.ApiResourceInput{
				Params: map[string]string{"connectionId": "1", "scopeId": "s"},
				Body:   copyBody(tc.body),
			})

			if tc.refused != "" {
				assertRefused(t, err, tc.refused)
				assert.Empty(t, saved)
				return
			}
			assert.Nil(t, err)
			if assert.Len(t, saved, 1) {
				assert.Equal(t, tc.wantID, saved[0].ScopeConfigId)
			}
			if tc.wantID == 0 {
				db.AssertNotCalled(t, "First", mock.AnythingOfType("*api_test.fakeScopeConfig"), mock.Anything)
			}
		})
	}
}

func TestPatchScopeOfAPluginWithoutScopeConfigs(t *testing.T) {
	var saved []fakeScope
	helper := scopeHelperOver[srvhelper.NoScopeConfig](scopeDB(&saved, storedScope(0)))

	_, err := helper.Patch(&plugin.ApiResourceInput{
		Params: map[string]string{"connectionId": "1", "scopeId": "s"},
		Body:   map[string]interface{}{"scopeConfigId": float64(7)},
	})

	assertRefused(t, err, foreignScopeConfig)
	assert.Empty(t, saved)
}

// remoteScopeDB holds the data of a remote plugin's helper, with the types such a plugin builds at run time.
type remoteScopeDB struct {
	api.ScopeDatabaseHelper[remoteModels.RemoteConnection, remoteModels.DynamicScopeModel, remoteModels.RemoteScopeConfig]
	scope  *remoteModels.DynamicScopeModel
	config func(id uint64) (*remoteModels.RemoteScopeConfig, errors.Error)
	saved  int
}

func (*remoteScopeDB) VerifyConnection(uint64) errors.Error { return nil }

func (db *remoteScopeDB) GetScopeConfig(id uint64) (*remoteModels.RemoteScopeConfig, errors.Error) {
	return db.config(id)
}

func (db *remoteScopeDB) GetScope(uint64, string) (*remoteModels.DynamicScopeModel, errors.Error) {
	if db.scope == nil {
		return nil, errors.NotFound.New("no rows")
	}
	return db.scope, nil
}

func (db *remoteScopeDB) SaveScope([]*remoteModels.DynamicScopeModel) errors.Error {
	db.saved++
	return nil
}

func (db *remoteScopeDB) UpdateScope(*remoteModels.DynamicScopeModel) errors.Error {
	db.saved++
	return nil
}

func remoteHelper(t *testing.T) (*api.GenericScopeApiHelper[remoteModels.RemoteConnection, remoteModels.DynamicScopeModel, remoteModels.RemoteScopeConfig], *remoteScopeDB, func(scopeConfigID uint64) *remoteModels.DynamicScopeModel) {
	t.Helper()
	noExtraFields := map[string]any{"properties": map[string]any{}}
	scopeType, err := remoteModels.LoadTableModel("_tool_fake_scopes", noExtraFields, remoteModels.ScopeModel{})
	assert.Nil(t, err)
	configType, err := remoteModels.LoadTableModel("_tool_fake_scope_configs", noExtraFields, remoteModels.ScopeConfigModel{})
	assert.Nil(t, err)
	newScope := func(scopeConfigID uint64) *remoteModels.DynamicScopeModel {
		scope := remoteModels.NewDynamicScopeModel(scopeType)
		assert.Nil(t, remoteModels.MapTo(map[string]any{"id": "s", "name": "scope", "connectionId": 1, "scopeConfigId": scopeConfigID}, scope))
		return scope
	}
	store := &remoteScopeDB{config: func(id uint64) (*remoteModels.RemoteScopeConfig, errors.Error) {
		owner, ok := scopeConfigOwners[id]
		if !ok {
			return nil, errors.NotFound.New("no rows")
		}
		config := configType.New()
		assert.Nil(t, config.From(map[string]any{"connectionId": owner}))
		var loaded remoteModels.RemoteScopeConfig = config.Unwrap()
		return &loaded, nil
	}}
	db := new(mockdal.Dal)
	db.On("IsErrorNotFound", mock.Anything).Return(true)
	helper := api.NewGenericScopeHelper[remoteModels.RemoteConnection, remoteModels.DynamicScopeModel, remoteModels.RemoteScopeConfig](
		implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db),
		validator.New(),
		&api.ConnectionApiHelper{},
		store,
		&api.ReflectionParameters{ScopeIdFieldName: "Id", ScopeIdColumnName: "id", RawScopeParamName: "ScopeId"},
		&api.ScopeHelperOptions{IsRemote: true},
	)
	return helper, store, newScope
}

var remoteScopeConfigTestCases = []struct {
	name    string
	id      uint64
	refused bool
}{
	{name: "its own connection's", id: 7},
	{name: "none", id: 0},
	{name: "another connection's", id: 8, refused: true},
	{name: "an unknown id", id: 99, refused: true},
}

func TestGenericPutScopesKeepsAScopeOnItsConnectionsConfigs(t *testing.T) {
	for _, tc := range remoteScopeConfigTestCases {
		t.Run(tc.name, func(t *testing.T) {
			helper, store, newScope := remoteHelper(t)

			_, err := helper.PutScopes(
				&plugin.ApiResourceInput{Params: map[string]string{"connectionId": "1"}},
				[]*remoteModels.DynamicScopeModel{newScope(0), newScope(tc.id)},
			)

			if tc.refused {
				assertRefused(t, err, foreignScopeConfig)
				assert.Zero(t, store.saved)
				return
			}
			assert.Nil(t, err)
			assert.Equal(t, 1, store.saved)
		})
	}
}

func TestGenericUpdateScopeKeepsAScopeOnItsConnectionsConfigs(t *testing.T) {
	update := func(t *testing.T, stored uint64, body map[string]interface{}) (errors.Error, int) {
		helper, store, newScope := remoteHelper(t)
		store.scope = newScope(stored)
		_, err := helper.UpdateScope(&plugin.ApiResourceInput{
			Params: map[string]string{"connectionId": "1", "scopeId": "s"},
			Body:   body,
		})
		return err, store.saved
	}
	for _, tc := range remoteScopeConfigTestCases {
		t.Run(tc.name, func(t *testing.T) {
			err, saved := update(t, 0, map[string]interface{}{"scopeConfigId": float64(tc.id)})

			if tc.refused {
				assertRefused(t, err, foreignScopeConfig)
				assert.Zero(t, saved)
				return
			}
			assert.Nil(t, err)
			assert.Equal(t, 1, saved)
		})
	}
	t.Run("a change that leaves the scope config alone is not checked", func(t *testing.T) {
		err, saved := update(t, 8, map[string]interface{}{"name": "renamed"})

		assert.Nil(t, err)
		assert.Equal(t, 1, saved)
	})
}

// keptConfigSave sends a scope config for a scope of connection 1, whose stored copy has the config stored, or does not
// exist when stored is nil. It returns the error and the configs of the scopes saved.
type keptConfigSave struct {
	name  string
	isNew bool // the helper saves scopes that don't exist yet
	run   func(t *testing.T, stored *uint64, sent uint64) (errors.Error, []uint64)
}

var keptConfigSaves = []keptConfigSave{
	{name: "Patch", run: func(t *testing.T, stored *uint64, sent uint64) (errors.Error, []uint64) {
		return dsSave(t, stored, sent, false)
	}},
	{name: "PutMultiple", isNew: true, run: func(t *testing.T, stored *uint64, sent uint64) (errors.Error, []uint64) {
		return dsSave(t, stored, sent, true)
	}},
	{name: "UpdateScope", run: func(t *testing.T, stored *uint64, sent uint64) (errors.Error, []uint64) {
		return genericSave(t, stored, sent, false)
	}},
	{name: "PutScopes", isNew: true, run: func(t *testing.T, stored *uint64, sent uint64) (errors.Error, []uint64) {
		return genericSave(t, stored, sent, true)
	}},
}

func dsSave(t *testing.T, stored *uint64, sent uint64, put bool) (errors.Error, []uint64) {
	t.Helper()
	var scope *fakeScope
	if stored != nil {
		scope = storedScope(*stored)
	}
	var saved []fakeScope
	helper := scopeHelperOver[fakeScopeConfig](scopeDB(&saved, scope))
	body := map[string]interface{}{"scopeConfigId": float64(sent)}
	input := &plugin.ApiResourceInput{Params: map[string]string{"connectionId": "1", "scopeId": "s"}, Body: body}
	var err errors.Error
	if put {
		input.Body = map[string]interface{}{"data": []interface{}{body}}
		_, err = helper.PutMultiple(input)
	} else {
		_, err = helper.Patch(input)
	}
	var configs []uint64
	for _, item := range saved {
		configs = append(configs, item.ScopeConfigId)
	}
	return err, configs
}

func genericSave(t *testing.T, stored *uint64, sent uint64, put bool) (errors.Error, []uint64) {
	t.Helper()
	helper, store, newScope := remoteHelper(t)
	if stored != nil {
		store.scope = newScope(*stored)
	}
	input := &plugin.ApiResourceInput{
		Params: map[string]string{"connectionId": "1", "scopeId": "s"},
		Body:   map[string]interface{}{"scopeConfigId": float64(sent)},
	}
	var err errors.Error
	if put {
		_, err = helper.PutScopes(input, []*remoteModels.DynamicScopeModel{newScope(sent)})
	} else {
		_, err = helper.UpdateScope(input)
	}
	var configs []uint64
	if store.saved > 0 {
		configs = append(configs, sent)
	}
	return err, configs
}

func TestScopeKeepsTheForeignConfigItHas(t *testing.T) {
	for _, save := range keptConfigSaves {
		t.Run(save.name, func(t *testing.T) {
			stored := uint64(8)

			err, saved := save.run(t, &stored, 8)

			assert.Nil(t, err)
			assert.Equal(t, []uint64{8}, saved)
		})
	}
}

func TestScopeCantChangeToAForeignConfig(t *testing.T) {
	for _, save := range keptConfigSaves {
		t.Run(save.name, func(t *testing.T) {
			stored := uint64(8)

			err, saved := save.run(t, &stored, 99)

			assertRefused(t, err, foreignScopeConfig)
			assert.Empty(t, saved)
		})
	}
}

func TestNewScopeCantTakeAForeignConfig(t *testing.T) {
	for _, save := range keptConfigSaves {
		if !save.isNew {
			continue
		}
		t.Run(save.name, func(t *testing.T) {
			err, saved := save.run(t, nil, 8)

			assertRefused(t, err, foreignScopeConfig)
			assert.Empty(t, saved)
		})
	}
}

func TestScopeLookupFailureIsReturned(t *testing.T) {
	var saved []fakeScope
	db := failingScopeLookup(scopeDB(&saved, nil))
	helper := scopeHelperOver[fakeScopeConfig](db)

	_, err := helper.PutMultiple(&plugin.ApiResourceInput{
		Params: map[string]string{"connectionId": "1"},
		Body:   map[string]interface{}{"data": []interface{}{map[string]interface{}{"scopeConfigId": float64(8)}}},
	})

	if assert.NotNil(t, err) {
		assert.Equal(t, http.StatusInternalServerError, err.GetType().GetHttpCode())
	}
	assert.Empty(t, saved)
}

// failingScopeLookup makes every lookup of a scope in db fail.
func failingScopeLookup(db *mockdal.Dal) *mockdal.Dal {
	var others []*mock.Call
	for _, call := range db.ExpectedCalls {
		isScopeLookup := call.Method == "First" && call.Arguments[0] == mock.AnythingOfType("*api_test.fakeScope")
		if !isScopeLookup && call.Method != "IsErrorNotFound" {
			others = append(others, call)
		}
	}
	db.ExpectedCalls = others
	db.On("First", mock.AnythingOfType("*api_test.fakeScope"), mock.Anything).Return(errors.Default.New("db"))
	db.On("IsErrorNotFound", mock.Anything).Return(false)
	return db
}

func TestPutScopesRefusesABadRowWithAForeignConfig(t *testing.T) {
	var saved []fakeScope
	helper := scopeHelperOver[fakeScopeConfig](scopeDB(&saved, storedScope(0)))

	_, err := helper.PutMultiple(&plugin.ApiResourceInput{
		Params: map[string]string{"connectionId": "1"},
		Body: map[string]interface{}{"data": []interface{}{
			map[string]interface{}{"scopeId": "s", "scopeConfigId": float64(8), "createdAt": []interface{}{1}},
		}},
	})

	assertRefused(t, err, "invalid data row")
	assert.Empty(t, saved)
}
