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

	"github.com/apache/incubator-devlake/core/config"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/helpers/apikeyhelper"
	implcontext "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/impls/logruslog"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestDeleteConnectionRemovesItsOwner(t *testing.T) {
	for name, failure := range map[string]errors.Error{"deleted": nil, "the owner can't be deleted": errors.Default.New("db")} {
		t.Run(name, func(t *testing.T) {
			var owners int
			tx := new(mockdal.Transaction)
			tx.On("Delete", mock.AnythingOfType("*models.ConnectionOwner"), mock.Anything).Run(func(mock.Arguments) { owners++ }).Return(failure)
			tx.On("Delete", mock.AnythingOfType("*models.WebhookConnection"), mock.Anything).Return(nil)
			tx.On("Delete", mock.AnythingOfType("models.ApiKey")).Return(nil)
			tx.On("First", mock.AnythingOfType("*models.ApiKey"), mock.Anything).Return(nil)
			tx.On("Commit").Return(nil)
			tx.On("Rollback").Return(nil)
			db := new(mockdal.Dal)
			db.On("Begin").Return(tx)

			previousRes, previousLogger, previousKeys := basicRes, logger, apiKeyHelper
			t.Cleanup(func() { basicRes, logger, apiKeyHelper = previousRes, previousLogger, previousKeys })
			config.GetConfig().Set(apikeyhelper.EncodeKeyEnvStr, "test")
			basicRes = implcontext.NewDefaultBasicRes(viper.New(), logruslog.Global, db)
			logger = logruslog.Global
			apiKeyHelper = apikeyhelper.NewApiKeyHelper(basicRes, logger)

			_, err := deleteConnection(nil, 7)

			assert.Equal(t, 1, owners)
			tx.AssertCalled(t, "Delete", mock.AnythingOfType("*models.ConnectionOwner"), mock.Anything)
			if failure != nil {
				assert.NotNil(t, err)
				tx.AssertCalled(t, "Rollback")
				tx.AssertNotCalled(t, "Commit")
				return
			}
			assert.Nil(t, err)
			tx.AssertCalled(t, "Commit")
			tx.AssertNotCalled(t, "Rollback")
		})
	}
}
