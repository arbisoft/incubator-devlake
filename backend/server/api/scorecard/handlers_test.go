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

package scorecard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/server/api/adminonly"
	"github.com/apache/incubator-devlake/server/api/shared"
)

var now = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

type fakeTeams struct {
	rows []*models.TeamLevel
	err  errors.Error
}

func (f fakeTeams) List() ([]*models.TeamLevel, errors.Error) { return f.rows, f.err }

type caller int

const (
	adminSession caller = iota
	apiKey
)

func newRouter(t *testing.T, teams teamReader, settings Settings, who caller) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handlers, err := NewHandlers(teams, settings, WithClock(func() time.Time { return now }))
	require.Nil(t, err)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if who == apiKey {
			c.Request = shared.SetRestAuthUser(c.Request, &common.User{Name: "integration-service"})
		}
		c.Next()
	})
	r.GET("/scorecard", adminonly.Require(), handlers.Get)
	return r
}

func get(r *gin.Engine) *httptest.ResponseRecorder {
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/scorecard", nil))
	return resp
}

func ago(days int) *time.Time {
	t := now.Add(-time.Duration(days) * 24 * time.Hour)
	return &t
}

func TestNewHandlersRejectsNil(t *testing.T) {
	_, err := NewHandlers(nil, Settings{})
	assert.NotNil(t, err)
}

func TestGetRejectsNonAdmins(t *testing.T) {
	resp := get(newRouter(t, fakeTeams{}, Settings{}, apiKey))

	assert.Equal(t, http.StatusForbidden, resp.Code)
	assert.NotContains(t, resp.Body.String(), "teams")
}

func TestGetReturnsEveryTeam(t *testing.T) {
	failing := "Jira (connection \"J\") failing since 2026-12-19"
	changed := now.Add(-12 * 24 * time.Hour)
	teams := fakeTeams{rows: []*models.TeamLevel{
		{
			ProjectName: "alpha", Level: 1, PreviousLevel: 0, LevelChangedAt: changed, LastEvaluatedAt: &now,
			FailingSyncs:  &failing,
			SonarLastSeen: ago(1), PmLastSeen: ago(15), VcsLastSeen: ago(18), AiLastSeen: ago(17), DevopsLastSeen: ago(0),
		},
		{ProjectName: "beta", Level: 0, PreviousLevel: 1, LevelChangedAt: changed, MissingCategories: "sonar,ai", PmLastSeen: ago(3)},
	}}

	resp := get(newRouter(t, teams, Settings{ProductName: "Acme", PublicURL: "https://devlake.example.com"}, adminSession))

	require.Equal(t, http.StatusOK, resp.Code)
	var got Response
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &got), resp.Body.String())
	assert.Equal(t, "Acme", got.ProductName)
	assert.Equal(t, "https://devlake.example.com", got.PublicURL)
	require.Len(t, got.Teams, 2)

	alpha := got.Teams[0]
	assert.Equal(t, "alpha", alpha.ProjectName)
	assert.Equal(t, 1, alpha.Level)
	assert.Equal(t, 0, alpha.PreviousLevel)
	assert.True(t, changed.Equal(alpha.LevelChangedAt))
	assert.Equal(t, failing, alpha.FailingSyncs)
	assert.Equal(t, []string{}, alpha.MissingCategories)
	assert.Equal(t, []string{"vcs", "ai"}, alpha.AtRiskCategories, "16 to 18 days old, in display order; 15 days is still live")
	assert.True(t, ago(1).Equal(*alpha.LastSeen.Sonar))
	assert.True(t, ago(18).Equal(*alpha.LastSeen.VCS))

	beta := got.Teams[1]
	assert.Equal(t, []string{"sonar", "ai"}, beta.MissingCategories)
	assert.Equal(t, []string{}, beta.AtRiskCategories)
	assert.Equal(t, "", beta.FailingSyncs)
	assert.Nil(t, beta.LastSeen.Sonar, "a category with no data is null")
	assert.Nil(t, beta.LastEvaluatedAt)
}

func TestGetWithNothingEvaluatedOrConfigured(t *testing.T) {
	resp := get(newRouter(t, fakeTeams{}, Settings{}, adminSession))

	require.Equal(t, http.StatusOK, resp.Code)
	assert.JSONEq(t, `{"productName":"","publicUrl":"","teams":[]}`, resp.Body.String())
}

func TestGetReturnsStoreErrorsWithoutDetails(t *testing.T) {
	resp := get(newRouter(t, fakeTeams{err: errors.Default.New("db down: secret")}, Settings{}, adminSession))

	assert.Equal(t, http.StatusInternalServerError, resp.Code)
	assert.NotContains(t, resp.Body.String(), "secret")
}
