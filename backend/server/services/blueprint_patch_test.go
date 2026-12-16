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
	"net/http"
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

func TestCheckBlueprintVersion(t *testing.T) {
	stored := time.Date(2026, 1, 2, 3, 4, 5, 678_000_000, time.UTC)
	cases := []struct {
		name string
		body map[string]interface{}
		want int
	}{
		{name: "the stored version", body: map[string]interface{}{"updatedAt": "2026-01-02T03:04:05.678Z"}},
		{name: "the stored version in another time zone", body: map[string]interface{}{"updatedAt": "2026-01-02T08:04:05.678+05:00"}},
		{name: "a time more precise than the database", body: map[string]interface{}{"updatedAt": "2026-01-02T03:04:05.6784321Z"}},
		{name: "no version", body: map[string]interface{}{"enable": true}},
		{name: "a null version", body: map[string]interface{}{"updatedAt": nil}},
		{name: "a zero version", body: map[string]interface{}{"updatedAt": "0001-01-01T00:00:00Z"}},
		{name: "an older version", body: map[string]interface{}{"updatedAt": "2026-01-02T03:04:05.677Z"}, want: http.StatusConflict},
		{name: "a newer version", body: map[string]interface{}{"updatedAt": "2026-01-02T03:04:06Z"}, want: http.StatusConflict},
		{name: "not a time", body: map[string]interface{}{"updatedAt": "yesterday"}, want: http.StatusBadRequest},
		{name: "not a string", body: map[string]interface{}{"updatedAt": float64(5)}, want: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkBlueprintVersion(stored, tc.body)

			if tc.want == 0 {
				assert.Nil(t, err)
				return
			}
			if assert.NotNil(t, err) {
				assert.Equal(t, tc.want, err.GetType().GetHttpCode())
			}
		})
	}
}
