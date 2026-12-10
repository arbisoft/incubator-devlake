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
	"time"

	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/stretchr/testify/assert"
)

func TestApplyBlueprintPatchKeepsTheStoredIdentity(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	stored := common.Model{ID: 7, CreatedAt: created, UpdatedAt: created}
	cases := []struct {
		name string
		body map[string]interface{}
	}{
		{name: "model.id", body: map[string]interface{}{"name": "new", "model": map[string]interface{}{"id": float64(9)}}},
		{name: "Model.ID and createdAt", body: map[string]interface{}{"name": "new", "Model": map[string]interface{}{"ID": float64(9), "createdAt": "2000-01-01T00:00:00Z"}}},
		{name: "null model", body: map[string]interface{}{"name": "new", "model": nil}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			blueprint := &models.Blueprint{Name: "old", Mode: models.BLUEPRINT_MODE_NORMAL, Model: stored}

			err := applyBlueprintPatch(blueprint, tc.body)

			assert.Nil(t, err)
			assert.Equal(t, stored, blueprint.Model)
			assert.Equal(t, "new", blueprint.Name)
		})
	}
}

func TestApplyBlueprintPatchRefusesAModeChange(t *testing.T) {
	blueprint := &models.Blueprint{Mode: models.BLUEPRINT_MODE_NORMAL}

	err := applyBlueprintPatch(blueprint, map[string]interface{}{"mode": models.BLUEPRINT_MODE_ADVANCED})

	assert.NotNil(t, err)
}
