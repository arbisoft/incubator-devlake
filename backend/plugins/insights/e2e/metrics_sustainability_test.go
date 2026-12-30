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
	"fmt"
	"testing"

	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/models/domainlayer/devops"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

// awsPipelineAction mirrors the AWS plugin's pipeline action table.
type awsPipelineAction struct {
	ConnectionId uint64 `gorm:"primaryKey;type:BIGINT"`
	PipelineArn  string `gorm:"primaryKey;type:varchar(255)"`
	StageName    string `gorm:"primaryKey;type:varchar(255)"`
	ActionName   string `gorm:"primaryKey;type:varchar(255)"`
	Category     string `gorm:"type:varchar(32)"`
}

func (awsPipelineAction) TableName() string { return "_tool_aws_pipeline_actions" }

func (w *world) flushPipelineActions() {
	require.NoError(w.t, w.tester.Dal.AutoMigrate(&awsPipelineAction{}))
	require.NoError(w.t, w.tester.Dal.Exec("DELETE FROM _tool_aws_pipeline_actions"))
}

// commitRows is a commit in a repository, authored by name with the given email.
func commitRows(sha, repo, name, email, when string) []interface{} {
	return []interface{}{
		&code.Commit{Sha: sha, AuthorName: name, AuthorEmail: email, AuthoredDate: at(when), CommittedDate: at(when)},
		&code.RepoCommit{RepoId: repo, CommitSha: sha},
	}
}

// commitsBy adds count commits by one author on consecutive shas.
func commitsBy(prefix, repo, name, email, when string, count int) []interface{} {
	var rows []interface{}
	for i := 1; i <= count; i++ {
		rows = append(rows, commitRows(fmt.Sprintf("%s-%d", prefix, i), repo, name, email, when)...)
	}
	return rows
}

func (w *world) useTimezone(project, zone string) {
	require.NoError(w.t, w.settingsStore().Put(project, service.ProjectSettings{Timezone: zone, ProductionEnvironments: []string{"prod"}}, "test"))
}

func TestKnowledgeConcentration(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	rows := []interface{}{
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "repos", RowId: "repo-3"},
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "repos", RowId: "repo-4"},
	}
	// repo-1: one author, spelled two ways, made 3 of 5 commits; the bot's five commits count for nobody
	rows = append(rows, commitsBy("a", "repo-1", "Dev One", "Dev1@Example.test", "2026-11-20 10:00", 2)...)
	rows = append(rows, commitsBy("b", "repo-1", "Dev One", "dev1@example.test", "2026-11-21 10:00", 1)...)
	rows = append(rows, commitsBy("c", "repo-1", "Dev Two", "dev2@example.test", "2026-11-22 10:00", 2)...)
	rows = append(rows, commitsBy("d", "repo-1", "dependabot[bot]", "bot@example.test", "2026-11-22 10:00", 5)...)
	// repo-3 is split evenly, repo-4 only has bot commits, repo-2 belongs to p2
	rows = append(rows, commitsBy("e", "repo-3", "Dev One", "dev1@example.test", "2026-11-22 10:00", 1)...)
	rows = append(rows, commitsBy("f", "repo-3", "Dev Two", "dev2@example.test", "2026-11-22 10:00", 1)...)
	rows = append(rows, commitsBy("g", "repo-4", "x", "x[bot]@example.test", "2026-11-22 10:00", 3)...)
	rows = append(rows, commitsBy("h", "repo-2", "Dev One", "dev1@example.test", "2026-11-22 10:00", 4)...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(0.5), n: 2, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricKnowledgeConcentration, "p1", 180, fixedNow))
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricKnowledgeConcentration, "p2", 180, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricKnowledgeConcentration, "p3", 180, fixedNow))
}

func TestAfterhoursShareFollowsTheProjectTimezone(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	// 2 December is a Wednesday: 07:00 UTC is noon in Karachi; 5 December is a Saturday
	rows = append(rows, commitRows("m1", "repo-1", "Dev", "dev@example.test", "2026-12-02 07:00")...)
	rows = append(rows, commitRows("m2", "repo-1", "Dev", "dev@example.test", "2026-12-02 10:00")...)
	rows = append(rows, commitRows("m2", "repo-3", "Dev", "dev@example.test", "2026-12-02 10:00")[1:]...)
	rows = append(rows, commitRows("m3", "repo-1", "Dev", "dev@example.test", "2026-12-05 10:00")...)
	rows = append(rows, commitRows("m4", "repo-1", "ci[bot]", "ci@example.test", "2026-12-02 02:00")...)
	rows = append(rows, commitRows("m5", "repo-2", "Dev", "dev@example.test", "2026-12-02 02:00")...)
	// a GitLab bot's night commit is left out too
	rows = append(rows, commitRows("m6", "repo-1", "Release Helper", "project_304_bot_x@noreply.example.test", "2026-12-02 02:00")...)
	rows = append(rows, &crossdomain.ProjectMapping{ProjectName: "p1", Table: "repos", RowId: "repo-3"})
	w.create(rows...)

	w.useTimezone("p1", "Asia/Karachi")
	requireRow(t, wantRow{value: ptr(1.0 / 3), n: 3, numerator: ptr(1), denominator: ptr(3)}, w.runMetric(models.MetricAfterhoursShare, "p1", 28, fixedNow))
	w.useTimezone("p1", "UTC")
	requireRow(t, wantRow{value: ptr(2.0 / 3), n: 3, numerator: ptr(2), denominator: ptr(3)}, w.runMetric(models.MetricAfterhoursShare, "p1", 28, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricAfterhoursShare, "p3", 28, fixedNow))
}

func TestCommitSpreadShare(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	// 5, 3, 1 and 1 commits: the first author alone made half of the ten; a bot's twenty commits are left out
	rows = append(rows, commitsBy("a", "repo-1", "Dev One", "dev1@example.test", "2026-11-20 10:00", 5)...)
	rows = append(rows, commitsBy("b", "repo-1", "Dev Two", "dev2@example.test", "2026-11-20 10:00", 3)...)
	rows = append(rows, commitsBy("c", "repo-1", "Dev Three", "dev3@example.test", "2026-11-20 10:00", 1)...)
	rows = append(rows, commitsBy("d", "repo-1", "Dev Four", "dev4@example.test", "2026-11-20 10:00", 1)...)
	rows = append(rows, commitsBy("e", "repo-1", "ci[bot]", "ci@example.test", "2026-11-20 10:00", 20)...)
	rows = append(rows, commitsBy("f", "repo-2", "Dev Five", "dev5@example.test", "2026-11-20 10:00", 4)...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(0.25), n: 10, numerator: ptr(1), denominator: ptr(4)}, w.runMetric(models.MetricCommitSpreadShare, "p1", 90, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricCommitSpreadShare, "p3", 90, fixedNow))
}

func TestReviewSpreadShare(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	rows := []interface{}{
		botAccount(),
		mergedPR("r1", "repo-1", "acct:9", "2026-11-01 00:00", "2026-11-05 00:00", 10),
		mergedPR("r2", "repo-2", "acct:9", "2026-11-01 00:00", "2026-11-05 00:00", 10),
	}
	review := func(prefix, pr, account string, count int, when string) {
		for i := 1; i <= count; i++ {
			rows = append(rows, prComment(fmt.Sprintf("%s-%d", prefix, i), pr, account, "REVIEW", "APPROVED", when))
		}
	}
	// 4, 2, 1 and 1 human reviews: the first reviewer made half of the eight
	review("a", "r1", "acct:1", 4, "2026-11-10 10:00")
	review("b", "r1", "acct:2", 2, "2026-11-10 10:00")
	review("c", "r1", "acct:3", 1, "2026-11-10 10:00")
	review("d", "r1", "acct:4", 1, "2026-11-10 10:00")
	// a bot by name, a bot by id, a plain comment, a review before the window and a review of p2's pull request
	review("e", "r1", "acct:bot", 10, "2026-11-10 10:00")
	review("f", "r1", "github:GithubAccount:1:0", 10, "2026-11-10 10:00")
	rows = append(rows, prComment("g-1", "r1", "acct:5", "NORMAL", "", "2026-11-10 10:00"))
	review("h", "r1", "acct:6", 3, "2026-06-10 10:00")
	review("i", "r2", "acct:7", 3, "2026-11-10 10:00")
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(0.25), n: 8, numerator: ptr(1), denominator: ptr(4)}, w.runMetric(models.MetricReviewSpreadShare, "p1", 90, fixedNow))
	requireRow(t, wantRow{value: ptr(1), n: 3, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricReviewSpreadShare, "p2", 90, fixedNow))
}

func TestGuardrailCoverage(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.flushPipelineActions()
	// the AWS tables are empty
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricGuardrailCoverage, "p1", 0, fixedNow))

	scope := func(arn string) string { return "aws:AwsPipeline:1:" + arn }
	action := func(arn, stage, name, category string) *awsPipelineAction {
		return &awsPipelineAction{ConnectionId: 1, PipelineArn: arn, StageName: stage, ActionName: name, Category: category}
	}
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "cicd_scopes", RowId: scope("arn-a")},
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "cicd_scopes", RowId: scope("arn-b")},
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "cicd_scopes", RowId: scope("arn-c")},
		&crossdomain.ProjectMapping{ProjectName: "p2", Table: "cicd_scopes", RowId: scope("arn-d")},
		// a deploys after a test and an approval; b deploys without them; c has them but never deploys; d belongs to p2
		action("arn-a", "Build", "unit", "Test"), action("arn-a", "Gate", "manual", "Approval"), action("arn-a", "Prod", "ship", "Deploy"),
		action("arn-b", "Prod", "ship", "Deploy"), action("arn-b", "Source", "src", "Source"),
		action("arn-c", "Build", "unit", "Test"), action("arn-c", "Gate", "manual", "Approval"),
		action("arn-d", "Prod", "ship", "Deploy"),
	)
	requireRow(t, wantRow{value: ptr(0.5), n: 2, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricGuardrailCoverage, "p1", 0, fixedNow))
	requireRow(t, wantRow{value: ptr(0), n: 1, numerator: ptr(0), denominator: ptr(1)}, w.runMetric(models.MetricGuardrailCoverage, "p2", 0, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricGuardrailCoverage, "p3", 0, fixedNow))
}

func TestReviewSpreadShareLeavesOutTheAuthorsOwnReplies(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	rows := []interface{}{mergedPR("rs1", "repo-1", "acct:9", "2026-11-01 00:00", "2026-11-05 00:00", 10)}
	for i := 1; i <= 5; i++ {
		rows = append(rows, prComment(fmt.Sprintf("own-%d", i), "rs1", "acct:9", "REVIEW", "COMMENTED", "2026-11-10 10:00"))
	}
	rows = append(rows, prComment("other-1", "rs1", "acct:1", "REVIEW", "APPROVED", "2026-11-10 10:00"))
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricReviewSpreadShare, "p1", 90, fixedNow))
}

func TestCommitSpreadShareLeavesOutEmptyEmails(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	rows = append(rows, commitsBy("a", "repo-1", "Dev One", "dev1@example.test", "2026-11-20 10:00", 2)...)
	rows = append(rows, commitsBy("b", "repo-1", "Dev Two", "dev2@example.test", "2026-11-20 10:00", 2)...)
	rows = append(rows, commitsBy("c", "repo-1", "Unknown", "", "2026-11-20 10:00", 6)...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(0.5), n: 4, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricCommitSpreadShare, "p1", 90, fixedNow))
}

func TestKnowledgeConcentrationLeavesOutEmptyEmails(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	rows = append(rows, commitsBy("a", "repo-1", "Dev One", "dev1@example.test", "2026-11-20 10:00", 2)...)
	rows = append(rows, commitsBy("b", "repo-1", "Dev Two", "dev2@example.test", "2026-11-20 10:00", 2)...)
	rows = append(rows, commitsBy("c", "repo-1", "Unknown", "", "2026-11-20 10:00", 6)...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(0), n: 1, numerator: ptr(0), denominator: ptr(1)}, w.runMetric(models.MetricKnowledgeConcentration, "p1", 90, fixedNow))
}

func TestGuardrailCoverageCountsPipelinesWithAProductionDeployment(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.flushPipelineActions()
	scope := func(arn string) string { return "aws:AwsPipeline:1:" + arn }
	action := func(arn, stage, name, category string) *awsPipelineAction {
		return &awsPipelineAction{ConnectionId: 1, PipelineArn: arn, StageName: stage, ActionName: name, Category: category}
	}
	deployment := func(id, arn, environment string) *devops.CicdDeploymentCommit {
		return &devops.CicdDeploymentCommit{
			DomainEntity: domainlayer.DomainEntity{Id: id}, CicdScopeId: scope(arn), Result: "SUCCESS", Environment: environment,
			CommitSha: id, RepoUrl: "https://example.test/p1",
			TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: at("2026-12-01 10:00"), FinishedDate: ptrTime("2026-12-01 10:00")},
		}
	}
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "cicd_scopes", RowId: scope("arn-g")},
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "cicd_scopes", RowId: scope("arn-h")},
		// g only builds but has a test, an approval and a production deployment; h's only deployment is to staging
		action("arn-g", "Build", "compile", "Build"), action("arn-g", "Build", "unit", "Test"), action("arn-g", "Gate", "manual", "Approval"),
		action("arn-h", "Build", "compile", "Build"), action("arn-h", "Build", "unit", "Test"), action("arn-h", "Gate", "manual", "Approval"),
		deployment("dg", "arn-g", "production"), deployment("dh", "arn-h", "staging"),
	)
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricGuardrailCoverage, "p1", 0, fixedNow))
}

func TestGuardrailCoverageIgnoresDeploymentsToEnvironmentsEndingInProd(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.flushPipelineActions()
	arn := "aws:AwsPipeline:1:arn-k"
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "cicd_scopes", RowId: arn},
		&awsPipelineAction{ConnectionId: 1, PipelineArn: "arn-k", StageName: "Build", ActionName: "compile", Category: "Build"},
		&awsPipelineAction{ConnectionId: 1, PipelineArn: "arn-k", StageName: "Build", ActionName: "unit", Category: "Test"},
		&awsPipelineAction{ConnectionId: 1, PipelineArn: "arn-k", StageName: "Gate", ActionName: "manual", Category: "Approval"},
		&devops.CicdDeploymentCommit{
			DomainEntity: domainlayer.DomainEntity{Id: "dk"}, CicdScopeId: arn, Result: "SUCCESS", Environment: "preprod",
			CommitSha: "dk", RepoUrl: "https://example.test/p1",
			TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: at("2026-12-01 10:00"), FinishedDate: ptrTime("2026-12-01 10:00")},
		},
	)
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricGuardrailCoverage, "p1", 0, fixedNow))
}
