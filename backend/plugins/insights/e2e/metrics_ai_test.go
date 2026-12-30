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
	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/models/domainlayer/devops"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
)

func (w *world) flushAiTables() {
	w.flushFragmentTables()
	w.flushCiFlowTables()
	for _, table := range []dal.Tabler{&ai.AiPromptTool{}, &ai.AiCommit{}, &ai.AiPrompt{}, &code.Repo{}, &otelConnectionProject{}} {
		w.tester.FlushTabler(table)
	}
}

type promptSpec struct {
	id, session, started, email string
	conn                        uint64
	url                         string
	input, cacheRead, cacheNew  int64
	cost                        string
}

func promptRow(p promptSpec) *ai.AiPrompt {
	row := &ai.AiPrompt{
		DomainEntity: domainlayer.DomainEntity{Id: p.id}, Provider: "claude", SourceType: "otel", SourceConnectionId: p.conn,
		SessionId: p.session, UserEmail: p.email, StartedAt: at(p.started), EndedAt: at(p.started),
		InputTokens: p.input, CacheReadTokens: p.cacheRead, CacheCreationTokens: p.cacheNew, EstimatedCostUsd: p.cost,
	}
	if p.url != "" {
		url := p.url
		row.RepositoryUrl = &url
	}
	return row
}

func toolRow(id, prompt, tool, server string, accepted, rejected, calls, failures int64) *ai.AiPromptTool {
	return &ai.AiPromptTool{
		DomainEntity: domainlayer.DomainEntity{Id: id}, AiPromptId: prompt, StartedAt: at("2026-11-20 10:00"), ToolName: tool, McpServerName: server,
		UserAcceptCount: accepted, UserRejectCount: rejected, CallCount: calls, FailureCount: failures,
	}
}

func titledPR(id, title, author, merged string) *code.PullRequest {
	row := mergedPR(id, "repo-1", author, "2026-11-01 00:00", merged, 10)
	row.Title = title
	return row
}

func metricRow(id, firstCommit, merged, deployment string) *crossdomain.ProjectPrMetric {
	return &crossdomain.ProjectPrMetric{
		DomainEntity: domainlayer.DomainEntity{Id: id}, ProjectName: "p1", FirstCommitAuthoredDate: ptrTime(firstCommit),
		PrMergedDate: ptrTime(merged), DeploymentCommitId: deployment,
	}
}

func prCommit(pr, sha, email, when string) []interface{} {
	name := email
	return []interface{}{
		&code.Commit{Sha: sha, AuthorName: name, AuthorEmail: email, AuthoredDate: at(when), CommittedDate: at(when)},
		&code.PullRequestCommit{PullRequestId: pr, CommitSha: sha, CommitAuthorEmail: email, CommitAuthoredDate: at(when)},
	}
}

// aiFixture is p1 with eight merged pull requests, two of them AI, and four attributed prompts.
func (w *world) aiFixture() {
	w.flushAiTables()
	rows := []interface{}{
		botAccount(),
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: "repo-1"}, Url: "https://github.com/acme/api"},
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: "repo-2"}, Url: "https://github.com/acme/other"},
		&otelConnectionProject{ID: 1, ConnectionId: 1, ProjectName: "p1"},
		&otelConnectionProject{ID: 2, ConnectionId: 2, ProjectName: "p2"},
	}
	// four prompts of p1: two in its repository, one in an unknown repository and one without a URL; the rest are not its own
	rows = append(rows,
		promptRow(promptSpec{"pa", "s-1", "2026-11-20 10:00", "Dev1@Example.test", 1, "https://github.com/acme/api", 100, 700, 200, "2.0"}),
		promptRow(promptSpec{"pb", "s-1", "2026-11-21 10:00", "dev1@example.test", 1, "https://github.com/acme/api.git", 100, 300, 0, "1.0"}),
		promptRow(promptSpec{"pc", "s-2", "2026-11-22 10:00", "dev2@example.test", 1, "https://github.com/acme/unknown", 100, 100, 0, "1.5"}),
		promptRow(promptSpec{"pg", "s-3", "2026-11-23 10:00", "dev2@example.test", 1, "", 0, 0, 0, "0.5"}),
		promptRow(promptSpec{"pd", "s-4", "2026-11-22 10:00", "other@example.test", 2, "https://github.com/acme/other", 900, 900, 900, "9.0"}),
		promptRow(promptSpec{"pe", "s-5", "2026-10-01 10:00", "dev3@example.test", 1, "https://github.com/acme/api", 900, 900, 900, "9.0"}),
		toolRow("ta", "pa", "Edit", "", 8, 2, 10, 0), toolRow("tb", "pa", "Write", "", 4, 1, 5, 0),
		toolRow("tc", "pa", "Read", "", 100, 100, 5, 0), toolRow("td", "pa", "search", "srv", 0, 0, 40, 4),
		toolRow("te", "pb", "MultiEdit", "", 3, 2, 5, 0), toolRow("tf", "pb", "search", "srv2", 0, 0, 60, 2),
		toolRow("tg", "pb", "Bash", "", 0, 0, 1000, 500),
		toolRow("th", "pd", "Edit", "", 50, 0, 50, 0), toolRow("ti", "pe", "Edit", "", 50, 0, 50, 0),
	)
	// merged pull requests: m1 and m2 carry AI commits; m3 is followed by a revert, m4 is reverted by title, m5 is a bot's
	rows = append(rows,
		titledPR("m1", "Add feature", "acct:1", "2026-12-01 10:00"),
		titledPR("m2", "Add tests", "acct:1", "2026-11-19 00:00"),
		titledPR("m3", "Add search", "acct:1", "2026-12-03 05:00"),
		titledPR("m4", "Fix cache", "acct:1", "2026-11-20 15:00"),
		titledPR("m5", "Bump deps", "acct:bot", "2026-12-05 01:00"),
		titledPR("m7", "Add docs", "acct:1", "2026-12-06 10:00"),
		titledPR("m8", "Add logs", "acct:1", "2026-12-07 10:00"),
		titledPR("rv1", `Revert "Fix cache"`, "acct:1", "2026-12-05 12:00"),
		metricRow("m1", "2026-12-01 00:00", "2026-12-01 10:00", "d-fail"),
		metricRow("m2", "2026-11-18 04:00", "2026-11-19 00:00", "d-ok"),
		metricRow("m3", "2026-12-03 00:00", "2026-12-03 05:00", "d-rev"),
		metricRow("m4", "2026-11-20 00:00", "2026-11-20 15:00", "d-ok2"),
		metricRow("m5", "2026-12-05 00:00", "2026-12-05 01:00", ""),
		// m1 and m2 shipped AI commits
		&ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac1"}, CommitSha: "sha-ai1", FirstSeenAt: at("2026-12-01 03:00")},
		&ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac2"}, CommitSha: "sha-ai2", FirstSeenAt: at("2026-11-18 11:00")},
	)
	for _, commit := range [][]interface{}{
		prCommit("m1", "sha-ai1", "dev1@example.test", "2026-12-01 02:00"),
		prCommit("m1", "sha-ai1b", "dev1@example.test", "2026-12-01 08:00"),
		prCommit("m2", "sha-ai2", "dev2@example.test", "2026-11-18 10:00"),
		prCommit("m3", "sha-3", "dev3@example.test", "2026-12-03 01:00"),
		prCommit("m3", "sha-3b", "dev3@example.test", "2026-12-03 04:00"),
		prCommit("m3", "sha-3c", "dev3@example.test", "2026-12-03 04:30"),
		prCommit("m3", "sha-3d", "pre-commit-ci[bot]@users.noreply.github.com", "2026-12-03 04:45"),
		prCommit("m4", "sha-4", "dev1@example.test", "2026-11-20 02:00"),
		prCommit("m5", "sha-5", "dependabot[bot]", "2026-12-05 00:00"),
	} {
		rows = append(rows, commit...)
	}
	// reviews: the author's own and a bot's come first and do not count as the first human review
	rows = append(rows,
		prComment("v1", "m1", "acct:1", "REVIEW", "COMMENTED", "2026-12-01 01:00"),
		prComment("v2", "m1", "acct:2", "REVIEW", "APPROVED", "2026-12-01 06:00"),
		prComment("v3", "m2", "acct:2", "REVIEW", "APPROVED", "2026-11-18 20:00"),
		prComment("v4", "m3", "acct:bot", "REVIEW", "APPROVED", "2026-12-03 00:30"),
		prComment("v5", "m3", "acct:2", "REVIEW", "APPROVED", "2026-12-03 03:00"),
		prComment("v6", "m4", "acct:2", "REVIEW", "APPROVED", "2026-11-20 10:00"),
	)
	// deployments: d-ok and d-ok2 are more than a week before any revert
	failed := successfulDeployment("d-fail", "dep-fail", "sha-f", "2026-12-01 10:00")
	failed.Result, failed.OriginalResult = "FAILURE", "FAILURE"
	rows = append(rows,
		failed,
		successfulDeployment("d-ok", "dep-ok", "sha-o", "2026-11-20 10:00"),
		successfulDeployment("d-ok2", "dep-ok2", "sha-o2", "2026-11-21 10:00"),
		successfulDeployment("d-rev", "dep-rev", "sha-r", "2026-12-03 12:00"),
	)
	for _, row := range rows {
		if d, ok := row.(*devops.CicdDeploymentCommit); ok {
			d.RepoId = "repo-1"
		}
	}
	w.create(rows...)
}

func TestAiPrShareAndLeadTimeRatio(t *testing.T) {
	w := newWorld(t)
	w.aiFixture()
	requireRow(t, wantRow{value: ptr(0.25), n: 8, numerator: ptr(2), denominator: ptr(8)}, w.runMetric(models.MetricAiPrShare, "p1", 28, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricAiPrShare, "p3", 28, fixedNow))

	// AI pull requests took 10 and 20 hours; the other three with metrics took 15, 5 and 1, so the medians are 10 and 5
	requireRow(t, wantRow{value: ptr(2), n: 2}, w.runMetric(models.MetricAiLeadTimeRatio, "p1", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricAiLeadTimeRatio, "p3", 28, fixedNow))
}

func TestAiAdoptionPctLeavesOutBots(t *testing.T) {
	w := newWorld(t)
	w.aiFixture()
	// dev1, dev2 and dev3 wrote the pull requests' commits; dev3's only prompt is before the window and the bot's commit is out
	requireRow(t, wantRow{value: ptr(200.0 / 3), n: 3, numerator: ptr(2), denominator: ptr(3)}, w.runMetric(models.MetricAiAdoptionPct, "p1", 28, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricAiAdoptionPct, "p3", 28, fixedNow))
}

func TestAiAdoptionPctTakesAuthorsFromThePullRequestCommits(t *testing.T) {
	w := newWorld(t)
	w.flushAiTables()
	rows := []interface{}{
		botAccount(),
		mergedPR("a1", "repo-1", "acct:1", "2026-11-18 00:00", "2026-12-01 10:00", 10),
		promptRow(promptSpec{id: "pz", session: "s-9", started: "2026-11-20 10:00", email: "bob@example.test", conn: 1, cost: "1.0"}),
		// bob's commit is only a pull request commit, and the gitlab bot adds no author
		&code.PullRequestCommit{PullRequestId: "a1", CommitSha: "sha-bob", CommitAuthorEmail: "Bob@Example.test", CommitAuthoredDate: at("2026-11-30 10:00")},
		&code.PullRequestCommit{PullRequestId: "a1", CommitSha: "sha-bot", CommitAuthorEmail: "project_304_bot_abc@noreply.example.test", CommitAuthoredDate: at("2026-11-30 11:00")},
	}
	rows = append(rows, prCommit("a1", "sha-alice", "alice@example.test", "2026-11-30 09:00")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(50), n: 2, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricAiAdoptionPct, "p1", 28, fixedNow))
}

func TestAiPromptMetrics(t *testing.T) {
	w := newWorld(t)
	w.aiFixture()
	// Edit, Write and MultiEdit: 15 accepted and 5 rejected
	requireRow(t, wantRow{value: ptr(0.75), n: 20, numerator: ptr(15), denominator: ptr(20)}, w.runMetric(models.MetricAiEditAcceptRate, "p1", 28, fixedNow))
	// 6 failures in 100 MCP calls; the Bash row has no server
	requireRow(t, wantRow{value: ptr(0.06), n: 100, numerator: ptr(6), denominator: ptr(100)}, w.runMetric(models.MetricMcpErrorRate, "p1", 28, fixedNow))
	// 1100 cached tokens read of 1600 input, cached and cache creation tokens, over three sessions
	requireRow(t, wantRow{value: ptr(1100.0 / 1600), n: 3, numerator: ptr(1100), denominator: ptr(1600)}, w.runMetric(models.MetricAiCacheHitRatio, "p1", 28, fixedNow))
	// pc is in no known repository, out of the three prompts with a URL; pg reports none and is left out
	requireRow(t, wantRow{value: ptr(1.0 / 3), n: 3, numerator: ptr(1), denominator: ptr(3)}, w.runMetric(models.MetricAiUnmappedRepoShare, "p1", 28, fixedNow))
	// five dollars across eight merged pull requests
	requireRow(t, wantRow{value: ptr(0.625), n: 8}, w.runMetric(models.MetricAiCostPerMergedPr, "p1", 28, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricAiEditAcceptRate, "p3", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricAiCostPerMergedPr, "p3", 28, fixedNow))
}

func TestAiDefectRatio(t *testing.T) {
	w := newWorld(t)
	w.aiFixture()
	w.create(&crossdomain.ProjectMapping{ProjectName: "p1", Table: "repos", RowId: "repo-2"})
	// AI: m1 shipped in a failed deployment, m2 did not, so 1 in 2
	// other: m3 is followed by a revert within 7 days and m4 was reverted by title, so 2 in 6
	requireRow(t, wantRow{value: ptr(1.5), n: 2}, w.runMetric(models.MetricAiDefectRatio, "p1", 28, fixedNow))

	// a revert marks only the latest deployment of its own repository: m7 shipped in an older repo-1 deployment and m8 in a repo-2 one
	older := successfulDeployment("d-mid", "dep-mid", "sha-m", "2026-12-02 10:00")
	older.RepoId = "repo-1"
	other := successfulDeployment("d-other", "dep-other", "sha-x", "2026-12-04 10:00")
	other.RepoId = "repo-2"
	w.create(older, other,
		metricRow("m7", "2026-12-06 00:00", "2026-12-06 10:00", "d-mid"),
		metricRow("m8", "2026-12-07 00:00", "2026-12-07 10:00", "d-other"),
	)
	requireRow(t, wantRow{value: ptr(1.5), n: 2}, w.runMetric(models.MetricAiDefectRatio, "p1", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricAiDefectRatio, "p3", 28, fixedNow))
}

func TestAiDefectRatioMarksTheLatestDeploymentWithNoKnownRepo(t *testing.T) {
	w := newWorld(t)
	w.aiFixture()
	// m2 ships in a deployment that names no repository, the newest one before the revert
	unknown := successfulDeployment("d-unknown", "dep-unknown", "sha-u", "2026-12-04 10:00")
	unknown.RepoId, unknown.RepoUrl = "", ""
	w.create(unknown)
	// d-rev fails, so the revert finds no deployment of its own repo within a week
	failed := successfulDeployment("d-rev", "dep-rev", "sha-r", "2026-12-03 12:00")
	failed.Result, failed.OriginalResult = "FAILURE", "FAILURE"
	require.NoError(t, w.tester.Dal.CreateOrUpdate(failed))
	require.NoError(t, w.tester.Dal.CreateOrUpdate(metricRow("m2", "2026-11-18 04:00", "2026-11-19 00:00", "d-unknown")))
	// AI: 2 in 2; other: 2 in 6
	requireRow(t, wantRow{value: ptr(3), n: 2}, w.runMetric(models.MetricAiDefectRatio, "p1", 28, fixedNow))
}

func TestAiDefectRatioDoesNotMarkANoRepoDeploymentForARevertThatMatchedItsOwnRepo(t *testing.T) {
	w := newWorld(t)
	w.aiFixture()
	// the revert matches d-rev of its own repo, so the later deployment that names no repository is left alone
	unknown := successfulDeployment("d-unknown", "dep-unknown", "sha-u", "2026-12-04 10:00")
	unknown.RepoId, unknown.RepoUrl = "", ""
	w.create(unknown)
	require.NoError(t, w.tester.Dal.CreateOrUpdate(metricRow("m2", "2026-11-18 04:00", "2026-11-19 00:00", "d-unknown")))
	// AI: 1 in 2; other: 2 in 6
	requireRow(t, wantRow{value: ptr(1.5), n: 2}, w.runMetric(models.MetricAiDefectRatio, "p1", 28, fixedNow))
}

func TestAiDefectRatioUsesLinkedIncidents(t *testing.T) {
	w := newWorld(t)
	w.aiFixture()
	w.create(
		cicdDeployment("dep-ok", "2026-11-20 10:00"),
		&crossdomain.ProjectIncidentDeploymentRelationship{DomainEntity: domainlayer.DomainEntity{Id: "inc-1"}, ProjectName: "p1", DeploymentId: "dep-ok"},
	)
	// AI: m2 shipped in the deployment with the incident and m1's CI failure no longer counts, so 1 in 2
	// other: only m4, reverted by title, is defective now that the CI rule is off, so 1 in 6
	requireRow(t, wantRow{value: ptr(3), n: 2}, w.runMetric(models.MetricAiDefectRatio, "p1", 28, fixedNow))
}

func TestAiQualityDeltaSplitsTheReworkRate(t *testing.T) {
	w := newWorld(t)
	w.aiFixture()
	// AI: 1 of 3 commits came after the first human review; other: 2 of 4
	requireRow(t, wantRow{value: ptr(2.0 / 3), n: 2}, w.runMetric(models.MetricAiQualityDelta, "p1", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricAiQualityDelta, "p3", 28, fixedNow))
}

func TestAiDefectRatioMatchesRevertTitlesInTheSameRepository(t *testing.T) {
	w := newWorld(t)
	w.aiFixture()
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "repos", RowId: "repo-2"},
		titledPR("fx", "Fix login bug", "acct:1", "2026-12-02 10:00"),
	)
	// other: m3 and m4 are defective out of seven pull requests now, and the ai side stays at 1 in 2
	requireRow(t, wantRow{value: ptr(1.75), n: 2}, w.runMetric(models.MetricAiDefectRatio, "p1", 28, fixedNow))

	// the same title reverted in another repository of the project, the revert is one more other pull request
	other := mergedPR("rv-other", "repo-2", "acct:1", "2026-11-01 00:00", "2026-12-04 10:00", 10)
	other.Title = `Revert "Fix login bug"`
	w.create(other)
	requireRow(t, wantRow{value: ptr(2.0), n: 2}, w.runMetric(models.MetricAiDefectRatio, "p1", 28, fixedNow))

	// a revert of a longer title in its own repository
	longer := titledPR("rv-longer", `Revert "Fix login bug in admin"`, "acct:1", "2026-12-04 11:00")
	w.create(longer)
	requireRow(t, wantRow{value: ptr(2.25), n: 2}, w.runMetric(models.MetricAiDefectRatio, "p1", 28, fixedNow))

	// the exact revert in its own repository flags it
	exact := titledPR("rv-exact", `Revert "Fix login bug"`, "acct:1", "2026-12-04 12:00")
	w.create(exact)
	requireRow(t, wantRow{value: ptr(0.5 / (3.0 / 10)), n: 2}, w.runMetric(models.MetricAiDefectRatio, "p1", 28, fixedNow))

	// a revert title carrying the pull request's number flags m7: four of eleven other pull requests are defective
	numbered := titledPR("m7", "Add docs", "acct:1", "2026-12-06 10:00")
	numbered.PullRequestKey = 7
	require.NoError(t, w.tester.Dal.CreateOrUpdate(numbered))
	w.create(titledPR("rv-numbered", `Revert "Add docs (#7)"`, "acct:1", "2026-12-06 12:00"))
	requireRow(t, wantRow{value: ptr(0.5 / (4.0 / 11)), n: 2}, w.runMetric(models.MetricAiDefectRatio, "p1", 28, fixedNow))
}
