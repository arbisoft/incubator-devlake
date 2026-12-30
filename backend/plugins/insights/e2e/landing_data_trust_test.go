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
	"net/http"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/codequality"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/models/domainlayer/devops"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

const trustDay = 24 * 60

var trustChecks = []models.DataTrustCheck{
	models.DataTrustGitCommitsFreshness, models.DataTrustPullRequestsFreshness, models.DataTrustIssueChangelogsPresent,
	models.DataTrustPrDeploymentLink, models.DataTrustClaudeIdentityJoin, models.DataTrustCiQueueTime, models.DataTrustOtelRepoAttribution,
	models.DataTrustClaudeEventsLanded, models.DataTrustRepoScopeCoverage, models.DataTrustSonarFreshness,
	models.DataTrustProductionDeployments, models.DataTrustCiOnPrCommits, models.DataTrustReviewData,
}

type wantCheck struct {
	status models.DataTrustStatus
	value  *float64
	sample int64
	note   models.DataTrustNote
	seen   bool
}

func (w *world) trustProject(name string) *service.Insights {
	w.landingProject(name)
	require.NoError(w.t, w.tester.Dal.AutoMigrate(&codequality.CqProject{}))
	require.NoError(w.t, w.tester.Dal.Exec("DELETE FROM cq_projects"))
	return w.insightsAt(fixedNow)
}

func trustRows(t *testing.T, svc *service.Insights, project string) []models.DataTrustCheckRow {
	resp, err := svc.DataTrust(context.Background(), service.Caller{Admin: true}, project)
	require.NoError(t, err)
	require.Equal(t, models.DataTrustPartOk, resp.Checks.Part)
	return resp.Checks.Rows
}

func requireChecks(t *testing.T, rows []models.DataTrustCheckRow, want map[models.DataTrustCheck]wantCheck) {
	require.Len(t, rows, len(trustChecks))
	for i, row := range rows {
		require.Equal(t, trustChecks[i], row.Check, "row order")
		expected, ok := want[row.Check]
		require.True(t, ok, row.Check)
		require.Equal(t, expected.status, row.Status, string(row.Check))
		requireFloatPtr(t, expected.value, row.Value, string(row.Check)+" value")
		require.Equal(t, expected.sample, row.Sample, string(row.Check)+" sample")
		require.Equal(t, expected.note, row.Note, string(row.Check)+" note")
		require.Equal(t, expected.seen, row.LastSeen != nil, string(row.Check)+" last seen")
	}
}

func trustPrompt(id, started, email, url string, conn uint64) *promptSpec {
	return &promptSpec{id: id, session: "s-" + id, started: started, email: email, url: url, conn: conn, input: 1, cost: "1.00"}
}

func (w *world) trustPrompts(specs ...*promptSpec) {
	for _, spec := range specs {
		w.create(promptRow(*spec))
	}
}

func trustIssue(key, updated string, withChangelog bool) []interface{} {
	id := "jira:JiraIssue:2:" + key
	rows := []interface{}{
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: id}, UpdatedDate: ptrTime(updated), CreatedDate: ptrTime(updated)},
		&ticket.BoardIssue{BoardId: landingBoard, IssueId: id},
	}
	if withChangelog {
		rows = append(rows, &ticket.IssueChangelogs{DomainEntity: domainlayer.DomainEntity{Id: "cl-" + key}, IssueId: id, FieldName: "status", CreatedDate: at(updated)})
	}
	return rows
}

func trustPipeline(id string, finished string, queued *float64) *devops.CICDPipeline {
	t := at(finished)
	return &devops.CICDPipeline{
		DomainEntity: domainlayer.DomainEntity{Id: id}, Name: "ci", Result: "SUCCESS", CicdScopeId: landingScope, QueuedDurationSec: queued,
		TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: t, FinishedDate: &t},
	}
}

func (w *world) mapSonar(project, id string, analysed time.Time) {
	w.create(
		&codequality.CqProject{DomainEntityExtended: domainlayer.DomainEntityExtended{Id: id}, LastAnalysisDate: &common.Iso8601Time{Time: analysed}},
		&crossdomain.ProjectMapping{ProjectName: project, Table: "cq_projects", RowId: id},
	)
}

// trustCiPr seeds a merged pull request with one commit; ci links that commit to a finished pipeline run.
func (w *world) trustCiPr(key string, mergedAgo int, ci bool, pipelineID string) {
	w.create(actionPR(key, ago(mergedAgo), nil), &code.PullRequestCommit{PullRequestId: prID(key), CommitSha: "ci-" + key, CommitAuthoredDate: at(ago(mergedAgo + 60))})
	if ci {
		w.create(&devops.CiCDPipelineCommit{PipelineId: pipelineID, CommitSha: "ci-" + key})
	}
}

func TestDataTrustChecksAllOk(t *testing.T) {
	w := newWorld(t)
	svc := w.trustProject("TrustOk")
	const url = "https://github.com/acme/api"
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "TrustOk", Table: "cicd_scopes", RowId: "aws:AwsPipeline:1:arn"},
		&otelConnectionProject{ID: 1, ConnectionId: 7, ProjectName: "TrustOk"},
		&crossdomain.Account{DomainEntity: domainlayer.DomainEntity{Id: "acct:dev"}, Email: "Dev@Example.test"},
	)
	w.create(commitRows("sha-1", landingRepo, "alice", "alice@example.test", ago(2*trustDay))...)
	// five merged pull requests: four have a CI run on one of their commits, three have a comment
	for i, key := range []string{"t1", "t2", "t3", "t4", "t5"} {
		w.trustCiPr(key, trustDay, i < 4, "jenkins:Pipeline:3:"+string(rune('1'+i)))
	}
	w.create(review("rv1", "t1", actionReviewer, ago(trustDay+30)), review("rv2", "t2", actionReviewer, ago(trustDay+30)), prComment("rv3", prID("t3"), actionReviewer, "NORMAL", "", ago(trustDay+30)))
	// two successful production deployments count, a failed one, a staging one and one older than 28 days do not
	w.create(
		landingDeployment("jenkins:Deploy:3:1", "sha-1", "production", "SUCCESS", ago(3*trustDay)),
		landingDeployment("jenkins:Deploy:3:2", "sha-2", "production", "SUCCESS", ago(2*trustDay)),
		landingDeployment("jenkins:Deploy:3:3", "sha-3", "production", "FAILURE", ago(trustDay)),
		landingDeployment("jenkins:Deploy:3:4", "sha-4", "staging", "SUCCESS", ago(trustDay)),
		landingDeployment("jenkins:Deploy:3:5", "sha-5", "production", "SUCCESS", ago(29*trustDay)),
	)
	// four of five recently updated issues have a changelog
	for i, key := range []string{"1", "2", "3", "4", "5"} {
		w.create(trustIssue(key, ago(trustDay), i < 4)...)
	}
	w.create(trustIssue("old", ago(100*trustDay), false)...)
	// one of two merged pull requests is linked to a deployment
	w.create(
		prMetric("github:GithubPullRequest:2:1", "TrustOk", func(m *crossdomain.ProjectPrMetric) {
			m.PrMergedDate, m.PrDeployedDate, m.DeploymentCommitId = ptrTime(ago(trustDay)), ptrTime(ago(trustDay-60)), "jenkins:Deploy:2:1"
		}),
		prMetric("github:GithubPullRequest:2:2", "TrustOk", func(m *crossdomain.ProjectPrMetric) { m.PrMergedDate = ptrTime(ago(trustDay)) }),
	)
	// four of five pipelines carry a queue time
	queued := 5.0
	for i, id := range []string{"1", "2", "3", "4", "5"} {
		var q *float64
		if i < 4 {
			q = &queued
		}
		w.create(trustPipeline("jenkins:Pipeline:3:"+id, ago(trustDay), q))
	}
	// ten prompts: eight match the repo, two the connection, nine have a known email
	for i := 0; i < 8; i++ {
		w.trustPrompts(trustPrompt("p"+string(rune('a'+i)), ago(3*trustDay), "dev@example.test", url, 0))
	}
	w.trustPrompts(
		trustPrompt("pi", ago(3*trustDay), "dev@example.test", "", 7),
		trustPrompt("pj", ago(2*trustDay), "ghost@example.test", "", 7),
	)
	w.mapSonar("TrustOk", "sonar:SonarqubeProject:1:p", at(ago(7*trustDay)))

	requireChecks(t, trustRows(t, svc, "TrustOk"), map[models.DataTrustCheck]wantCheck{
		models.DataTrustGitCommitsFreshness:    {status: "ok", value: ptr(2), seen: true},
		models.DataTrustPullRequestsFreshness:  {status: "ok", value: ptr(1), seen: true},
		models.DataTrustIssueChangelogsPresent: {status: "ok", value: ptr(0.8), sample: 5},
		models.DataTrustPrDeploymentLink:       {status: "ok", value: ptr(0.5), sample: 2},
		models.DataTrustClaudeIdentityJoin:     {status: "ok", value: ptr(0.9), sample: 10},
		models.DataTrustCiQueueTime:            {status: "ok", value: ptr(0.8), sample: 5},
		models.DataTrustOtelRepoAttribution:    {status: "ok", value: ptr(0.8), sample: 10},
		models.DataTrustClaudeEventsLanded:     {status: "ok", value: ptr(2), sample: 10, seen: true},
		models.DataTrustRepoScopeCoverage:      {status: "ok", value: ptr(1), sample: 1},
		models.DataTrustSonarFreshness:         {status: "ok", value: ptr(7), sample: 1, seen: true},
		models.DataTrustProductionDeployments:  {status: "ok", value: ptr(2), sample: 2, seen: true},
		models.DataTrustCiOnPrCommits:          {status: "ok", value: ptr(0.8), sample: 5},
		models.DataTrustReviewData:             {status: "ok", value: ptr(0.6), sample: 5},
	})
}

func TestDataTrustChecksPartialStaleAndDead(t *testing.T) {
	w := newWorld(t)
	svc := w.trustProject("TrustMid")
	const url = "https://github.com/acme/api"
	const second = "github:GithubRepo:1:102"
	w.create(
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: second}, Name: "acme/web", Url: "https://github.com/acme/web"},
		&crossdomain.ProjectMapping{ProjectName: "TrustMid", Table: "repos", RowId: second},
		&otelConnectionProject{ID: 1, ConnectionId: 7, ProjectName: "TrustMid"},
		&crossdomain.Account{DomainEntity: domainlayer.DomainEntity{Id: "acct:dev"}, Email: "dev@example.test"},
	)
	// the newest commit is exactly 14 days old, the newest pull request a minute older
	w.create(commitRows("sha-1", landingRepo, "alice", "alice@example.test", ago(14*trustDay))...)
	w.create(actionPR("t1", ago(14*trustDay+1), func(p *code.PullRequest) { p.CreatedDate = at(ago(30 * trustDay)) }))
	// three merged pull requests: one has a CI run and one has a comment; a deployment exactly 28 days old still counts
	w.trustCiPr("t2", 14*trustDay+2, false, "")
	w.trustCiPr("t3", 14*trustDay+3, false, "")
	w.create(&code.PullRequestCommit{PullRequestId: prID("t1"), CommitSha: "ci-t1", CommitAuthoredDate: at(ago(14*trustDay + 60))}, &devops.CiCDPipelineCommit{PipelineId: "jenkins:Pipeline:3:1", CommitSha: "ci-t1"})
	w.create(review("rv1", "t1", actionReviewer, ago(14*trustDay+30)))
	w.create(
		landingDeployment("jenkins:Deploy:3:1", "sha-1", "production", "SUCCESS", ago(28*trustDay)),
		landingDeployment("jenkins:Deploy:3:2", "sha-2", "production", "SUCCESS", ago(28*trustDay+1)),
	)
	for i, key := range []string{"1", "2", "3", "4", "5"} {
		w.create(trustIssue(key, ago(trustDay), i < 1)...)
	}
	w.create(
		prMetric("github:GithubPullRequest:2:1", "TrustMid", func(m *crossdomain.ProjectPrMetric) {
			m.PrMergedDate, m.PrDeployedDate, m.DeploymentCommitId = ptrTime(ago(trustDay)), ptrTime(ago(trustDay-60)), "jenkins:Deploy:2:1"
		}),
		prMetric("github:GithubPullRequest:2:2", "TrustMid", func(m *crossdomain.ProjectPrMetric) { m.PrMergedDate = ptrTime(ago(trustDay)) }),
		prMetric("github:GithubPullRequest:2:3", "TrustMid", func(m *crossdomain.ProjectPrMetric) { m.PrMergedDate = ptrTime(ago(trustDay)) }),
	)
	queued := 5.0
	for i, id := range []string{"1", "2", "3", "4", "5"} {
		var q *float64
		if i < 2 {
			q = &queued
		}
		w.create(trustPipeline("jenkins:Pipeline:3:"+id, ago(trustDay), q))
	}
	w.trustPrompts(
		trustPrompt("pa", ago(3*trustDay), "dev@example.test", url, 0),
		trustPrompt("pb", ago(3*trustDay), "ghost@example.test", "", 7),
	)
	w.mapSonar("TrustMid", "sonar:SonarqubeProject:1:p", at(ago(30*trustDay)))

	requireChecks(t, trustRows(t, svc, "TrustMid"), map[models.DataTrustCheck]wantCheck{
		models.DataTrustGitCommitsFreshness:    {status: "stale", value: ptr(14), seen: true},
		models.DataTrustPullRequestsFreshness:  {status: "dead", value: ptr(14 + 1.0/1440), seen: true},
		models.DataTrustIssueChangelogsPresent: {status: "partial", value: ptr(0.2), sample: 5},
		models.DataTrustPrDeploymentLink:       {status: "partial", value: ptr(1.0 / 3), sample: 3},
		models.DataTrustClaudeIdentityJoin:     {status: "partial", value: ptr(0.5), sample: 2},
		models.DataTrustCiQueueTime:            {status: "partial", value: ptr(0.4), sample: 5, note: models.DataTrustNoteExpectedWithoutAws},
		models.DataTrustOtelRepoAttribution:    {status: "partial", value: ptr(0.5), sample: 2},
		models.DataTrustClaudeEventsLanded:     {status: "stale", value: ptr(3), sample: 2, seen: true},
		models.DataTrustRepoScopeCoverage:      {status: "partial", value: ptr(0.5), sample: 2},
		models.DataTrustSonarFreshness:         {status: "stale", value: ptr(30), sample: 1, seen: true},
		models.DataTrustProductionDeployments:  {status: "ok", value: ptr(1), sample: 1, seen: true},
		models.DataTrustCiOnPrCommits:          {status: "partial", value: ptr(1.0 / 3), sample: 3},
		models.DataTrustReviewData:             {status: "partial", value: ptr(1.0 / 3), sample: 3},
	})
}

func TestDataTrustChecksMissingAndDead(t *testing.T) {
	w := newWorld(t)
	svc := w.trustProject("TrustNone")
	// two recently updated issues without a changelog, and a prompt too old for the 28 day checks
	w.create(trustIssue("1", ago(trustDay), false)...)
	w.create(trustIssue("2", ago(trustDay), false)...)
	w.trustPrompts(trustPrompt("pa", ago(40*trustDay), "dev@example.test", "https://github.com/acme/api", 0))
	rows := trustRows(t, svc, "TrustNone")
	requireChecks(t, rows, map[models.DataTrustCheck]wantCheck{
		models.DataTrustGitCommitsFreshness:    {status: "missing"},
		models.DataTrustPullRequestsFreshness:  {status: "missing"},
		models.DataTrustIssueChangelogsPresent: {status: "missing", value: ptr(0), sample: 2},
		models.DataTrustPrDeploymentLink:       {status: "missing"},
		models.DataTrustClaudeIdentityJoin:     {status: "missing"},
		models.DataTrustCiQueueTime:            {status: "missing", note: models.DataTrustNoteExpectedWithoutAws},
		models.DataTrustOtelRepoAttribution:    {status: "missing"},
		models.DataTrustClaudeEventsLanded:     {status: "dead", value: ptr(40), sample: 1, seen: true},
		models.DataTrustRepoScopeCoverage:      {status: "missing", value: ptr(0), sample: 1},
		models.DataTrustSonarFreshness:         {status: "missing"},
		models.DataTrustProductionDeployments:  {status: "missing", value: ptr(0)},
		models.DataTrustCiOnPrCommits:          {status: "missing"},
		models.DataTrustReviewData:             {status: "missing"},
	})
}

func TestDataTrustCiOnPrCommitsCountsOldRuns(t *testing.T) {
	w := newWorld(t)
	svc := w.trustProject("TrustOldCi")
	// the only run for this merged pull request finished 80 days ago, outside the old 58 day window
	w.trustCiPr("o1", trustDay, true, "jenkins:Pipeline:3:1")
	w.create(trustPipeline("jenkins:Pipeline:3:1", ago(80*trustDay), nil))
	rows := trustRows(t, svc, "TrustOldCi")
	var got models.DataTrustCheckRow
	for _, row := range rows {
		if row.Check == models.DataTrustCiOnPrCommits {
			got = row
		}
	}
	require.Equal(t, models.DataTrustStatus("ok"), got.Status)
	requireFloatPtr(t, ptr(1), got.Value, "value")
	require.Equal(t, int64(1), got.Sample)
}

func TestLandingAiAttribution(t *testing.T) {
	w := newWorld(t)
	w.landingProject("Attr")
	const other = "github:GithubRepo:1:201"
	w.create(
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: other}, Name: "acme/other", Url: "https://github.com/acme/other"},
		&crossdomain.ProjectMapping{ProjectName: "Other2", Table: "repos", RowId: other},
		&otelConnectionProject{ID: 1, ConnectionId: 7, ProjectName: "Attr"},
		&otelConnectionProject{ID: 2, ConnectionId: 9, ProjectName: "Other2"},
		&otelConnectionProject{ID: 3, ConnectionId: 8, ProjectName: "Attr"},
		&otelConnectionProject{ID: 4, ConnectionId: 8, ProjectName: "Other2"},
	)
	svc := w.insightsAt(fixedNow)
	const mine, theirs = "https://github.com/acme/api", "https://github.com/acme/other"
	w.trustPrompts(
		trustPrompt("p1", ago(trustDay), "", mine, 0),
		trustPrompt("p2", ago(trustDay), "", mine+".git", 0),
		trustPrompt("p3", ago(trustDay), "", "", 7),
		trustPrompt("p4", ago(trustDay), "", theirs, 0),
		trustPrompt("p5", ago(trustDay), "", theirs, 7),
		trustPrompt("p6", ago(trustDay), "", "", 9),
		trustPrompt("p7", ago(trustDay), "", "", 8),
		trustPrompt("p8", ago(trustDay), "", "https://github.com/acme/unmapped", 7),
		trustPrompt("p9", ago(29*trustDay), "", mine, 0),
		trustPrompt("p10", ago(trustDay), "", "", 0),
	)
	resp, err := svc.DataTrust(context.Background(), service.Caller{Admin: true}, "Attr")
	require.NoError(t, err)
	require.Equal(t, models.DataTrustPartOk, resp.Attribution.Part)
	require.Equal(t, models.AiAttributionRow{ByRepo: 2, ByConnection: 2, Attributed: 4, OrgPrompts: 9, OrgAttributed: 7}, resp.Attribution.Row)
}

func TestLandingBranchProtection(t *testing.T) {
	w := newWorld(t)
	w.landingProject("Prot")
	svc := w.insightsAt(fixedNow)
	const reviewer2, reviewer4 = "github:GithubAccount:1:2", "github:GithubAccount:1:4"
	w.create(&crossdomain.Account{DomainEntity: domainlayer.DomainEntity{Id: actionBot}, UserName: "ci[bot]"})
	// cm1 is a direct push, cm2 belongs to a pull request, cm3 is a merge commit, cm4 is a bot's, cm5 is too old
	w.create(commitRows("cm1", landingRepo, "alice", "alice@example.test", ago(5*trustDay))...)
	w.create(commitRows("cm2", landingRepo, "alice", "alice@example.test", ago(5*trustDay))...)
	w.create(commitRows("cm3", landingRepo, "alice", "alice@example.test", ago(5*trustDay))...)
	w.create(commitRows("cm4", landingRepo, "dep[bot]", "dep[bot]@example.test", ago(5*trustDay))...)
	w.create(commitRows("cm5", landingRepo, "alice", "alice@example.test", ago(40*trustDay))...)
	w.create(&code.PullRequestCommit{PullRequestId: prID("q1"), CommitSha: "cm2", CommitAuthoredDate: at(ago(5 * trustDay))})
	merged := ago(2 * trustDay)
	w.create(
		actionPR("q0", merged, nil), actionPR("q1", merged, nil), actionPR("q2", merged, nil), actionPR("q3", merged, nil), actionPR("q4", merged, nil),
		actionPR("q5", ago(30*trustDay), nil),
		actionPR("q6", merged, func(p *code.PullRequest) { p.MergeCommitSha = "cm3" }),
		prComment("a0", prID("q0"), reviewer2, "REVIEW", "COMMENTED", ago(3*trustDay)),
		prComment("a1", prID("q1"), reviewer2, "REVIEW", "APPROVED", ago(3*trustDay)),
		prComment("a2", prID("q2"), reviewer2, "REVIEW", "APPROVED", ago(3*trustDay)),
		prComment("a3", prID("q2"), reviewer2, "REVIEW", "APPROVED", ago(3*trustDay-10)),
		prComment("a4", prID("q2"), reviewer4, "REVIEW", "APPROVED", ago(3*trustDay)),
		prComment("a5", prID("q3"), actionAuthor, "REVIEW", "APPROVED", ago(3*trustDay)),
		prComment("a6", prID("q3"), actionBot, "REVIEW", "APPROVED", ago(3*trustDay)),
		prComment("a7", prID("q4"), reviewer2, "REVIEW", "APPROVED", ago(trustDay)),
		prComment("a8", prID("q6"), reviewer2, "REVIEW", "APPROVED", ago(3*trustDay)),
		prComment("a9", prID("q6"), reviewer4, "REVIEW", "APPROVED", ago(3*trustDay)),
		prComment("a10", prID("q6"), "github:GithubAccount:1:5", "REVIEW", "APPROVED", ago(3*trustDay)),
	)
	resp, err := svc.DataTrust(context.Background(), service.Caller{Admin: true}, "Prot")
	require.NoError(t, err)
	require.Equal(t, models.DataTrustPartOk, resp.Protection.Part)
	require.Equal(t, int64(1), resp.Protection.Row.DirectPushes)
	require.Equal(t, int64(6), resp.Protection.Row.MergedPrs)
	require.Equal(t, int64(3), resp.Protection.Row.MergedWithoutApproval)
	requireFloatPtr(t, ptr(6.0/6), resp.Protection.Row.MeanApprovers, "mean approvers")
}

func TestLandingBranchProtectionWithoutMergedPrs(t *testing.T) {
	w := newWorld(t)
	w.landingProject("ProtEmpty")
	svc := w.insightsAt(fixedNow)
	resp, err := svc.DataTrust(context.Background(), service.Caller{Admin: true}, "ProtEmpty")
	require.NoError(t, err)
	require.Equal(t, models.DataTrustPartOk, resp.Protection.Part)
	require.Equal(t, models.BranchProtectionRow{}, resp.Protection.Row)
}

func TestLandingBranchProtectionCountsDirectPushesLikeHealth(t *testing.T) {
	w := newWorld(t)
	w.landingProject("Prot")
	svc := w.insightsAt(fixedNow)
	daysAgo := func(n int) string { return ago(n * trustDay) }
	// a squash commit, a rebased pull request commit and a GitLab bot commit are not direct pushes, h3 is
	w.create(
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "gitlab:GitlabMergeRequest:1:5"}, BaseRepoId: landingRepo, CreatedDate: at(daysAgo(9)), MergedDate: ptrTime(daysAgo(5)), MergeCommitSha: "m1"},
		&gitlabMergeRequest{ConnectionId: 1, GitlabId: 5, SquashCommitSha: "s1"},
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "rb1"}, BaseRepoId: landingRepo, CreatedDate: at(daysAgo(9)), MergedDate: ptrTime(daysAgo(5)), MergeCommitSha: "r3"},
		&code.PullRequestCommit{PullRequestId: "rb1", CommitSha: "ra", CommitAuthorEmail: "A@example.test", CommitAuthoredDate: at(daysAgo(6))},
	)
	w.create(commitRows("m1", landingRepo, "dev", "dev@example.test", daysAgo(5))...)
	w.create(commitRows("s1", landingRepo, "dev", "dev@example.test", ago(5*trustDay+60))...)
	w.create(commitRows("r1", landingRepo, "a", "a@example.test", daysAgo(6))...)
	w.create(commitRows("h2", landingRepo, "Release Helper", "project_304_bot_abc@noreply.example.test", daysAgo(6))...)
	w.create(commitRows("h3", landingRepo, "alice", "alice@example.test", daysAgo(3))...)

	resp, err := svc.DataTrust(context.Background(), service.Caller{Admin: true}, "Prot")
	require.NoError(t, err)
	require.Equal(t, models.DataTrustPartOk, resp.Protection.Part)
	health := w.runMetric(models.MetricDirectPushShare, "Prot", 28, fixedNow)
	require.NotNil(t, health.Numerator)
	require.Equal(t, int64(1), resp.Protection.Row.DirectPushes)
	require.Equal(t, int64(*health.Numerator), resp.Protection.Row.DirectPushes)
}

// publicRunner lets the query endpoint run an internal query.
type publicRunner struct{ service.Runner }

func (r publicRunner) Spec() service.Spec {
	spec := r.Runner.Spec()
	spec.Internal = false
	return spec
}

func TestEveryMultiProjectQueryRunsWithTwoProjects(t *testing.T) {
	w := newWorld(t)
	w.landingProject("MultiA")
	w.seedNamedProjects("MultiB")
	w.create(&crossdomain.ProjectMapping{ProjectName: "MultiB", Table: "repos", RowId: landingRepo})
	runners := service.DefaultQueries()
	for i, runner := range runners {
		runners[i] = publicRunner{runner}
	}
	svc := w.serviceWith(runners...)
	for _, runner := range runners {
		spec := runner.Spec()
		t.Run(string(spec.ID), func(t *testing.T) {
			_, err := svc.RunQuery(context.Background(), service.Caller{Admin: true}, models.QueryRequest{Query: spec.ID, Projects: []string{"MultiA", "MultiB"}, Params: sampleParams(spec)})
			if err != nil && err.GetType().GetHttpCode() == http.StatusBadRequest {
				t.Skip("needs exactly one project")
			}
			require.NoError(t, err)
		})
	}
}
