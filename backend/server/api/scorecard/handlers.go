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

// Package scorecard serves the admin-only team scorecard endpoint.
package scorecard

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/server/api/shared"
	scorecardsvc "github.com/apache/incubator-devlake/server/services/scorecard"
)

// teamReader is what the handlers need from scorecard.Store.
type teamReader interface {
	List() ([]*models.TeamLevel, errors.Error)
}

var _ teamReader = (*scorecardsvc.Store)(nil)

// Settings are the values the certificate shows. Either may be empty.
type Settings struct {
	ProductName string // PRODUCT_NAME
	PublicURL   string // MAIL_LINK_BASE_URL, without a trailing slash
}

// Handlers serves the /scorecard endpoint. The route is registered behind adminonly.Require().
type Handlers struct {
	teams    teamReader
	settings Settings
	now      func() time.Time
}

// Option changes the Handlers' defaults.
type Option func(*Handlers)

// WithClock replaces the clock, which defaults to time.Now. Tests pass a fixed time.
func WithClock(now func() time.Time) Option {
	return func(h *Handlers) { h.now = now }
}

// NewHandlers returns the handlers. teams must not be nil.
func NewHandlers(teams teamReader, settings Settings, opts ...Option) (*Handlers, errors.Error) {
	if teams == nil {
		return nil, errors.Default.New("scorecard handlers: nil dependency")
	}
	h := &Handlers{teams: teams, settings: settings, now: time.Now}
	for _, opt := range opts {
		opt(h)
	}
	return h, nil
}

// Get returns every team's level.
// @Summary Get the team scorecard
// @Description Every team's level, worked out once a day from the data DevLake receives, with the newest data date of each category. A category is at risk when its newest data is 15 to 18 days old. Admin only.
// @Tags framework/scorecard
// @Produce json
// @Success 200 {object} Response
// @Failure 403 {object} shared.ApiBody "Administrator role required"
// @Failure 500 {object} shared.ApiBody "Internal Error"
// @Router /scorecard [get]
func (h *Handlers) Get(c *gin.Context) {
	rows, err := h.teams.List()
	if err != nil {
		shared.ApiOutputError(c, err)
		return
	}
	now := h.now()
	teams := make([]Team, 0, len(rows))
	for _, row := range rows {
		teams = append(teams, toTeam(row, now))
	}
	shared.ApiOutputSuccess(c, Response{ProductName: h.settings.ProductName, PublicURL: h.settings.PublicURL, Teams: teams}, http.StatusOK)
}

func toTeam(row *models.TeamLevel, now time.Time) Team {
	failing := ""
	if row.FailingSyncs != nil {
		failing = *row.FailingSyncs
	}
	missing := []string{}
	for _, category := range scorecardsvc.SplitCategories(row.MissingCategories) {
		missing = append(missing, string(category))
	}
	// At risk is worked out now, not stored, so it stays right between daily runs.
	atRisk := []string{}
	seen := scorecardsvc.Seen(row)
	for _, category := range scorecardsvc.Categories {
		if seen.State(category, now) == scorecardsvc.StateAtRisk {
			atRisk = append(atRisk, string(category))
		}
	}
	return Team{
		ProjectName:       row.ProjectName,
		Level:             row.Level,
		PreviousLevel:     row.PreviousLevel,
		LevelChangedAt:    row.LevelChangedAt,
		LastEvaluatedAt:   row.LastEvaluatedAt,
		MissingCategories: missing,
		AtRiskCategories:  atRisk,
		FailingSyncs:      failing,
		LastSeen: LastSeen{
			Sonar:  row.SonarLastSeen,
			PM:     row.PmLastSeen,
			VCS:    row.VcsLastSeen,
			AI:     row.AiLastSeen,
			DevOps: row.DevopsLastSeen,
		},
	}
}
