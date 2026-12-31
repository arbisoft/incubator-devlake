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

package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	coremodels "github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

type otelConnectionProject struct {
	ID           uint64 `gorm:"primaryKey"`
	ConnectionId uint64
	ProjectName  string `gorm:"type:varchar(255)"`
}

func (otelConnectionProject) TableName() string { return "_tool_claude_code_otel_connection_projects" }

const (
	opus   = "claude-opus-5-5"
	sonnet = "claude-sonnet-5-5"
	mixed  = "mixed"
)

type tokenSlice struct {
	Period string
	Model  string
	Input  int64
	Cost   float64
}

type seedPrompt struct {
	startedAt string
	models    string
	repo      string
	conn      uint64
	input     int64
}

func (w *world) flushTokenTables() {
	for _, table := range []dal.Tabler{&coremodels.Project{}, &coremodels.UserProjectMapping{}, &crossdomain.ProjectMapping{}, &code.Repo{}, &ai.AiPrompt{}, &otelConnectionProject{}} {
		w.tester.FlushTabler(table)
	}
}

func (w *world) seedTokenFixture() {
	w.flushTokenTables()
	w.seedNamedProjects("Alpha", "Beta", "Gamma")
	for _, r := range []struct{ id, url, project string }{
		{"r1", "https://github.com/acme/api", "Alpha"},
		{"r2", "https://github.com/acme/shared.git", "Alpha"},
		{"r2", "https://github.com/acme/shared.git", "Beta"},
		{"r3", "https://github.com/acme/gamma/", "Gamma"},
	} {
		if r.project != "Beta" {
			require.NoError(w.t, w.tester.Dal.Create(&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: r.id}, Url: r.url}))
		}
		require.NoError(w.t, w.tester.Dal.Create(&crossdomain.ProjectMapping{ProjectName: r.project, Table: "repos", RowId: r.id}))
	}
	for i, c := range []struct {
		conn    uint64
		project string
	}{{1, "Alpha"}, {2, "Alpha"}, {2, "Beta"}, {3, "Gamma"}} {
		require.NoError(w.t, w.tester.Dal.Create(&otelConnectionProject{ID: uint64(i + 1), ConnectionId: c.conn, ProjectName: c.project}))
	}
	prompts := []seedPrompt{
		{"2026-11-02 10:00:00", opus, "https://github.com/acme/api", 2, 100},
		{"2026-11-03 10:00:00", opus, "https://github.com/acme/shared", 2, 10},
		{"2026-11-04 10:00:00", "claude-haiku-5-5,claude-opus-5-5", "", 1, 20},
		{"2026-11-05 10:00:00", sonnet, "", 2, 40},
		{"2026-11-08 23:00:00", sonnet, "https://github.com/acme/unmapped", 1, 5},
		{"2026-11-09 00:30:00", opus, "https://github.com/acme/gamma", 1, 7},
		{"2026-11-10 10:00:00", "", "https://github.com/acme/api", 1, 0},
		{"2026-12-01 10:00:00", opus, "https://github.com/acme/api", 1, 1000},
	}
	for i, p := range prompts {
		started, err := time.Parse("2006-01-02 15:04:05", p.startedAt)
		require.NoError(w.t, err)
		row := &ai.AiPrompt{
			DomainEntity:       domainlayer.DomainEntity{Id: "prompt-" + string(rune('a'+i))},
			Provider:           "claude",
			SourceType:         "otel",
			SourceConnectionId: p.conn,
			StartedAt:          started,
			EndedAt:            started,
			ModelsUsed:         p.models,
			InputTokens:        p.input,
			EstimatedCostUsd:   "1.00",
		}
		if p.repo != "" {
			repo := p.repo
			row.RepositoryUrl = &repo
		}
		require.NoError(w.t, w.tester.Dal.Create(row))
	}
}

func (w *world) tokensService() *service.Insights {
	return w.serviceWith(service.DefaultQueries()...)
}

func (w *world) serviceWith(runners ...service.Runner) *service.Insights {
	registry, err := service.NewRegistry(runners...)
	require.NoError(w.t, err)
	settingsStore, err := service.NewProjectSettingsStore(w.tester.Dal)
	require.NoError(w.t, err)
	healthStore, err := service.NewHealthSettingsStore(w.tester.Dal)
	require.NoError(w.t, err)
	metricReader, err := service.NewMetricReader(w.reader(), w.tester.Log, time.Now, settingsStore)
	require.NoError(w.t, err)
	dailyValues, err := service.NewDailyValueStore(w.tester.Dal)
	require.NoError(w.t, err)
	svc, err := service.NewInsights(service.Deps{
		Scope:    service.NewMappingScope(w.tester.Dal),
		Reader:   w.reader(),
		Registry: registry,
		Cache:    service.NewCache(time.Now, 10),
		Now:      time.Now,
		Settings: settingsStore,
		Logger:   w.tester.Log,

		HealthSettings: healthStore,
		Metrics:        service.DefaultMetrics(),
		Facts:          service.DefaultFacts(),
		MetricRunner:   metricReader,
		StoredValues:   dailyValues,
		Gate:           service.NewHealthGate(1),
		QueryGate:      service.NewQueryGate(4),
		PipelineState:  service.NewPipelineStateReader(w.reader()),
	})
	require.NoError(w.t, err)
	return svc
}

func slicesOf(t *testing.T, resp service.Response) []tokenSlice {
	result, ok := resp.(service.Result[models.TokensByModelRow])
	require.True(t, ok)
	out := make([]tokenSlice, 0, len(result.Rows))
	for _, row := range result.Rows {
		out = append(out, tokenSlice{Period: row.Period, Model: row.Model, Input: row.InputTokens, Cost: row.CostUsd})
	}
	return out
}

func TestTokensByModel(t *testing.T) {
	w := newWorld(t)
	w.seedTokenFixture()
	svc := w.tokensService()
	admin := service.Caller{Admin: true}

	alphaWeek := []tokenSlice{
		{"2026-11-02", opus, 110, 2},
		{"2026-11-02", sonnet, 5, 1},
		{"2026-11-02", mixed, 20, 1},
	}
	sharedWeek := []tokenSlice{
		{"2026-11-02", opus, 110, 2},
		{"2026-11-02", sonnet, 45, 2},
		{"2026-11-02", mixed, 20, 1},
	}
	gammaWeek := tokenSlice{"2026-11-09", opus, 7, 1}
	cases := []struct {
		name     string
		projects []string
		from     string
		to       string
		bucket   models.Bucket
		want     []tokenSlice
	}{
		{"alpha", []string{"Alpha"}, "", "2026-11-16", models.BucketWeek, alphaWeek},
		{"alpha and beta count the shared repo once and the shared connection's prompts", []string{"Alpha", "Beta"}, "", "2026-11-16", models.BucketWeek, sharedWeek},
		{"beta", []string{"Beta"}, "", "2026-11-16", models.BucketWeek, []tokenSlice{{"2026-11-02", opus, 10, 1}}},
		{"gamma", []string{"Gamma"}, "", "2026-11-16", models.BucketWeek, []tokenSlice{gammaWeek}},
		{"all projects", nil, "", "2026-11-16", models.BucketWeek, append(append([]tokenSlice{}, sharedWeek...), gammaWeek)},
		{"mid-week from snaps back to the bucket start", []string{"Alpha"}, "2026-11-04", "2026-11-16", models.BucketWeek, alphaWeek},
		{"an end inside the week leaves out later prompts", []string{"Alpha"}, "", "2026-11-04", models.BucketWeek, []tokenSlice{{"2026-11-02", opus, 110, 2}}},
		{"month bucket", []string{"Alpha"}, "", "2026-12-02", models.BucketMonth, []tokenSlice{
			{"2026-11-01", opus, 110, 2},
			{"2026-11-01", sonnet, 5, 1},
			{"2026-11-01", mixed, 20, 1},
			{"2026-12-01", opus, 1000, 1},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			from := tc.from
			if from == "" {
				from = "2026-11-02"
			}
			resp, err := svc.RunQuery(context.Background(), admin, models.QueryRequest{
				Query:    models.QueryTokensByModel,
				Projects: tc.projects,
				Params:   map[string]string{"from": from, "to": tc.to, "bucket": string(tc.bucket)},
			})
			require.NoError(t, err)
			require.Equal(t, tc.want, slicesOf(t, resp))
		})
	}

	t.Run("a prompt with a NULL token column still counts its other tokens", func(t *testing.T) {
		require.NoError(t, w.tester.Dal.Exec("UPDATE ai_prompts SET output_tokens = NULL WHERE started_at = ?", "2026-11-09 00:30:00"))
		resp, err := w.tokensService().RunQuery(context.Background(), admin, models.QueryRequest{
			Query:    models.QueryTokensByModel,
			Projects: []string{"Gamma"},
			Params:   map[string]string{"from": "2026-11-02", "to": "2026-11-16", "bucket": "week"},
		})
		require.NoError(t, err)
		require.Equal(t, []tokenSlice{gammaWeek}, slicesOf(t, resp))
	})

	t.Run("access scope drops projects the user is not mapped to", func(t *testing.T) {
		require.NoError(t, w.tester.Dal.Create(&coremodels.UserProjectMapping{UserLogin: "dev@example.test", ProjectName: "Beta"}))
		resp, err := svc.RunQuery(context.Background(), service.Caller{User: &common.User{Email: "dev@example.test"}}, models.QueryRequest{
			Query:    models.QueryTokensByModel,
			Projects: []string{"Alpha", "Beta"},
			Params:   map[string]string{"from": "2026-11-02", "to": "2026-11-16", "bucket": "week"},
		})
		require.NoError(t, err)
		require.Equal(t, []tokenSlice{{"2026-11-02", opus, 10, 1}}, slicesOf(t, resp))
	})
}
