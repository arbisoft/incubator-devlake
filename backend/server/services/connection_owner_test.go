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

package services

import (
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	dalmocks "github.com/apache/incubator-devlake/mocks/core/dal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func useDal(t *testing.T) *dalmocks.Dal {
	t.Helper()
	dataDal := dalmocks.NewDal(t)
	previous := db
	db = dataDal
	t.Cleanup(func() { db = previous })
	return dataDal
}

func TestSetConnectionOwner(t *testing.T) {
	t.Run("saves the project under its stored name", func(t *testing.T) {
		dataDal := useDal(t)
		dataDal.On("First", mock.AnythingOfType("*models.Project"), mock.Anything).Run(func(args mock.Arguments) {
			args.Get(0).(*models.Project).Name = "Mine"
		}).Return(nil)
		var saved *models.ConnectionOwner
		dataDal.On("CreateOrUpdate", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			saved = args.Get(0).(*models.ConnectionOwner)
		}).Return(nil)

		assert.Nil(t, SetConnectionOwner("github", 3, "mine"))

		assert.Equal(t, "Mine", saved.ProjectName)
		assert.Equal(t, "github", saved.PluginName)
		assert.Equal(t, uint64(3), saved.ConnectionId)
	})

	t.Run("an empty name deletes the row", func(t *testing.T) {
		dataDal := useDal(t)
		dataDal.On("Delete", mock.AnythingOfType("*models.ConnectionOwner"), mock.Anything).Return(nil).Once()

		assert.Nil(t, SetConnectionOwner("github", 3, ""))
	})

	t.Run("an unknown project is bad input", func(t *testing.T) {
		dataDal := useDal(t)
		dataDal.On("First", mock.Anything, mock.Anything).Return(errors.NotFound.New("none"))
		dataDal.On("IsErrorNotFound", mock.Anything).Return(true)

		err := SetConnectionOwner("github", 3, "nope")

		assert.Equal(t, errors.BadInput, err.GetType())
	})
}

func TestGetConnectionOwner(t *testing.T) {
	t.Run("owned", func(t *testing.T) {
		dataDal := useDal(t)
		dataDal.On("First", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			args.Get(0).(*models.ConnectionOwner).ProjectName = "Mine"
		}).Return(nil)

		got, err := GetConnectionOwner("github", 3)

		assert.Nil(t, err)
		assert.Equal(t, "Mine", got)
	})

	t.Run("unowned", func(t *testing.T) {
		dataDal := useDal(t)
		dataDal.On("First", mock.Anything, mock.Anything).Return(errors.NotFound.New("none"))
		dataDal.On("IsErrorNotFound", mock.Anything).Return(true)

		got, err := GetConnectionOwner("github", 3)

		assert.Nil(t, err)
		assert.Empty(t, got)
	})
}
