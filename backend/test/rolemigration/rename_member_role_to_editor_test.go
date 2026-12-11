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

package rolemigration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/migrationscripts"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/unithelper"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
)

// renameVersion is the version of the member-to-editor migration.
const renameVersion uint64 = 20261208120000

// renameScript is the member-to-editor migration, found by its version so a later script can't take its place.
func renameScript(t *testing.T) plugin.MigrationScript {
	t.Helper()
	for _, script := range migrationscripts.All() {
		if script.Version() == renameVersion {
			return script
		}
	}
	t.Fatalf("no migration script has the version %d", renameVersion)
	return nil
}

type renameCall struct {
	table, column string
	value         interface{}
	where         dal.DalClause
}

// recordRenames mocks UpdateColumn in either of the mock's shapes and records each call.
func recordRenames(db *mockdal.Dal, calls *[]renameCall, result errors.Error) {
	record := func(args mock.Arguments) {
		call := renameCall{table: args.Get(0).(string), column: args.Get(1).(string), value: args.Get(2)}
		for _, arg := range args[3:] {
			switch typed := arg.(type) {
			case dal.Clause:
				call.where = typed.Data.(dal.DalClause)
			case []dal.Clause:
				call.where = typed[0].Data.(dal.DalClause)
			}
		}
		*calls = append(*calls, call)
	}
	db.On("UpdateColumn", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Run(record).Return(result)
}

func TestRenameMemberRoleToEditor(t *testing.T) {
	var calls []renameCall
	res := unithelper.DummyBasicRes(func(db *mockdal.Dal) { recordRenames(db, &calls, nil) })

	err := renameScript(t).Up(res)

	assert.NoError(t, err)
	if assert.Len(t, calls, 2) {
		assert.Equal(t, renameCall{table: "auth_access_users", column: "role", value: "editor", where: dal.DalClause{Expr: "role = ?", Params: []interface{}{"member"}}}, calls[0])
		assert.Equal(t, renameCall{table: "auth_access_domains", column: "default_role", value: "editor", where: dal.DalClause{Expr: "default_role = ?", Params: []interface{}{"member"}}}, calls[1])
	}
}

func TestRenameMemberRoleToEditorStopsOnFailure(t *testing.T) {
	var calls []renameCall
	res := unithelper.DummyBasicRes(func(db *mockdal.Dal) { recordRenames(db, &calls, errors.Default.New("boom")) })

	err := renameScript(t).Up(res)

	assert.Error(t, err)
	assert.Len(t, calls, 1, "the second rename must not run after the first failed")
}

func TestRenameMemberRoleToEditorIsRegistered(t *testing.T) {
	assert.Equal(t, "rename the member access role to editor", renameScript(t).Name())
}
