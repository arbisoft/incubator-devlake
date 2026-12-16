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
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	coremodels "github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	helper "github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	implcontext "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/impls/logruslog"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
	"github.com/apache/incubator-devlake/plugins/webhook/models"
	"github.com/go-playground/validator/v10"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestDeploymentsWebhookIsOwnedByItsProject(t *testing.T) {
	cases := []struct {
		name       string
		exists     bool   // the webhook is already attached to the project's blueprint
		failing    string // the write that fails
		wantCommit bool
		wantUndone bool
	}{
		{name: "new webhook", wantCommit: true},
		{name: "existing webhook with no owner", exists: true},
		{name: "existing webhook with an owner", exists: true},
		{name: "the connection can't be created", failing: "connection", wantUndone: true},
		{name: "the blueprint connection can't be created", failing: "blueprint", wantUndone: true},
		{name: "the owner can't be saved", failing: "owner", wantUndone: true},
		{name: "the commit fails", failing: "commit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			failureOf := func(write string) errors.Error {
				if tc.failing == write {
					return errors.Default.New("write failed")
				}
				return nil
			}
			notFound := errors.NotFound.New("no rows")
			var attached *coremodels.BlueprintConnection
			var owner *coremodels.ConnectionOwner

			tx := new(mockdal.Transaction)
			tx.On("Create", mock.AnythingOfType("*models.WebhookConnection"), mock.Anything).Run(func(args mock.Arguments) {
				args.Get(0).(*models.WebhookConnection).ID = 7
			}).Return(failureOf("connection"))
			tx.On("Create", mock.AnythingOfType("*models.BlueprintConnection"), mock.Anything).Run(func(args mock.Arguments) {
				attached = args.Get(0).(*coremodels.BlueprintConnection)
			}).Return(failureOf("blueprint"))
			tx.On("CreateOrUpdate", mock.AnythingOfType("*models.ConnectionOwner"), mock.Anything).Run(func(args mock.Arguments) {
				owner = args.Get(0).(*coremodels.ConnectionOwner)
			}).Return(failureOf("owner"))
			tx.On("Commit").Return(failureOf("commit"))
			tx.On("Rollback").Return(nil)

			db := new(mockdal.Dal)
			db.On("IsErrorNotFound", notFound).Return(true)
			db.On("IsDuplicationError", mock.Anything).Return(false)
			db.On("Begin").Return(tx)
			var lookup errors.Error
			if !tc.exists {
				lookup = notFound
			}
			db.On("First", mock.AnythingOfType("*models.WebhookConnection"), mock.Anything).Run(func(args mock.Arguments) {
				if tc.exists {
					args.Get(0).(*models.WebhookConnection).ID = 7
				}
			}).Return(lookup)

			previousRes, previousLogger, previousHelper, previousGetProject := basicRes, logger, connectionHelper, getProject
			t.Cleanup(func() {
				basicRes, logger, connectionHelper, getProject = previousRes, previousLogger, previousHelper, previousGetProject
			})
			basicRes = implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db)
			logger = logruslog.Global
			connectionHelper = helper.NewConnectionHelper(basicRes, validator.New(), pluginName)
			getProject = func(string) (*coremodels.ApiOutputProject, errors.Error) {
				return &coremodels.ApiOutputProject{
					Project:   coremodels.Project{BaseProject: coremodels.BaseProject{Name: "MyProj"}},
					Blueprint: &coremodels.Blueprint{Model: common.Model{ID: 3}},
				}, nil
			}

			connection, err, stop := getOrCreateConnection(&plugin.ApiResourceInput{Params: map[string]string{"projectName": "myproj"}})

			if tc.failing != "" {
				assert.True(t, stop)
				assert.NotNil(t, err)
			} else {
				assert.False(t, stop)
				assert.Nil(t, err)
				assert.Equal(t, uint64(7), connection.ID)
			}
			if tc.exists {
				db.AssertNotCalled(t, "Begin")
				return
			}
			if tc.wantUndone {
				tx.AssertNumberOfCalls(t, "Rollback", 1)
				tx.AssertNotCalled(t, "Commit")
				return
			}
			tx.AssertNumberOfCalls(t, "Commit", 1)
			tx.AssertNotCalled(t, "Rollback")
			if tc.wantCommit {
				assert.Equal(t, "MyProj_deployments", connection.Name)
				assert.Equal(t, &coremodels.BlueprintConnection{BlueprintId: 3, PluginName: "webhook", ConnectionId: 7}, attached)
				assert.Equal(t, &coremodels.ConnectionOwner{PluginName: "webhook", ConnectionId: 7, ProjectName: "MyProj"}, owner)
			}
		})
	}
}

func TestCreateProjectWebhookRollsBackOnAPanic(t *testing.T) {
	tx := new(mockdal.Transaction)
	tx.On("Create", mock.Anything, mock.Anything).Run(func(mock.Arguments) { panic("boom") }).Return(nil)
	tx.On("Rollback").Return(nil)
	db := new(mockdal.Dal)
	db.On("Begin").Return(tx)
	previousRes, previousLogger, previousHelper := basicRes, logger, connectionHelper
	t.Cleanup(func() { basicRes, logger, connectionHelper = previousRes, previousLogger, previousHelper })
	basicRes = implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db)
	logger = logruslog.Global
	connectionHelper = helper.NewConnectionHelper(basicRes, validator.New(), pluginName)

	connection := &models.WebhookConnection{}
	connection.Name = "MyProj_deployments"

	assert.Panics(t, func() {
		_ = createProjectWebhook(connection, "MyProj", 3)
	})

	tx.AssertNumberOfCalls(t, "Rollback", 1)
	tx.AssertNotCalled(t, "Commit")
}
