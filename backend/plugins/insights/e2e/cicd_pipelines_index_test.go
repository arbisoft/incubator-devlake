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
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/models/domainlayer/devops"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/e2ehelper"
	contextimpl "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/plugins/insights/impl"
	"github.com/apache/incubator-devlake/plugins/insights/models/migrationscripts"
	"github.com/stretchr/testify/require"
)

const (
	cicdPipelinesIndexVersion = 20261210110000
	modelScopeIndex           = "idx_cicd_pipelines_cicd_scope_id"
	queryIndexesVersion       = 20261211110000
	pipelineCommitsVersion    = 20261218100000
	dataTrustIndexesVersion   = 20261218110000
)

func indexColumns(t *testing.T, tester *e2ehelper.DataFlowTester, table, index string) []string {
	var columns []string
	require.NoError(t, tester.Dal.Pluck("COLUMN_NAME", &columns,
		dal.From("information_schema.STATISTICS"),
		dal.Where("TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND INDEX_NAME = ?", table, index),
		dal.Orderby("SEQ_IN_INDEX")))
	return columns
}

// The model declares cicd_scope_id as varchar(255), but databases migrated through the core history have longtext.
func TestCicdPipelinesIndexMigration(t *testing.T) {
	for _, columnType := range []string{"varchar(255)", "longtext"} {
		t.Run(columnType, func(t *testing.T) { runCicdPipelinesIndexMigration(t, columnType) })
	}
}

func runCicdPipelinesIndexMigration(t *testing.T, columnType string) {
	tester := e2ehelper.NewDataFlowTester(t, "insights", impl.Insights{})
	t.Cleanup(func() { closePool(tester.Db) })
	basicRes := contextimpl.NewDefaultBasicRes(tester.Cfg, tester.Log, tester.Dal)
	require.NoError(t, tester.Dal.AutoMigrate(&devops.CICDPipeline{}))
	index := migrationscripts.CicdPipelinesScopeFinishedIndex
	drop := func() {
		if len(indexColumns(t, tester, "cicd_pipelines", index)) > 0 {
			require.NoError(t, tester.Dal.Exec("DROP INDEX "+index+" ON cicd_pipelines"))
		}
	}
	drop()
	if columnType != "varchar(255)" {
		// a migrated database has no index on the text column, so drop the model's before changing the type
		if len(indexColumns(t, tester, "cicd_pipelines", modelScopeIndex)) > 0 {
			require.NoError(t, tester.Dal.Exec("DROP INDEX "+modelScopeIndex+" ON cicd_pipelines"))
		}
		require.NoError(t, tester.Dal.Exec("ALTER TABLE cicd_pipelines MODIFY cicd_scope_id "+columnType))
		t.Cleanup(func() {
			drop()
			require.NoError(t, tester.Dal.Exec("ALTER TABLE cicd_pipelines MODIFY cicd_scope_id varchar(255)"))
			require.NoError(t, tester.Dal.AutoMigrate(&devops.CICDPipeline{}))
		})
	}
	t.Cleanup(drop)

	var script plugin.MigrationScript
	for _, candidate := range migrationscripts.All() {
		if candidate.Version() == cicdPipelinesIndexVersion {
			script = candidate
		}
	}
	require.NotNil(t, script, "migration %d is not registered", cicdPipelinesIndexVersion)

	require.NoError(t, script.Up(basicRes))
	require.Equal(t, []string{"cicd_scope_id", "finished_date"}, indexColumns(t, tester, "cicd_pipelines", index))

	require.NoError(t, script.Up(basicRes), "a rerun must succeed")
	require.Equal(t, []string{"cicd_scope_id", "finished_date"}, indexColumns(t, tester, "cicd_pipelines", index))
}

func TestInsightsQueryIndexesMigration(t *testing.T) {
	tester := e2ehelper.NewDataFlowTester(t, "insights", impl.Insights{})
	t.Cleanup(func() { closePool(tester.Db) })
	basicRes := contextimpl.NewDefaultBasicRes(tester.Cfg, tester.Log, tester.Dal)
	for _, model := range []dal.Tabler{&code.PullRequestComment{}, &devops.CicdDeploymentCommit{}, &ticket.Issue{}} {
		require.NoError(t, tester.Dal.AutoMigrate(model))
	}
	cases := []struct {
		table, index string
		columns      []string
	}{
		{"pull_request_comments", migrationscripts.PullRequestCommentsReviewIndex, []string{"pull_request_id", "type", "created_date", "account_id"}},
		{"cicd_deployment_commits", migrationscripts.DeploymentCommitsScopeFinishedIndex, []string{"cicd_scope_id", "finished_date"}},
		{"issues", migrationscripts.IssuesStatusIndex, []string{"status", "original_status"}},
	}
	drop := func(table, index string) {
		if len(indexColumns(t, tester, table, index)) > 0 {
			require.NoError(t, tester.Dal.Exec("DROP INDEX "+index+" ON "+table))
		}
	}
	for _, c := range cases {
		drop(c.table, c.index)
		c := c
		t.Cleanup(func() { drop(c.table, c.index) })
	}

	var script plugin.MigrationScript
	for _, candidate := range migrationscripts.All() {
		if candidate.Version() == queryIndexesVersion {
			script = candidate
		}
	}
	require.NotNil(t, script, "migration %d is not registered", queryIndexesVersion)

	checkAll := func() {
		for _, c := range cases {
			require.Equal(t, c.columns, indexColumns(t, tester, c.table, c.index), c.index)
		}
	}
	require.NoError(t, script.Up(basicRes))
	checkAll()

	require.NoError(t, script.Up(basicRes), "a rerun must succeed")
	checkAll()

	drop(cases[1].table, cases[1].index)
	require.NoError(t, script.Up(basicRes), "a partial database must succeed")
	checkAll()
}

func TestInsightsPipelineCommitsShaIndexMigration(t *testing.T) {
	tester := e2ehelper.NewDataFlowTester(t, "insights", impl.Insights{})
	t.Cleanup(func() { closePool(tester.Db) })
	basicRes := contextimpl.NewDefaultBasicRes(tester.Cfg, tester.Log, tester.Dal)
	require.NoError(t, tester.Dal.AutoMigrate(&devops.CiCDPipelineCommit{}))
	index := migrationscripts.PipelineCommitsShaIndex
	drop := func() {
		if len(indexColumns(t, tester, "cicd_pipeline_commits", index)) > 0 {
			require.NoError(t, tester.Dal.Exec("DROP INDEX "+index+" ON cicd_pipeline_commits"))
		}
	}
	drop()
	t.Cleanup(drop)

	var script plugin.MigrationScript
	for _, candidate := range migrationscripts.All() {
		if candidate.Version() == pipelineCommitsVersion {
			script = candidate
		}
	}
	require.NotNil(t, script, "migration %d is not registered", pipelineCommitsVersion)

	require.NoError(t, script.Up(basicRes))
	require.Equal(t, []string{"commit_sha"}, indexColumns(t, tester, "cicd_pipeline_commits", index))

	require.NoError(t, script.Up(basicRes), "a rerun must succeed")
	require.Equal(t, []string{"commit_sha"}, indexColumns(t, tester, "cicd_pipeline_commits", index))
}

func TestInsightsDataTrustIndexesMigration(t *testing.T) {
	tester := e2ehelper.NewDataFlowTester(t, "insights", impl.Insights{})
	t.Cleanup(func() { closePool(tester.Db) })
	basicRes := contextimpl.NewDefaultBasicRes(tester.Cfg, tester.Log, tester.Dal)
	for _, model := range []dal.Tabler{&ai.AiPrompt{}, &code.PullRequest{}, &crossdomain.ProjectPrMetric{}} {
		require.NoError(t, tester.Dal.AutoMigrate(model))
	}
	cases := []struct {
		table, index string
		columns      []string
	}{
		{"ai_prompts", migrationscripts.AiPromptsStartedCoverIndex, []string{"started_at", "source_connection_id", "repository_url", "user_email"}},
		{"pull_requests", migrationscripts.PullRequestsBaseMergedIndex, []string{"base_repo_id", "merged_date", "created_date", "closed_date"}},
		{"project_pr_metrics", migrationscripts.ProjectPrMetricsProjectMergedIndex, []string{"project_name", "pr_merged_date"}},
	}
	drop := func(table, index string) {
		if len(indexColumns(t, tester, table, index)) > 0 {
			require.NoError(t, tester.Dal.Exec("DROP INDEX "+index+" ON "+table))
		}
	}
	for _, c := range cases {
		drop(c.table, c.index)
		c := c
		t.Cleanup(func() { drop(c.table, c.index) })
	}

	var script plugin.MigrationScript
	for _, candidate := range migrationscripts.All() {
		if candidate.Version() == dataTrustIndexesVersion {
			script = candidate
		}
	}
	require.NotNil(t, script, "migration %d is not registered", dataTrustIndexesVersion)

	checkAll := func() {
		for _, c := range cases {
			require.Equal(t, c.columns, indexColumns(t, tester, c.table, c.index), c.index)
		}
	}
	require.NoError(t, script.Up(basicRes))
	checkAll()

	require.NoError(t, script.Up(basicRes), "a rerun must succeed")
	checkAll()
}
