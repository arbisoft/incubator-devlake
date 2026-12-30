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
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	lakeerrors "github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/helpers/unithelper"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
)

func TestIsIgnorableGraphqlQueryError(t *testing.T) {
	assert.True(t, isIgnorableGraphqlQueryError(errors.New("Could not resolve to an Issue with the number of 17.")))
	assert.False(t, isIgnorableGraphqlQueryError(errors.New("some other graphql error")))
	assert.False(t, isIgnorableGraphqlQueryError(nil))
}

func TestGraphqlExecuteFailsWhenInputCursorIsDropped(t *testing.T) {
	for _, inputStep := range []int{1, 10} {
		t.Run(fmt.Sprintf("input step %d", inputStep), func(t *testing.T) {
			mockDal := new(mockdal.Dal)
			mockDal.On("AutoMigrate", mock.Anything, mock.Anything).Return(nil)
			mockDal.On("Delete", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			mockDal.On("GetPrimaryKeyFields", mock.Anything).Return([]reflect.StructField{{Name: "ID"}})
			collector, err := NewGraphqlCollector(GraphqlCollectorArgs{
				RawDataSubTaskArgs: RawDataSubTaskArgs{Ctx: unithelper.DummySubTaskContext(mockDal), Table: "whatever rawtable", Options: &TestOpts{}},
				GraphqlClient:      &GraphqlAsyncClient{},
				Input:              droppedInput(t, mockDal, 0),
				InputStep:          inputStep,
				ResponseParser:     func(interface{}) ([]json.RawMessage, lakeerrors.Error) { return nil, nil },
			})
			assert.Nil(t, err)
			assert.ErrorContains(t, collector.Execute(), driver.ErrBadConn.Error())
		})
	}
}
