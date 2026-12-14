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
		exists     bool // the webhook is already attached to the project's blueprint
		owned      bool // it already has an owner row
		writeFails bool
		wantWrite  bool
	}{
		{name: "new webhook", wantWrite: true},
		{name: "existing webhook with no owner", exists: true, wantWrite: true},
		{name: "existing webhook with an owner", exists: true, owned: true},
		{name: "owner write fails", exists: true, writeFails: true, wantWrite: true},
		{name: "owner write fails for a new webhook", writeFails: true, wantWrite: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			notFound := errors.NotFound.New("no rows")
			var failure errors.Error
			if tc.writeFails {
				failure = errors.Default.New("write failed")
			}
			var written *coremodels.ConnectionOwner

			db := new(mockdal.Dal)
			db.On("IsErrorNotFound", notFound).Return(true)
			var lookup errors.Error
			if !tc.exists {
				lookup = notFound
			}
			db.On("First", mock.AnythingOfType("*models.WebhookConnection"), mock.Anything).Run(func(args mock.Arguments) {
				if tc.exists {
					args.Get(0).(*models.WebhookConnection).ID = 7
				}
			}).Return(lookup)
			ownerLookup := notFound
			if tc.owned {
				ownerLookup = nil
			}
			db.On("First", mock.AnythingOfType("*models.ConnectionOwner"), mock.Anything).Return(ownerLookup)
			db.On("Create", mock.AnythingOfType("*models.WebhookConnection"), mock.Anything).Run(func(args mock.Arguments) {
				args.Get(0).(*models.WebhookConnection).ID = 7
			}).Return(nil)
			db.On("Create", mock.AnythingOfType("*models.BlueprintConnection"), mock.Anything).Return(nil)
			db.On("CreateIfNotExist", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				written = args.Get(0).(*coremodels.ConnectionOwner)
			}).Return(failure)

			basicRes = implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db)
			logger = logruslog.Global
			connectionHelper = helper.NewConnectionHelper(basicRes, validator.New(), pluginName)
			getProject = func(string) (*coremodels.ApiOutputProject, errors.Error) {
				return &coremodels.ApiOutputProject{Blueprint: &coremodels.Blueprint{}}, nil
			}
			getBlueprint = func(uint64, bool) (*coremodels.Blueprint, errors.Error) {
				return &coremodels.Blueprint{Model: common.Model{ID: 3}}, nil
			}

			connection, err, stop := getOrCreateConnection(&plugin.ApiResourceInput{Params: map[string]string{"projectName": "P1"}})

			if tc.writeFails {
				assert.True(t, stop)
				if assert.NotNil(t, err) {
					assert.Contains(t, err.Error(), "write failed")
				}
			} else {
				assert.False(t, stop)
				assert.Nil(t, err)
				assert.Equal(t, uint64(7), connection.ID)
			}
			if !tc.wantWrite {
				db.AssertNotCalled(t, "CreateIfNotExist", mock.Anything, mock.Anything)
				return
			}
			if assert.NotNil(t, written) {
				assert.Equal(t, coremodels.ConnectionOwner{PluginName: "webhook", ConnectionId: 7, ProjectName: "P1"}, *written)
			}
		})
	}
}
