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

	"github.com/stretchr/testify/require"
	"gorm.io/gorm/schema"

	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/codequality"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/models/domainlayer/devops"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/helpers/e2ehelper"
	"github.com/apache/incubator-devlake/impls/dalgorm"
	"github.com/apache/incubator-devlake/impls/logruslog"
	otelimpl "github.com/apache/incubator-devlake/plugins/claude_otel/impl"
	otelmodels "github.com/apache/incubator-devlake/plugins/claude_otel/models"
	"github.com/apache/incubator-devlake/server/services/scorecard"
)

const connectionTable = "scorecard_e2e_connections"

// TestEvaluateAllDataFlow seeds the source tables from CSV, runs one evaluation of every project at a fixed time and
// compares team_levels with the snapshot. It covers the five category queries, the level rules and the upsert.
func TestEvaluateAllDataFlow(t *testing.T) {
	dalgorm.Init("scorecard-e2e-secret") // registers the encdec serializer that pipelines and tasks use
	tester := e2ehelper.NewDataFlowTester(t, "scorecard", otelimpl.ClaudeOtel{})
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	for csv, table := range map[string]schema.Tabler{
		"./raw_tables/projects.csv":                 &models.Project{},
		"./raw_tables/project_mapping.csv":          &crossdomain.ProjectMapping{},
		"./raw_tables/cq_projects.csv":              &codequality.CqProject{},
		"./raw_tables/issues.csv":                   &ticket.Issue{},
		"./raw_tables/board_issues.csv":             &ticket.BoardIssue{},
		"./raw_tables/pull_requests.csv":            &code.PullRequest{},
		"./raw_tables/commits.csv":                  &code.Commit{},
		"./raw_tables/repo_commits.csv":             &code.RepoCommit{},
		"./raw_tables/ai_activities.csv":            &ai.AiActivity{},
		"./raw_tables/otel_connection_projects.csv": &otelmodels.OtelConnectionProject{},
		"./raw_tables/cicd_pipelines.csv":           &devops.CICDPipeline{},
		"./raw_tables/cicd_deployments.csv":         &devops.CICDDeployment{},
		"./raw_tables/blueprint_scopes.csv":         &models.BlueprintScope{},
		"./raw_tables/team_levels_before.csv":       &models.TeamLevel{},
	} {
		tester.ImportCsvIntoTabler(csv, table)
	}
	seedFailingSyncs(t, tester)

	db := tester.Dal
	projects := must(scorecard.NewProjectReader(db))
	seen := must(scorecard.NewSeenReader(db))
	tables := func(string) (string, bool) { return connectionTable, true }
	syncs := must(scorecard.NewSyncReader(db, tables, logruslog.Global))
	store := must(scorecard.NewStore(db, logruslog.Global))
	evaluator := must(scorecard.NewEvaluator(projects, seen, syncs, store, logruslog.Global,
		scorecard.WithEvaluatorClock(func() time.Time { return now })))

	require.Nil(t, evaluator.EvaluateAll(context.Background()))
	tester.VerifyTableWithOptions(&models.TeamLevel{}, e2ehelper.TableOptions{
		CSVRelPath:   "./snapshot_tables/team_levels.csv",
		IgnoreFields: []string{"id"}, // ids are not stable: a duplicate insert uses one up
		IgnoreTypes:  []interface{}{common.Model{}},
	})

	// A second run at the same time changes nothing: still one row per project.
	require.Nil(t, evaluator.EvaluateAll(context.Background()))
	tester.VerifyTableWithOptions(&models.TeamLevel{}, e2ehelper.TableOptions{
		CSVRelPath:   "./snapshot_tables/team_levels.csv",
		IgnoreFields: []string{"id"}, // ids are not stable: a duplicate insert uses one up
		IgnoreTypes:  []interface{}{common.Model{}},
	})
}

// seedFailingSyncs gives all-live's blueprint three finished pipelines in which SonarQube connection 1 failed, so
// the list shows it failing since the first of them.
func seedFailingSyncs(t *testing.T, tester *e2ehelper.DataFlowTester) {
	t.Helper()
	tester.FlushTabler(&models.Pipeline{})
	tester.FlushTabler(&models.Task{})
	// The blueprint rows are made in SQL: only the two columns the reader selects are needed.
	require.NoError(t, tester.Db.Exec("DROP TABLE IF EXISTS _devlake_blueprints").Error)
	require.NoError(t, tester.Db.Exec("CREATE TABLE _devlake_blueprints (id BIGINT UNSIGNED PRIMARY KEY, project_name VARCHAR(255))").Error)
	require.NoError(t, tester.Db.Exec("INSERT INTO _devlake_blueprints (id, project_name) VALUES (70, 'all-live'), (77, 'blueprint-ai')").Error)
	require.NoError(t, tester.Db.Exec("DROP TABLE IF EXISTS "+connectionTable).Error)
	require.NoError(t, tester.Db.Exec("CREATE TABLE "+connectionTable+" (id BIGINT UNSIGNED PRIMARY KEY, name VARCHAR(255))").Error)
	require.NoError(t, tester.Db.Exec("INSERT INTO "+connectionTable+" (id, name) VALUES (1, 'Arbisoft Sonar')").Error)
	for i, day := range []int{18, 19, 20} {
		began := time.Date(2026, 12, day, 6, 0, 0, 0, time.UTC)
		finished := began.Add(time.Hour)
		id := uint64(301 + i)
		require.Nil(t, tester.Dal.Create(&models.Pipeline{
			Model: common.Model{ID: id}, Name: "all-live", BlueprintId: 70, Status: models.TASK_FAILED, BeganAt: &began, FinishedAt: &finished,
		}))
		require.Nil(t, tester.Dal.Create(&models.Task{
			Model: common.Model{ID: id}, Plugin: "sonarqube", PipelineId: id, Status: models.TASK_FAILED,
			Options: map[string]interface{}{"connectionId": float64(1)},
		}))
		require.Nil(t, tester.Dal.Create(&models.Task{
			Model: common.Model{ID: id + 100}, Plugin: "github", PipelineId: id, Status: models.TASK_COMPLETED,
			Options: map[string]interface{}{"connectionId": float64(2)},
		}))
	}
}

func must[T any](value T, err interface{}) T {
	if err != nil {
		panic(err)
	}
	return value
}
