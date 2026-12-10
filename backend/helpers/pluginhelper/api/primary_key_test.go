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
	"reflect"
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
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

// keyedScope has a composite key, half of it in the embedded common.Scope, like a plugin's scope.
type keyedScope struct {
	common.Scope `mapstructure:",squash"`
	RepoId       uint64 `gorm:"primaryKey" mapstructure:"repoId"`
	Name         string `mapstructure:"name"`
}

func (keyedScope) TableName() string { return "_tool_keyed_scopes" }

// keyedConnection keeps its id in the common.Model that BaseConnection embeds, which a body reaches as "model".
type keyedConnection struct {
	api.BaseConnection `mapstructure:",squash"`
	Endpoint           string `mapstructure:"endpoint"`
}

func (keyedConnection) TableName() string { return "_tool_keyed_connections" }

// untaggedRow has no primaryKey tag, so gorm takes ID.
type untaggedRow struct {
	ID   uint64
	Name string `mapstructure:"name"`
}

// keylessRow has no primary key at all.
type keylessRow struct {
	Name string `mapstructure:"name"`
}

// dynamicRow is the struct behind a python plugin's dynamic model.
type dynamicRow struct {
	ConnectionId uint64 `gorm:"primaryKey" mapstructure:"connectionId"`
	Id           string `gorm:"primaryKey;type:varchar(255)" mapstructure:"id"`
	Name         string `mapstructure:"name"`
}

func decodeInto(body map[string]interface{}, model interface{}) func() errors.Error {
	return func() errors.Error { return api.DecodeMapStruct(body, model, true) }
}

func TestKeepPrimaryKeyPutsTheStoredKeyBack(t *testing.T) {
	scope := &keyedScope{Scope: common.Scope{ConnectionId: 1}, RepoId: 123, Name: "old"}
	connection := &keyedConnection{BaseConnection: api.BaseConnection{Name: "mine", Model: common.Model{ID: 1}}}
	untagged := &untaggedRow{ID: 1, Name: "old"}
	dynamic := models.NewDynamicTabler("_tool_dynamic_scopes", reflect.TypeOf(dynamicRow{})).New()
	*dynamic.Unwrap().(*dynamicRow) = dynamicRow{ConnectionId: 1, Id: "org/repo", Name: "old"}

	tests := []struct {
		name  string
		model interface{}
		body  map[string]interface{}
		want  interface{}
		got   func() interface{}
	}{
		{
			name:  "a scope's connection and scope id",
			model: scope,
			body:  map[string]interface{}{"connectionId": 2, "repoId": 999, "name": "new"},
			want:  keyedScope{Scope: common.Scope{ConnectionId: 1}, RepoId: 123, Name: "new"},
			got:   func() interface{} { return *scope },
		},
		{
			name:  "a connection id sent under model",
			model: connection,
			body:  map[string]interface{}{"model": map[string]interface{}{"id": 9}, "endpoint": "https://new/"},
			want:  keyedConnection{BaseConnection: api.BaseConnection{Name: "mine", Model: common.Model{ID: 1}}, Endpoint: "https://new/"},
			got:   func() interface{} { return *connection },
		},
		{
			name:  "an untagged ID",
			model: untagged,
			body:  map[string]interface{}{"ID": 9, "name": "new"},
			want:  untaggedRow{ID: 1, Name: "new"},
			got:   func() interface{} { return *untagged },
		},
		{
			name:  "a python plugin's dynamic scope",
			model: dynamic,
			body:  map[string]interface{}{"connectionId": 2, "id": "other/repo", "name": "new"},
			want:  dynamicRow{ConnectionId: 1, Id: "org/repo", Name: "new"},
			got:   func() interface{} { return *dynamic.Unwrap().(*dynamicRow) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := api.KeepPrimaryKey(tt.model, decodeInto(tt.body, tt.model))

			assert.Nil(t, err)
			assert.Equal(t, tt.want, tt.got())
		})
	}
}

func TestKeepPrimaryKeyRefusesWhatItCannotProtect(t *testing.T) {
	tests := []struct {
		name  string
		model interface{}
	}{
		{name: "no primary key", model: &keylessRow{}},
		{name: "not a pointer", model: untaggedRow{ID: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			merged := false
			err := api.KeepPrimaryKey(tt.model, func() errors.Error { merged = true; return nil })

			assert.NotNil(t, err)
			assert.False(t, merged, "nothing is merged into a model whose key can't be kept")
		})
	}
}

func TestKeepPrimaryKeyReturnsTheMergeError(t *testing.T) {
	failure := errors.BadInput.New("bad body")

	err := api.KeepPrimaryKey(&untaggedRow{ID: 1}, func() errors.Error { return failure })

	assert.Equal(t, failure, err)
}

// patchSaving runs ModelApiHelper.Patch for M on a stored row and returns the row that was saved. pkColumns are the
// key's columns and pkParams the URL parameters that hold it, in the same order.
func patchSaving[M dal.Tabler](t *testing.T, stored M, pkColumns, pkParams []string, params map[string]string, body map[string]interface{}) *M {
	t.Helper()
	columns := make([]dal.ColumnMeta, len(pkColumns))
	for i, name := range pkColumns {
		column := new(mockdal.ColumnMeta)
		column.On("Name").Return(name)
		columns[i] = column
	}
	var saved *M
	db := new(mockdal.Dal)
	db.On("GetColumns", mock.Anything, mock.Anything).Return(columns, nil)
	db.On("First", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		*args.Get(0).(*M) = stored
	}).Return(nil)
	db.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		saved = args.Get(0).(*M)
	}).Return(nil)
	basicRes := implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db)
	helper := api.NewModelApiHelper[M](basicRes, srvhelper.NewModelSrvHelper[M](basicRes, nil), pkParams, nil)

	_, err := helper.Patch(&plugin.ApiResourceInput{Params: params, Body: body})

	assert.Nil(t, err)
	return saved
}

func TestModelApiHelperPatchSavesToTheRowInTheURL(t *testing.T) {
	t.Run("scope", func(t *testing.T) {
		saved := patchSaving(t,
			keyedScope{Scope: common.Scope{ConnectionId: 1}, RepoId: 123, Name: "old"},
			[]string{"connection_id", "repo_id"},
			[]string{"connectionId", "scopeId"},
			map[string]string{"connectionId": "1", "scopeId": "123"},
			map[string]interface{}{"connectionId": 2, "repoId": 999, "name": "new"},
		)

		assert.Equal(t, &keyedScope{Scope: common.Scope{ConnectionId: 1}, RepoId: 123, Name: "new"}, saved)
	})
	t.Run("connection", func(t *testing.T) {
		saved := patchSaving(t,
			keyedConnection{BaseConnection: api.BaseConnection{Name: "mine", Model: common.Model{ID: 1}}},
			[]string{"id"},
			[]string{"connectionId"},
			map[string]string{"connectionId": "1"},
			map[string]interface{}{"model": map[string]interface{}{"id": 9}, "endpoint": "https://new/"},
		)

		assert.Equal(t, uint64(1), saved.ID)
		assert.Equal(t, "https://new/", saved.Endpoint)
	})
}
