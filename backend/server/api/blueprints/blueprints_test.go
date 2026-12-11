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

package blueprints

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/apache/incubator-devlake/server/api/shared"
	"github.com/apache/incubator-devlake/server/services"
)

func TestBlueprintQueryBindsRepeatedParams(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet,
		"/blueprints?connection=github:1&connection=gitlab:2&projectName=a&projectName=b&type=DAILY&type=MANUAL", nil)
	var query services.BlueprintQuery
	assert.NoError(t, c.ShouldBindQuery(&query))
	assert.Equal(t, []string{"github:1", "gitlab:2"}, query.Connection)
	assert.Equal(t, []string{"a", "b"}, query.ProjectName)
	assert.Equal(t, []string{"DAILY", "MANUAL"}, query.Type)
}

func TestIndexListsNothingForAPersonWithNoProjects(t *testing.T) {
	for _, target := range []string{"/blueprints", "/blueprints?projectName=Someone+Elses"} {
		t.Run(target, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			resp := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(resp)
			c.Request = httptest.NewRequest(http.MethodGet, target, nil)
			shared.SetProjectScope(c, shared.ProjectScope{Names: []string{"Mine"}})
			if target == "/blueprints" {
				shared.SetProjectScope(c, shared.ProjectScope{})
			}

			Index(c)

			var body struct {
				Blueprints []interface{} `json:"blueprints"`
				Count      int64         `json:"count"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil || resp.Code != http.StatusOK || body.Blueprints == nil || len(body.Blueprints) != 0 || body.Count != 0 {
				t.Errorf("got %d %s, want 200 and an empty list, with no database read", resp.Code, resp.Body.String())
			}
		})
	}
}

func TestBindNewBlueprintIgnoresTheID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/blueprints",
		strings.NewReader(`{"id":7,"name":"mine","projectName":"Mine","mode":"NORMAL"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	blueprint, err := bindNewBlueprint(c)

	assert.NoError(t, err)
	assert.Equal(t, uint64(0), blueprint.ID)
	assert.Equal(t, "mine", blueprint.Name)
	assert.Equal(t, "Mine", blueprint.ProjectName)
}

func TestBindNewBlueprintRejectsABrokenBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/blueprints", strings.NewReader(`{`))
	c.Request.Header.Set("Content-Type", "application/json")

	_, err := bindNewBlueprint(c)

	assert.Error(t, err)
}
