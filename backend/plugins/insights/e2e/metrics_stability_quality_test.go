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
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
)

func at(day string) time.Time {
	parsed, err := time.Parse("2006-01-02 15:04", day)
	if err != nil {
		panic(err)
	}
	return parsed
}

func ptrTime(day string) *time.Time {
	t := at(day)
	return &t
}

func successfulDeployment(id, deployment, sha, finished string) *devops.CicdDeploymentCommit {
	return &devops.CicdDeploymentCommit{
		DomainEntity: domainlayer.DomainEntity{Id: id}, CicdScopeId: "scope-1", RepoId: "repo-1", CicdDeploymentId: deployment, Result: "SUCCESS",
		Environment: "prod", CommitSha: sha, RepoUrl: "https://example.test/p1",
		TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: at(finished), FinishedDate: ptrTime(finished)},
	}
}

// cicdDeployment is the deployment row that a deployment commit and an incident link point at.
func cicdDeployment(id, finished string) *devops.CICDDeployment {
	return &devops.CICDDeployment{
		DomainEntity: domainlayer.DomainEntity{Id: id}, CicdScopeId: "scope-1", Environment: "prod", Result: "SUCCESS",
		TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: at(finished), FinishedDate: ptrTime(finished)},
	}
}

func (w *world) create(rows ...interface{}) {
	for _, row := range rows {
		require.NoError(w.t, w.tester.Dal.Create(row))
	}
}

func TestPrSizeAndRollbackRate(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	// rv1 and rv2 are the only merges in the window, two lines each
	requireRow(t, wantRow{value: ptr(2), n: 2}, w.runMetric(models.MetricPrSizeLocP50, "p1", 28, fixedNow))
	// none of the five counted successes in 90 days moves to a commit that shipped before
	requireRow(t, wantRow{value: ptr(0), n: 5, numerator: ptr(0), denominator: ptr(5)}, w.runMetric(models.MetricRollbackRate, "p1", 90, fixedNow))

	// d12 goes back to sha-e, which shipped on 20 November
	w.create(successfulDeployment("d12", "dep12", "sha-e", "2026-12-06 10:00"))
	requireRow(t, wantRow{value: ptr(1.0 / 6), n: 6, numerator: ptr(1), denominator: ptr(6)}, w.runMetric(models.MetricRollbackRate, "p1", 90, fixedNow))
}

func TestDeployBatchAndRecovery(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.create(
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "pr1"}, CreatedDate: at("2026-11-01 00:00"), Additions: 90, Deletions: 10},
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "pr2"}, CreatedDate: at("2026-11-01 00:00"), Additions: 150, Deletions: 50},
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "pr3"}, CreatedDate: at("2026-11-01 00:00"), Additions: 50},
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "pr4"}, CreatedDate: at("2026-11-01 00:00"), Additions: 100, Deletions: 50},
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "pr5"}, CreatedDate: at("2026-11-01 00:00"), Additions: 40},
	)
	// d1 ships pr1 and pr2 (300 lines), d3 ships pr3 and pr4 (200), d4 ships pr5 (40)
	requireRow(t, wantRow{value: ptr(200), n: 3}, w.runMetric(models.MetricDeployBatchLocP50, "p1", 28, fixedNow))

	requireRow(t, wantRow{n: 0}, w.runMetric(models.MetricRecoveryHP50, "p1", 90, fixedNow))
	// the next counted success after the failure f1 on 4 December comes six hours later
	w.create(successfulDeployment("d13", "dep13", "sha-i", "2026-12-04 16:00"))
	requireRow(t, wantRow{value: ptr(6), n: 1}, w.runMetric(models.MetricRecoveryHP50, "p1", 90, fixedNow))

	// a linked incident that took 30 hours switches recovery to the native rule
	w.create(
		cicdDeployment("dep1", "2026-12-01 10:00"),
		&crossdomain.ProjectIncidentDeploymentRelationship{DomainEntity: domainlayer.DomainEntity{Id: "inc-1"}, ProjectName: "p1", DeploymentId: "dep1"},
		&ticket.Incident{DomainEntity: domainlayer.DomainEntity{Id: "inc-1"}, CreatedDate: ptrTime("2026-12-02 00:00"), ResolutionDate: ptrTime("2026-12-03 06:00")},
	)
	requireRow(t, wantRow{value: ptr(30), n: 1}, w.runMetric(models.MetricRecoveryHP50, "p1", 90, fixedNow))
}

func TestRecoveryIgnoresIncidentLinksOnLaterDeployments(t *testing.T) {
	w := newWorld(t)
	w.flushMetricTables()
	w.tester.ImportCsvIntoTabler("./metric_tables/project_mapping.csv", &crossdomain.ProjectMapping{})
	failed := successfulDeployment("n1", "dep-n1", "sha-n1", "2026-11-10 10:00")
	failed.Result, failed.OriginalResult = "FAILURE", "FAILURE"
	w.create(failed, successfulDeployment("n2", "dep-n2", "sha-n2", "2026-11-10 16:00"))
	november := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	// the next counted success after the November failure comes six hours later
	requireRow(t, wantRow{value: ptr(6), n: 1}, w.runMetric(models.MetricRecoveryHP50, "p1", 30, november))

	// an incident linked to a December deployment leaves November on the CI rule
	w.create(
		successfulDeployment("dec", "dep-dec", "sha-dec", "2026-12-05 10:00"), cicdDeployment("dep-dec", "2026-12-05 10:00"),
		&crossdomain.ProjectIncidentDeploymentRelationship{DomainEntity: domainlayer.DomainEntity{Id: "inc-dec"}, ProjectName: "p1", DeploymentId: "dep-dec"},
		&ticket.Incident{DomainEntity: domainlayer.DomainEntity{Id: "inc-dec"}, CreatedDate: ptrTime("2026-12-05 11:00"), ResolutionDate: ptrTime("2026-12-06 11:00")},
	)
	requireRow(t, wantRow{value: ptr(6), n: 1}, w.runMetric(models.MetricRecoveryHP50, "p1", 30, november))
}

func TestEscapedDefectRate(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.create(
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "m1"}, CreatedDate: at("2026-11-01 00:00"), BaseRepoId: "repo-1", MergedDate: ptrTime("2026-12-02 00:00")},
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "m2"}, CreatedDate: at("2026-11-01 00:00"), BaseRepoId: "repo-1", MergedDate: ptrTime("2026-12-03 00:00")},
		// bug raised an hour after d1 with a high priority
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "i1"}, Type: "BUG", Priority: "High", CreatedDate: ptrTime("2026-12-01 11:00")},
		// defect carrying the production-bug label
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "i2"}, OriginalType: "Defect", Priority: "Low", CreatedDate: ptrTime("2026-12-02 00:00")},
		// no production signal
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "i3"}, Type: "BUG", Priority: "Low", CreatedDate: ptrTime("2026-12-02 00:00")},
		// not a defect
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "i4"}, Type: "REQUIREMENT", Priority: "High", CreatedDate: ptrTime("2026-12-02 00:00")},
		// no production deployment in the 14 days before it
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "i5"}, Type: "BUG", Priority: "High", CreatedDate: ptrTime("2026-11-12 00:00")},
		&ticket.BoardIssue{BoardId: "board-1", IssueId: "i1"}, &ticket.BoardIssue{BoardId: "board-1", IssueId: "i2"},
		&ticket.BoardIssue{BoardId: "board-1", IssueId: "i3"}, &ticket.BoardIssue{BoardId: "board-1", IssueId: "i4"},
		&ticket.BoardIssue{BoardId: "board-1", IssueId: "i5"},
		&ticket.IssueLabel{IssueId: "i2", LabelName: "Production-Bug"},
	)
	// two defects over the two merged pull requests and rv1 and rv2 from the fixtures
	requireRow(t, wantRow{value: ptr(50), n: 4, numerator: ptr(2), denominator: ptr(4)}, w.runMetric(models.MetricEscapedDefectRate, "p1", 28, fixedNow))

	// p7 merged a pull request but has no production deployment, so there is no rate to report
	w.mapProject7()
	w.create(mergedPR("m7", "repo-7", "acct:1", "2026-11-20 00:00", "2026-12-02 00:00", 10))
	w.create(
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "i6"}, Type: "REQUIREMENT", CreatedDate: ptrTime("2026-12-02 00:00")},
		&ticket.BoardIssue{BoardId: "board-7", IssueId: "i6"},
	)
	requireRow(t, wantRow{n: 1}, w.runMetric(models.MetricEscapedDefectRate, "p7", 28, fixedNow))

	// a production deployment 13 days before the window opens still counts as having a source
	w.create(prodSuccessIn("scope-7", "e1", "sha-e1", "2026-10-29 10:00"))
	requireRow(t, wantRow{value: ptr(0), n: 1, numerator: ptr(0), denominator: ptr(1)}, w.runMetric(models.MetricEscapedDefectRate, "p7", 28, fixedNow))
}

func TestReworkRate(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.create(
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "rw"}, CreatedDate: at("2026-11-01 00:00"), BaseRepoId: "repo-1", AuthorId: "acct:1", MergedDate: ptrTime("2026-12-03 00:00")},
		&crossdomain.Account{DomainEntity: domainlayer.DomainEntity{Id: "acct:bot"}, UserName: "ci[bot]"},
		// the first human review is acct:2 at 10:00; the bot, the author and a plain diff comment don't count
		&code.PullRequestComment{DomainEntity: domainlayer.DomainEntity{Id: "c1"}, PullRequestId: "rw", AccountId: "acct:2", Type: "REVIEW", CreatedDate: at("2026-12-02 10:00")},
		&code.PullRequestComment{DomainEntity: domainlayer.DomainEntity{Id: "c2"}, PullRequestId: "rw", AccountId: "acct:bot", Type: "REVIEW", CreatedDate: at("2026-12-01 10:00")},
		&code.PullRequestComment{DomainEntity: domainlayer.DomainEntity{Id: "c3"}, PullRequestId: "rw", AccountId: "acct:1", Type: "REVIEW", CreatedDate: at("2026-12-01 09:00")},
		&code.PullRequestComment{DomainEntity: domainlayer.DomainEntity{Id: "c4"}, PullRequestId: "rw", AccountId: "acct:3", Type: "DIFF", CreatedDate: at("2026-12-01 08:00")},
		&code.PullRequestCommit{PullRequestId: "rw", CommitSha: "c-1", CommitAuthoredDate: at("2026-11-30 10:00")},
		&code.PullRequestCommit{PullRequestId: "rw", CommitSha: "c-2", CommitAuthoredDate: at("2026-12-01 08:00")},
		&code.PullRequestCommit{PullRequestId: "rw", CommitSha: "c-3", CommitAuthoredDate: at("2026-12-02 11:00")},
		&code.PullRequestCommit{PullRequestId: "rw", CommitSha: "c-4", CommitAuthoredDate: at("2026-12-02 12:00")},
		// a bot's commit after the review is not rework
		&code.PullRequestCommit{PullRequestId: "rw", CommitSha: "c-5", CommitAuthorName: "dependabot[bot]", CommitAuthoredDate: at("2026-12-02 13:00")},
	)
	requireRow(t, wantRow{value: ptr(0.5), n: 4, numerator: ptr(2), denominator: ptr(4)}, w.runMetric(models.MetricReworkRate, "p1", 28, fixedNow))
}

func TestReopenRate(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	change := func(id, issue, from, to, when string) *ticket.IssueChangelogs {
		return &ticket.IssueChangelogs{
			DomainEntity: domainlayer.DomainEntity{Id: id}, IssueId: issue, FieldName: "status",
			OriginalFromValue: from, OriginalToValue: to, CreatedDate: at(when),
		}
	}
	w.create(
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "j1"}, OriginalStatus: "In Progress", ResolutionDate: ptrTime("2026-12-01 00:00")},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "j2"}, OriginalStatus: "Done", ResolutionDate: ptrTime("2026-12-02 00:00")},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "j3"}, OriginalStatus: "Cancelled", ResolutionDate: ptrTime("2026-12-03 00:00")},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "j4"}, OriginalStatus: "Done", ResolutionDate: ptrTime("2026-12-04 00:00")},
		&ticket.BoardIssue{BoardId: "board-1", IssueId: "j1"}, &ticket.BoardIssue{BoardId: "board-1", IssueId: "j2"},
		&ticket.BoardIssue{BoardId: "board-1", IssueId: "j3"}, &ticket.BoardIssue{BoardId: "board-1", IssueId: "j4"},
		// j1 reopens twice and counts once
		change("h1", "j1", "Done", "In Progress", "2026-12-05 00:00"),
		change("h2", "j1", "Closed", "To Do", "2026-12-06 00:00"),
		// done to done, and done to cancelled, are not reopens
		change("h3", "j2", "Done", "Closed", "2026-12-05 00:00"),
		change("h4", "j4", "Done", "Cancelled", "2026-12-05 00:00"),
		// outside the window
		change("h5", "j4", "Done", "In Progress", "2026-10-05 00:00"),
	)
	// j3 is cancelled so three issues are resolved
	requireRow(t, wantRow{value: ptr(1.0 / 3), n: 3, numerator: ptr(1), denominator: ptr(3)}, w.runMetric(models.MetricReopenRate, "p1", 28, fixedNow))
}

func TestReopenRateReadsTheStandardStatus(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	change := func(id, issue, from, to, fromStd, toStd, when string) *ticket.IssueChangelogs {
		row := fieldChange(id, issue, "status", from, to, when)
		row.FromValue, row.ToValue = fromStd, toStd
		return row
	}
	w.create(
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s1"}, OriginalStatus: "In Progress", ResolutionDate: ptrTime("2026-12-01 00:00")},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s2"}, OriginalStatus: "Done", ResolutionDate: ptrTime("2026-12-02 00:00")},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s3"}, OriginalStatus: "Done", ResolutionDate: ptrTime("2026-12-03 00:00")},
		&ticket.BoardIssue{BoardId: "board-7", IssueId: "s1"}, &ticket.BoardIssue{BoardId: "board-7", IssueId: "s2"},
		&ticket.BoardIssue{BoardId: "board-7", IssueId: "s3"},
		// the workflow names are custom but the standard statuses say what happened
		change("g1", "s1", "shipped", "in progress", "DONE", "IN_PROGRESS", "2026-12-05 00:00"),
		change("g2", "s2", "done", "won't do", "DONE", "DONE", "2026-12-05 00:00"),
		// cancelled is filed under done, so picking it up again is not a reopen
		change("g3", "s3", "cancelled", "in progress", "DONE", "IN_PROGRESS", "2026-12-05 00:00"),
	)
	requireRow(t, wantRow{value: ptr(1.0 / 3), n: 3, numerator: ptr(1), denominator: ptr(3)}, w.runMetric(models.MetricReopenRate, "p7", 28, fixedNow))

	// a board whose issues have no status history has nothing to measure
	w.create(
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s4"}, OriginalStatus: "Done", ResolutionDate: ptrTime("2026-12-03 00:00")},
		&crossdomain.ProjectMapping{ProjectName: "p8", Table: "boards", RowId: "board-8"},
		&ticket.BoardIssue{BoardId: "board-8", IssueId: "s4"},
	)
	requireRow(t, wantRow{n: 0}, w.runMetric(models.MetricReopenRate, "p8", 28, fixedNow))
}

func TestReopenRateCountsOnlyBoardsWithStatusHistory(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	reopen := fieldChange("k1", "t1", "status", "Done", "In Progress", "2026-12-05 00:00")
	reopen.FromValue, reopen.ToValue = "DONE", "IN_PROGRESS"
	rows := []interface{}{&crossdomain.ProjectMapping{ProjectName: "p7", Table: "boards", RowId: "board-7b"}, reopen}
	for _, id := range []string{"t1", "t2", "t3", "t4", "t5"} {
		rows = append(rows, &ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: id}, OriginalStatus: "Done", ResolutionDate: ptrTime("2026-12-03 00:00")})
	}
	rows = append(rows, onBoard("board-7", "t1")...)
	rows = append(rows, onBoard("board-7b", "t2", "t3", "t4", "t5")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricReopenRate, "p7", 28, fixedNow))
}

func TestReopenRateHasNoDataBeforeTheFirstStatusChange(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	w.create(
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "t1"}, OriginalStatus: "Done", ResolutionDate: ptrTime("2026-12-03 00:00")},
		&ticket.BoardIssue{BoardId: "board-7", IssueId: "t1"},
		fieldChange("k1", "t1", "status", "Done", "In Progress", "2026-12-20 00:00"),
	)
	requireRow(t, wantRow{n: 0}, w.runMetric(models.MetricReopenRate, "p7", 28, fixedNow))
}

func TestReopenRateReadsRawStatusNamesWhenTheStandardValueIsNotSet(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	reopen := fieldChange("k1", "t1", "status", "closed", "doing", "2026-12-05 00:00")
	reopen.FromValue, reopen.ToValue = "closed", "doing"
	w.create(
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "t1"}, OriginalStatus: "doing", ResolutionDate: ptrTime("2026-12-03 00:00")},
		&ticket.BoardIssue{BoardId: "board-7", IssueId: "t1"},
		reopen,
	)
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricReopenRate, "p7", 28, fixedNow))
}

func TestEscapedDefectRateHasNoDataWithoutBoards(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p9", Table: "cicd_scopes", RowId: "scope-9"},
		&crossdomain.ProjectMapping{ProjectName: "p9", Table: "repos", RowId: "repo-9"},
		prodSuccessIn("scope-9", "e9", "sha-e9", "2026-12-01 10:00"),
		mergedPR("m9", "repo-9", "acct:1", "2026-11-20 00:00", "2026-12-02 00:00", 10),
	)
	requireRow(t, wantRow{n: 1}, w.runMetric(models.MetricEscapedDefectRate, "p9", 28, fixedNow))
}

// escapedDefectWorld is p7 with one production deployment and one merged pull request.
func (w *world) escapedDefectWorld(issues ...*ticket.Issue) {
	w.importThroughputFixtures()
	w.mapProject7()
	w.create(
		prodSuccessIn("scope-7", "e1", "sha-e1", "2026-12-01 10:00"),
		mergedPR("m7", "repo-7", "acct:1", "2026-11-20 00:00", "2026-12-02 00:00", 10),
	)
	for _, issue := range issues {
		w.create(issue, &ticket.BoardIssue{BoardId: "board-7", IssueId: issue.Id})
	}
}

func TestEscapedDefectRateMatchesWholeWords(t *testing.T) {
	w := newWorld(t)
	w.escapedDefectWorld(&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "d1"}, OriginalType: "Debug Task", Priority: "High", CreatedDate: ptrTime("2026-12-02 00:00")})
	requireRow(t, wantRow{value: ptr(0), n: 1, numerator: ptr(0), denominator: ptr(1)}, w.runMetric(models.MetricEscapedDefectRate, "p7", 28, fixedNow))

	// a plural is the word, a longer word is not
	for id, kind := range map[string]string{"d4": "Bugfix task", "d5": "Production Bugs"} {
		w.create(
			&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: id}, OriginalType: kind, Priority: "High", CreatedDate: ptrTime("2026-12-02 00:00")},
			&ticket.BoardIssue{BoardId: "board-7", IssueId: id},
		)
	}
	requireRow(t, wantRow{value: ptr(100), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricEscapedDefectRate, "p7", 28, fixedNow))
}

func TestEscapedDefectRateCountsCriticalAndBlockerBugs(t *testing.T) {
	w := newWorld(t)
	w.escapedDefectWorld(
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "d2"}, Type: "BUG", Priority: "Blocker", CreatedDate: ptrTime("2026-12-02 00:00")},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "d3"}, Type: "BUG", Priority: "Critical", CreatedDate: ptrTime("2026-12-02 00:00")},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "d6"}, Type: "BUG", Priority: "high", CreatedDate: ptrTime("2026-12-02 00:00")},
	)
	requireRow(t, wantRow{value: ptr(300), n: 1, numerator: ptr(3), denominator: ptr(1)}, w.runMetric(models.MetricEscapedDefectRate, "p7", 28, fixedNow))
}

func (w *world) mapProject7() {
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p7", Table: "cicd_scopes", RowId: "scope-7"},
		&crossdomain.ProjectMapping{ProjectName: "p7", Table: "boards", RowId: "board-7"},
		&crossdomain.ProjectMapping{ProjectName: "p7", Table: "repos", RowId: "repo-7"},
	)
}

func prodSuccessIn(scope, id, sha, finished string) *devops.CicdDeploymentCommit {
	row := successfulDeployment(id, "dep-"+id, sha, finished)
	row.CicdScopeId = scope
	return row
}

func TestRollbackRateSeesAShaShippedBeforeTheWindow(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	// window is 11 November 12:00 to 9 December 12:00; sha-x first shipped ten days before it opens
	w.create(
		prodSuccessIn("scope-7", "r1", "sha-x", "2026-11-01 10:00"),
		prodSuccessIn("scope-7", "r2", "sha-y", "2026-11-20 10:00"),
		prodSuccessIn("scope-7", "r3", "sha-x", "2026-11-25 10:00"),
	)
	requireRow(t, wantRow{value: ptr(0.5), n: 2, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricRollbackRate, "p7", 28, fixedNow))
}

func TestEscapedDefectRateSeesADeploymentBeforeTheWindow(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	w.create(
		// the only counted deployment finished three days before the window opens
		prodSuccessIn("scope-7", "e1", "sha-z", "2026-11-08 10:00"),
		&code.PullRequest{DomainEntity: domainlayer.DomainEntity{Id: "m7"}, CreatedDate: at("2026-11-01 00:00"), BaseRepoId: "repo-7", MergedDate: ptrTime("2026-11-20 00:00")},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "i7"}, Type: "BUG", Priority: "High", CreatedDate: ptrTime("2026-11-12 10:00")},
		&ticket.BoardIssue{BoardId: "board-7", IssueId: "i7"},
	)
	requireRow(t, wantRow{value: ptr(100), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricEscapedDefectRate, "p7", 28, fixedNow))
}

func prodRunIn(repo, id, sha, result, finished string) *devops.CicdDeploymentCommit {
	row := prodSuccessIn("scope-7", id, sha, finished)
	row.RepoId, row.Result, row.OriginalResult = repo, result, result
	return row
}

func TestQuickRollbackIsNotFoldedIntoTheEarlierRun(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	// a ships, b fails ten minutes later, a is rolled back to twenty minutes after that, c ships six days later
	w.create(
		prodRunIn("repo-7", "q1", "sha-a", "SUCCESS", "2026-12-01 10:00"),
		prodRunIn("repo-7", "q2", "sha-b", "FAILURE", "2026-12-01 10:10"),
		prodRunIn("repo-7", "q3", "sha-a", "SUCCESS", "2026-12-01 10:30"),
		prodRunIn("repo-7", "q4", "sha-c", "SUCCESS", "2026-12-07 10:00"),
	)
	requireRow(t, wantRow{value: ptr(0.3333), n: 1}, w.runMetric(models.MetricRecoveryHP50, "p7", 28, fixedNow))
	// b never succeeded, so going back to a is a recovery and not a rollback
	requireRow(t, wantRow{value: ptr(0), n: 3, numerator: ptr(0), denominator: ptr(3)}, w.runMetric(models.MetricRollbackRate, "p7", 28, fixedNow))
	requireRow(t, wantRow{value: ptr(3.0 / 28), n: 3, numerator: ptr(3), denominator: ptr(28)}, w.runMetric(models.MetricDeployFreqPerDay, "p7", 28, fixedNow))

	// a plain re-run twenty minutes later with nothing between is still one deployment
	w.create(
		prodRunIn("repo-d", "q5", "sha-d", "SUCCESS", "2026-12-02 10:00"),
		prodRunIn("repo-d", "q6", "sha-d", "SUCCESS", "2026-12-02 10:20"),
	)
	requireRow(t, wantRow{value: ptr(4.0 / 28), n: 4, numerator: ptr(4), denominator: ptr(28)}, w.runMetric(models.MetricDeployFreqPerDay, "p7", 28, fixedNow))
}

// seedMultiRepoReleases ships three releases that each deploy repos r1 and r2 under one deployment id
func (w *world) seedMultiRepoReleases() {
	w.mapProject7()
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p7", Table: "repos", RowId: "r1"},
		&crossdomain.ProjectMapping{ProjectName: "p7", Table: "repos", RowId: "r2"},
	)
	release := func(n, day, sha1, sha2 string) {
		first := prodRunIn("r1", n+"-r1", sha1, "SUCCESS", day+" 10:00")
		second := prodRunIn("r2", n+"-r2", sha2, "SUCCESS", day+" 10:05")
		first.CicdDeploymentId, second.CicdDeploymentId = "rel-"+n, "rel-"+n
		w.create(first, second)
	}
	// the third release redeploys the unchanged r1 commit
	release("1", "2026-12-01", "sha-a1", "sha-b1")
	release("2", "2026-12-03", "sha-a2", "sha-b2")
	release("3", "2026-12-05", "sha-a2", "sha-b3")
}

func TestMultiRepoReleaseCountsOnceForRollbackRate(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.seedMultiRepoReleases()
	requireRow(t, wantRow{value: ptr(0), n: 3, numerator: ptr(0), denominator: ptr(3)}, w.runMetric(models.MetricRollbackRate, "p7", 28, fixedNow))
}

func TestRollbackRateKeepsReposNotMappedToTheProjectApart(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.tester.FlushTabler(&code.Repo{})
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p-unmapped", Table: "cicd_scopes", RowId: "scope-um"},
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: "repo-um-a"}, Url: "https://github.com/acme/um-a"},
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: "repo-um-b"}, Url: "https://github.com/acme/um-b"},
	)
	deploy := func(id, repo, sha, finished string) *devops.CicdDeploymentCommit {
		row := prodSuccessIn("scope-um", id, sha, finished)
		row.RepoId = repo
		return row
	}
	// repo A redeploys its own commit after repo B ships, which is no rollback for either
	w.create(
		deploy("um1", "repo-um-a", "sha-um1", "2026-12-01 10:00"),
		deploy("um2", "repo-um-b", "sha-um2", "2026-12-01 13:00"),
		deploy("um3", "repo-um-a", "sha-um1", "2026-12-01 16:00"),
	)
	requireRow(t, wantRow{value: ptr(0), n: 3, numerator: ptr(0), denominator: ptr(3)}, w.runMetric(models.MetricRollbackRate, "p-unmapped", 28, fixedNow))
}

func TestMultiRepoReleaseIsOneBatch(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	rows := []interface{}{
		&crossdomain.ProjectMapping{ProjectName: "p7", Table: "repos", RowId: "r1"},
		&crossdomain.ProjectMapping{ProjectName: "p7", Table: "repos", RowId: "r2"},
	}
	for _, c := range []struct {
		repo, pr, sha        string
		additions, deletions int
	}{{"r1", "mr-1", "sha-mr1", 10, 2}, {"r2", "mr-2", "sha-mr2", 30, 4}} {
		deploy := prodRunIn(c.repo, "rel-"+c.repo, c.sha, "SUCCESS", "2026-12-01 10:00")
		deploy.CicdDeploymentId = "rel-batch"
		pr := mergedPR(c.pr, c.repo, "acct:1", "2026-11-20 00:00", "2026-11-30 00:00", c.additions)
		pr.Deletions = c.deletions
		rows = append(rows, deploy, pr, &crossdomain.ProjectPrMetric{
			DomainEntity: domainlayer.DomainEntity{Id: c.pr}, ProjectName: "p7", DeploymentCommitId: deploy.Id,
		})
	}
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(46), n: 1}, w.runMetric(models.MetricDeployBatchLocP50, "p7", 28, fixedNow))
}
