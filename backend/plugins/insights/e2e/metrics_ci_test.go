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
	"time"

	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/models/domainlayer/devops"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
)

// awsActionExecution mirrors the AWS plugin's action execution table.
type awsActionExecution struct {
	ConnectionId        uint64 `gorm:"primaryKey;type:BIGINT"`
	ActionExecutionId   string `gorm:"primaryKey;type:varchar(64)"`
	PipelineArn         string `gorm:"type:varchar(255)"`
	Provider            string `gorm:"type:varchar(64)"`
	ExternalExecutionId string `gorm:"type:varchar(255)"`
	StartTime           *time.Time
	EstimatedCostUsd    *string `gorm:"type:decimal(20,10)"`
}

func (awsActionExecution) TableName() string { return "_tool_aws_action_executions" }

// awsCodebuildBuild mirrors the AWS plugin's CodeBuild build table.
type awsCodebuildBuild struct {
	ConnectionId     uint64 `gorm:"primaryKey;type:BIGINT"`
	BuildId          string `gorm:"primaryKey;type:varchar(255)"`
	StartTime        *time.Time
	EstimatedCostUsd *string `gorm:"type:decimal(20,10)"`
}

func (awsCodebuildBuild) TableName() string { return "_tool_aws_codebuild_builds" }

const awsPipelineScope = "aws:AwsPipeline:1:arn:aws:codepipeline:us-east-2:111122223333:pipe"

// gitlabMergeRequest mirrors the GitLab plugin's merge request table.
type gitlabMergeRequest struct {
	ConnectionId    uint64 `gorm:"primaryKey;type:BIGINT"`
	GitlabId        int    `gorm:"primaryKey"`
	SquashCommitSha string `gorm:"type:varchar(255)"`
}

func (gitlabMergeRequest) TableName() string { return "_tool_gitlab_merge_requests" }

// flushCiFlowTables empties every table the CI and flow metrics read, keeping the real schema and indexes of the shared ones.
func (w *world) flushCiFlowTables() {
	w.flushMetricTables()
	require.NoError(w.t, w.tester.Dal.AutoMigrate(&gitlabMergeRequest{}))
	require.NoError(w.t, w.tester.Dal.Exec("DELETE FROM _tool_gitlab_merge_requests"))
	w.tester.FlushTabler(&code.RepoCommit{})
	for _, table := range []string{"cicd_pipelines", "cicd_pipeline_commits", "_tool_aws_action_executions", "_tool_aws_codebuild_builds"} {
		require.NoError(w.t, w.tester.Dal.Exec("DELETE FROM "+table))
	}
	w.tester.ImportCsvIntoTabler("./metric_tables/project_mapping.csv", &crossdomain.ProjectMapping{})
}

func (w *world) importPipelineFixtures() {
	w.flushCiFlowTables()
	w.tester.ImportCsvIntoTabler("./metric_tables/cicd_pipelines.csv", &devops.CICDPipeline{})
	w.tester.ImportCsvIntoTabler("./metric_tables/cicd_pipeline_commits.csv", &devops.CiCDPipelineCommit{})
}

func mergedPR(id, repo, author, created, merged string, lines int) *code.PullRequest {
	return &code.PullRequest{
		DomainEntity: domainlayer.DomainEntity{Id: id}, BaseRepoId: repo, AuthorId: author,
		CreatedDate: at(created), MergedDate: ptrTime(merged), Additions: lines,
	}
}

func prComment(id, pr, account, kind, status, when string) *code.PullRequestComment {
	return &code.PullRequestComment{
		DomainEntity: domainlayer.DomainEntity{Id: id}, PullRequestId: pr, AccountId: account, Type: kind, Status: status, CreatedDate: at(when),
	}
}

func botAccount() *crossdomain.Account {
	return &crossdomain.Account{DomainEntity: domainlayer.DomainEntity{Id: "acct:bot"}, UserName: "ci[bot]"}
}

func TestCiPassRateAndPipelineDuration(t *testing.T) {
	w := newWorld(t)
	w.importPipelineFixtures()
	// pl1, pl2, pl3, pl5 and pl11 pass and pl4 fails; the cancelled pl6, child pl7, p2's pl8 and pl9 before the window are out
	requireRow(t, wantRow{value: ptr(5.0 / 6), n: 6, numerator: ptr(5), denominator: ptr(6)}, w.runMetric(models.MetricCiPassRate, "p1", 28, fixedNow))
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricCiPassRate, "p2", 28, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricCiPassRate, "p3", 28, fixedNow))

	// successful durations 10, 15, 16.67, 20 and 30 minutes
	requireRow(t, wantRow{value: ptr(20), n: 5}, w.runMetric(models.MetricPipelineDurP75Min, "p1", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricPipelineDurP75Min, "p3", 28, fixedNow))
}

func TestCiQueueP75NeedsHalfTheRunsReporting(t *testing.T) {
	w := newWorld(t)
	w.importPipelineFixtures()
	// 4 of the 7 runs report a queue of 1, 2, 3 and 4 minutes
	requireRow(t, wantRow{value: ptr(3), n: 4}, w.runMetric(models.MetricCiQueueP75Min, "p1", 28, fixedNow))

	// two more runs without a queue time leave 4 of 9 reporting
	for _, id := range []string{"pl12", "pl13"} {
		w.create(&devops.CICDPipeline{
			DomainEntity: domainlayer.DomainEntity{Id: id}, Name: "build", Result: "SUCCESS", CicdScopeId: "scope-1",
			TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: at("2026-12-06 09:00"), FinishedDate: ptrTime("2026-12-06 10:00")},
		})
	}
	requireRow(t, wantRow{n: 4}, w.runMetric(models.MetricCiQueueP75Min, "p1", 28, fixedNow))
}

func TestCiRerunRate(t *testing.T) {
	w := newWorld(t)
	w.importPipelineFixtures()
	// six name and commit groups; pl2 and pl3 are two runs of build on sha-2
	requireRow(t, wantRow{value: ptr(1.0 / 6), n: 6, numerator: ptr(1), denominator: ptr(6)}, w.runMetric(models.MetricCiRerunRate, "p1", 28, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricCiRerunRate, "p3", 28, fixedNow))
}

func TestCiBeforeMergeShare(t *testing.T) {
	w := newWorld(t)
	w.importPipelineFixtures()
	pr := func(id, sha, merged string) *code.PullRequest {
		row := mergedPR(id, "repo-1", "acct:1", "2026-11-20 00:00", merged, 10)
		row.HeadCommitSha = sha
		return row
	}
	other := pr("pr-e", "sha-1", "2026-12-06 12:00")
	other.BaseRepoId = "repo-2"
	w.create(
		pr("pr-a", "sha-1", "2026-12-06 12:00"),
		pr("pr-b", "sha-2", "2026-12-02 12:00"),
		// its only green run finished on 7 December, after the merge
		pr("pr-c", "sha-5", "2026-12-06 12:00"),
		// no run at all
		pr("pr-d", "sha-6", "2026-12-05 12:00"),
		other,
		// no head commit recorded, so the latest commit sha-1 counts; the older sha-6 has no run
		pr("pr-f", "", "2026-12-06 12:00"),
		&code.PullRequestCommit{PullRequestId: "pr-f", CommitSha: "sha-6", CommitAuthoredDate: at("2026-12-04 09:00")},
		&code.PullRequestCommit{PullRequestId: "pr-f", CommitSha: "sha-1", CommitAuthoredDate: at("2026-12-05 09:00")},
	)
	requireRow(t, wantRow{value: ptr(0.6), n: 5, numerator: ptr(3), denominator: ptr(5)}, w.runMetric(models.MetricCiBeforeMergeShare, "p1", 28, fixedNow))

	// p7 merged pull requests but has no pipeline run in the window
	nothing := pr("pr-g", "sha-1", "2026-12-06 12:00")
	nothing.BaseRepoId = "repo-7"
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p7", Table: "repos", RowId: "repo-7"},
		&crossdomain.ProjectMapping{ProjectName: "p7", Table: "cicd_scopes", RowId: "scope-7"},
		nothing,
	)
	requireRow(t, wantRow{n: 1}, w.runMetric(models.MetricCiBeforeMergeShare, "p7", 28, fixedNow))
}

func TestUnreviewedMergeRate(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		botAccount(),
		mergedPR("u1", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		mergedPR("u2", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		mergedPR("u3", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		mergedPR("u4", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		mergedPR("u6", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		mergedPR("u5", "repo-2", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		// the author's own review, a bot by name and a bot by id each leave a pull request unreviewed
		prComment("r1", "u1", "acct:1", "REVIEW", "APPROVED", "2026-12-01 10:00"),
		prComment("r2", "u2", "acct:bot", "REVIEW", "APPROVED", "2026-12-01 10:00"),
		prComment("r3", "u3", "github:GithubAccount:1:0", "REVIEW", "APPROVED", "2026-12-01 10:00"),
		// a GitLab approval from another person counts
		prComment("r4", "u4", "gitlab:GitlabAccount:1:77", "REVIEW", "APPROVED", "2026-12-01 10:00"),
		// u6's only review arrives after the window end
		prComment("r5", "u6", "acct:2", "REVIEW", "APPROVED", "2026-12-10 10:00"),
	)
	requireRow(t, wantRow{value: ptr(0.8), n: 5, numerator: ptr(4), denominator: ptr(5)}, w.runMetric(models.MetricUnreviewedMergeRate, "p1", 28, fixedNow))
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricUnreviewedMergeRate, "p2", 28, fixedNow))
}

func TestDirectPushShare(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	commit := func(sha, repo, author, when string) []interface{} {
		return []interface{}{
			&code.Commit{Sha: sha, AuthorName: author, AuthorEmail: author + "@example.test", AuthoredDate: at(when), CommittedDate: at(when)},
			&code.RepoCommit{RepoId: repo, CommitSha: sha},
		}
	}
	rows := []interface{}{
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "dp1"}, BaseRepoId: "repo-1", CreatedDate: at("2026-12-01 00:00"), MergedDate: ptrTime("2026-12-05 00:00"), MergeCommitSha: "c4"},
		&code.PullRequestCommit{PullRequestId: "dp1", CommitSha: "c3", CommitAuthoredDate: at("2026-12-04 10:00")},
		// c8 only reaches a pull request created after the window end
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "dp2"}, BaseRepoId: "repo-1", CreatedDate: at("2026-12-10 00:00")},
		&code.PullRequestCommit{PullRequestId: "dp2", CommitSha: "c8", CommitAuthoredDate: at("2026-12-06 10:00")},
	}
	for _, c := range [][]interface{}{
		commit("c1", "repo-1", "dev", "2026-12-02 10:00"),
		commit("c2", "repo-1", "dev", "2026-12-03 10:00"),
		// in a pull request, a pull request merge commit and a bot
		commit("c3", "repo-1", "dev", "2026-12-04 10:00"),
		commit("c4", "repo-1", "dev", "2026-12-05 00:00"),
		commit("c5", "repo-1", "dependabot[bot]", "2026-12-04 11:00"),
		// another project's, and one before the window
		commit("c6", "repo-2", "dev", "2026-12-04 10:00"),
		commit("c7", "repo-1", "dev", "2026-10-01 10:00"),
		commit("c8", "repo-1", "dev", "2026-12-06 10:00"),
	} {
		rows = append(rows, c...)
	}
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(0.6), n: 5, numerator: ptr(3), denominator: ptr(5)}, w.runMetric(models.MetricDirectPushShare, "p1", 28, fixedNow))
}

func TestRubberStampRate(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		botAccount(),
		mergedPR("s1", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 400),
		mergedPR("s2", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 400),
		mergedPR("s3", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 100),
		// s1 is approved with no comments; a bot's diff comment and a bot's commented review don't count
		prComment("c1", "s1", "acct:2", "REVIEW", "APPROVED", "2026-12-01 10:00"),
		prComment("c2", "s1", "acct:bot", "DIFF", "", "2026-12-01 10:00"),
		prComment("c6", "s1", "acct:bot", "REVIEW", "COMMENTED", "2026-12-01 10:00"),
		// s2 has the same approval and one human diff comment
		prComment("c3", "s2", "acct:2", "REVIEW", "APPROVED", "2026-12-01 10:00"),
		prComment("c4", "s2", "acct:3", "DIFF", "", "2026-12-01 10:00"),
		prComment("c5", "s3", "acct:2", "REVIEW", "APPROVED", "2026-12-01 10:00"),
	)
	requireRow(t, wantRow{value: ptr(0.5), n: 2, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricRubberStampRate, "p1", 28, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricRubberStampRate, "p2", 28, fixedNow))
}

func TestCiCostPerPr(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		mergedPR("m1", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		mergedPR("m2", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-03 00:00", 10),
	)
	// no AWS rows: no value, but the pull requests still count
	requireRow(t, wantRow{n: 2}, w.runMetric(models.MetricCiCostPerPr, "p1", 28, fixedNow))

	cost := func(v string) *string { return &v }
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "cicd_scopes", RowId: awsPipelineScope},
		// an action that ran a build, an action of another provider, and one before the window
		&awsActionExecution{ConnectionId: 1, ActionExecutionId: "ae1", PipelineArn: "arn:aws:codepipeline:us-east-2:111122223333:pipe", Provider: "CodeBuild", ExternalExecutionId: "build-1", StartTime: ptrTime("2026-12-02 10:00"), EstimatedCostUsd: cost("0.5")},
		&awsActionExecution{ConnectionId: 1, ActionExecutionId: "ae2", PipelineArn: "arn:aws:codepipeline:us-east-2:111122223333:pipe", Provider: "CodeCommit", StartTime: ptrTime("2026-12-03 10:00"), EstimatedCostUsd: cost("0.25")},
		&awsActionExecution{ConnectionId: 1, ActionExecutionId: "ae3", PipelineArn: "arn:aws:codepipeline:us-east-2:111122223333:pipe", Provider: "CodeBuild", ExternalExecutionId: "build-0", StartTime: ptrTime("2026-10-01 10:00"), EstimatedCostUsd: cost("5")},
		// the linked build, a build before the window and a build no pipeline of the project ran
		&awsCodebuildBuild{ConnectionId: 1, BuildId: "build-1", StartTime: ptrTime("2026-12-02 10:00"), EstimatedCostUsd: cost("1")},
		&awsCodebuildBuild{ConnectionId: 1, BuildId: "build-0", StartTime: ptrTime("2026-10-01 10:00"), EstimatedCostUsd: cost("7")},
		&awsCodebuildBuild{ConnectionId: 1, BuildId: "build-x", StartTime: ptrTime("2026-12-02 10:00"), EstimatedCostUsd: cost("100")},
	)
	requireRow(t, wantRow{value: ptr(0.875), n: 2}, w.runMetric(models.MetricCiCostPerPr, "p1", 28, fixedNow))
}

func TestUnreviewedMergeRateCountsAGitlabBotApprovalAsUnreviewed(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		&crossdomain.Account{DomainEntity: domainlayer.DomainEntity{Id: "gitlab:GitlabAccount:1:304"}, UserName: "project_304_bot_5f7a9d8b"},
		mergedPR("gl1", "repo-1", "gitlab:GitlabAccount:1:5", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		prComment("g1", "gl1", "gitlab:GitlabAccount:1:304", "REVIEW", "APPROVED", "2026-12-01 10:00"),
	)
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricUnreviewedMergeRate, "p1", 28, fixedNow))
}

func TestUnreviewedMergeRateIgnoresReviewsAfterTheMerge(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		mergedPR("ua", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		mergedPR("ub", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		prComment("a1", "ua", "acct:2", "REVIEW", "APPROVED", "2026-12-01 10:00"),
		// ub is only reviewed three days after it merged
		prComment("a2", "ub", "acct:2", "REVIEW", "APPROVED", "2026-12-05 10:00"),
	)
	requireRow(t, wantRow{value: ptr(0.5), n: 2, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricUnreviewedMergeRate, "p1", 28, fixedNow))
}

func TestUnreviewedMergeRateLeavesOutBotAuthoredPullRequests(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		botAccount(),
		mergedPR("ba", "repo-1", "acct:bot", "2026-12-01 00:00", "2026-12-02 00:00", 10),
		mergedPR("bb", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10),
	)
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricUnreviewedMergeRate, "p1", 28, fixedNow))
}

func TestRubberStampRateIgnoresApprovalsAfterTheMerge(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		mergedPR("sa", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 400),
		mergedPR("sb", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 400),
		prComment("d1", "sa", "acct:2", "REVIEW", "APPROVED", "2026-12-01 10:00"),
		// sb is only approved after it merged
		prComment("d2", "sb", "acct:2", "REVIEW", "APPROVED", "2026-12-05 10:00"),
	)
	requireRow(t, wantRow{value: ptr(0.5), n: 2, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricRubberStampRate, "p1", 28, fixedNow))
}

func TestReworkRateCountsGitlabCommitsAfterTheFirstDiffComment(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		mergedPR("gr1", "repo-1", "gitlab:GitlabAccount:1:5", "2026-11-01 00:00", "2026-12-03 00:00", 10),
		prComment("e1", "gr1", "gitlab:GitlabAccount:1:77", "DIFF", "", "2026-12-01 10:00"),
		prComment("e2", "gr1", "gitlab:GitlabAccount:1:77", "REVIEW", "APPROVED", "2026-12-02 10:00"),
		&code.PullRequestCommit{PullRequestId: "gr1", CommitSha: "g-1", CommitAuthoredDate: at("2026-11-30 10:00")},
		&code.PullRequestCommit{PullRequestId: "gr1", CommitSha: "g-2", CommitAuthoredDate: at("2026-12-01 11:00")},
	)
	requireRow(t, wantRow{value: ptr(0.5), n: 2, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricReworkRate, "p1", 28, fixedNow))
}

func TestReworkRateIgnoresReviewsAfterTheMerge(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		mergedPR("gr2", "repo-1", "acct:1", "2026-11-01 00:00", "2026-12-03 00:00", 10),
		prComment("e3", "gr2", "acct:2", "REVIEW", "APPROVED", "2026-12-06 10:00"),
		&code.PullRequestCommit{PullRequestId: "gr2", CommitSha: "g-3", CommitAuthoredDate: at("2026-11-30 10:00")},
		&code.PullRequestCommit{PullRequestId: "gr2", CommitSha: "g-4", CommitAuthoredDate: at("2026-12-04 10:00")},
	)
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricReworkRate, "p1", 28, fixedNow))
}

func pipelineRun(id, name, scope, sha, finished string) []interface{} {
	return []interface{}{
		&devops.CICDPipeline{
			DomainEntity: domainlayer.DomainEntity{Id: id}, Name: name, Result: "SUCCESS", CicdScopeId: scope, DurationSec: 60,
			TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: at(finished), FinishedDate: ptrTime(finished)},
		},
		&devops.CiCDPipelineCommit{PipelineId: id, CommitSha: sha},
	}
}

func TestCiRerunRateLeavesOutPipelinesNamedByTheirOwnId(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(&crossdomain.ProjectMapping{ProjectName: "p8", Table: "cicd_scopes", RowId: "scope-8"})
	for _, id := range []string{"gl-1", "gl-2", "gl-3"} {
		w.create(pipelineRun(id, id, "scope-8", "sha-gl", "2026-12-06 10:00")...)
	}
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricCiRerunRate, "p8", 28, fixedNow))
}

func TestCiRerunRateKeepsScopesApart(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p9", Table: "cicd_scopes", RowId: "scope-9a"},
		&crossdomain.ProjectMapping{ProjectName: "p9", Table: "cicd_scopes", RowId: "scope-9b"},
	)
	w.create(pipelineRun("sc-1", "build", "scope-9a", "sha-sc", "2026-12-06 10:00")...)
	w.create(pipelineRun("sc-2", "build", "scope-9b", "sha-sc", "2026-12-06 10:00")...)
	requireRow(t, wantRow{value: ptr(0), n: 2, numerator: ptr(0), denominator: ptr(2)}, w.runMetric(models.MetricCiRerunRate, "p9", 28, fixedNow))
}

func TestCiPassRateLeavesOutGitlabCancellations(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(&crossdomain.ProjectMapping{ProjectName: "p8", Table: "cicd_scopes", RowId: "scope-8"})
	w.create(pipelineRun("cp-1", "build", "scope-8", "sha-1", "2026-12-06 10:00")...)
	cancelled := pipelineRun("cp-2", "build", "scope-8", "sha-2", "2026-12-06 11:00")
	cancelled[0].(*devops.CICDPipeline).Result = "FAILURE"
	cancelled[0].(*devops.CICDPipeline).OriginalStatus = "canceled"
	w.create(cancelled...)
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricCiPassRate, "p8", 28, fixedNow))
}

func TestPipelineDurationSkipsZeroSecondRuns(t *testing.T) {
	w := newWorld(t)
	w.importPipelineFixtures()
	zero := pipelineRun("pl14", "build", "scope-1", "sha-z", "2026-12-06 10:00")
	zero[0].(*devops.CICDPipeline).DurationSec = 0
	w.create(zero...)
	requireRow(t, wantRow{value: ptr(20), n: 5}, w.runMetric(models.MetricPipelineDurP75Min, "p1", 28, fixedNow))
}

func TestDirectPushShareCountsRebasedPullRequestCommitsAsReviewed(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	rows := []interface{}{
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "rb1"}, BaseRepoId: "repo-1", CreatedDate: at("2026-12-01 00:00"), MergedDate: ptrTime("2026-12-05 00:00"), MergeCommitSha: "r3"},
		&code.PullRequestCommit{PullRequestId: "rb1", CommitSha: "ra", CommitAuthorEmail: "a@example.test", CommitAuthoredDate: at("2026-12-02 10:00")},
		&code.PullRequestCommit{PullRequestId: "rb1", CommitSha: "rb", CommitAuthorEmail: "B@example.test", CommitAuthoredDate: at("2026-12-03 10:00")},
		&code.PullRequestCommit{PullRequestId: "rb1", CommitSha: "rc", CommitAuthorEmail: "c@example.test", CommitAuthoredDate: at("2026-12-04 10:00")},
	}
	rows = append(rows, commitRows("r1", "repo-1", "a", "a@example.test", "2026-12-02 10:00")...)
	rows = append(rows, commitRows("r2", "repo-1", "b", "b@example.test", "2026-12-03 10:00")...)
	rows = append(rows, commitRows("r3", "repo-1", "c", "c@example.test", "2026-12-04 10:00")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(0), n: 3, numerator: ptr(0), denominator: ptr(3)}, w.runMetric(models.MetricDirectPushShare, "p1", 28, fixedNow))
}

func TestDirectPushShareCountsGitlabSquashCommitsAsReviewed(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	rows := []interface{}{
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "gitlab:GitlabMergeRequest:1:5"}, BaseRepoId: "repo-1", CreatedDate: at("2026-12-01 00:00"), MergedDate: ptrTime("2026-12-05 00:00"), MergeCommitSha: "m1"},
		&gitlabMergeRequest{ConnectionId: 1, GitlabId: 5, SquashCommitSha: "s1"},
	}
	rows = append(rows, commitRows("m1", "repo-1", "dev", "dev@example.test", "2026-12-05 00:00")...)
	rows = append(rows, commitRows("s1", "repo-1", "dev", "dev@example.test", "2026-12-04 23:00")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(0), n: 2, numerator: ptr(0), denominator: ptr(2)}, w.runMetric(models.MetricDirectPushShare, "p1", 28, fixedNow))
}

func TestDirectPushShareLeavesOutGitlabBots(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	rows = append(rows, commitRows("h1", "repo-1", "dev", "dev@example.test", "2026-12-02 10:00")...)
	rows = append(rows, commitRows("h2", "repo-1", "Release Helper", "project_304_bot_abc@noreply.example.test", "2026-12-02 11:00")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricDirectPushShare, "p1", 28, fixedNow))
}
