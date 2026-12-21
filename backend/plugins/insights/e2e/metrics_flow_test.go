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
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/plugins/insights/models"
)

func flowIssue(id, status, original, assignee string, created string) *ticket.Issue {
	return &ticket.Issue{
		DomainEntity: domainlayer.DomainEntity{Id: id}, Status: status, OriginalStatus: original, AssigneeId: assignee,
		CreatedDate: ptrTime(created), UpdatedDate: ptrTime("2026-01-01 00:00"),
	}
}

func fieldChange(id, issue, field, from, to, when string) *ticket.IssueChangelogs {
	return &ticket.IssueChangelogs{
		DomainEntity: domainlayer.DomainEntity{Id: id}, IssueId: issue, FieldName: field,
		OriginalFromValue: from, OriginalToValue: to, CreatedDate: at(when),
	}
}

func onBoard(board string, issues ...string) []interface{} {
	rows := make([]interface{}, 0, len(issues))
	for _, issue := range issues {
		rows = append(rows, &ticket.BoardIssue{BoardId: board, IssueId: issue})
	}
	return rows
}

func TestPickupTimeP50(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		botAccount(),
		mergedPR("k1", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-05 00:00", 10),
		mergedPR("k2", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-05 00:00", 10),
		mergedPR("k3", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-05 00:00", 10),
		mergedPR("k4", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-05 00:00", 10),
		// k1: a bot comments after an hour and a person after four
		prComment("c1", "k1", "acct:bot", "NORMAL", "", "2026-12-01 01:00"),
		prComment("c2", "k1", "acct:2", "NORMAL", "", "2026-12-01 04:00"),
		prComment("c3", "k2", "acct:2", "DIFF", "", "2026-12-01 10:00"),
		prComment("c4", "k3", "acct:3", "REVIEW", "APPROVED", "2026-12-01 02:00"),
		// k4 only has the author's own comment
		prComment("c5", "k4", "acct:1", "NORMAL", "", "2026-12-01 01:00"),
	)
	requireRow(t, wantRow{value: ptr(4), n: 3}, w.runMetric(models.MetricPickupTimeHP50, "p1", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricPickupTimeHP50, "p2", 28, fixedNow))
}

func TestFlowEfficiencyIsTheMeanOfThePullRequestShares(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	metric := func(id, firstCommit string) *crossdomain.ProjectPrMetric {
		return &crossdomain.ProjectPrMetric{DomainEntity: domainlayer.DomainEntity{Id: id}, ProjectName: "p1", FirstCommitAuthoredDate: ptrTime(firstCommit)}
	}
	w.create(
		botAccount(),
		// f1 took 24 hours: 4 coding and 14 in review, so 75%
		mergedPR("f1", "repo-1", "acct:1", "2026-12-01 04:00", "2026-12-02 00:00", 10),
		prComment("c1", "f1", "acct:bot", "NORMAL", "", "2026-12-01 05:00"),
		prComment("c2", "f1", "acct:2", "NORMAL", "", "2026-12-01 10:00"),
		metric("f1", "2026-12-01 00:00"),
		// f2 took 24 hours: 2 coding and 4 in review, so 25%
		mergedPR("f2", "repo-1", "acct:1", "2026-12-03 02:00", "2026-12-04 00:00", 10),
		prComment("c3", "f2", "acct:2", "DIFF", "", "2026-12-03 20:00"),
		metric("f2", "2026-12-03 00:00"),
		// f3's first commit is after the merge, and f4 has no metrics row
		mergedPR("f3", "repo-1", "acct:1", "2026-12-05 00:00", "2026-12-05 00:00", 10),
		metric("f3", "2026-12-06 00:00"),
		mergedPR("f4", "repo-1", "acct:1", "2026-12-05 00:00", "2026-12-06 00:00", 10),
	)
	requireRow(t, wantRow{value: ptr(50), n: 2}, w.runMetric(models.MetricFlowEfficiencyPct, "p1", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricFlowEfficiencyPct, "p2", 28, fixedNow))
}

func TestFlowEfficiencyCapsEachShareAtOneHundred(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	metric := func(id, firstCommit string) *crossdomain.ProjectPrMetric {
		return &crossdomain.ProjectPrMetric{DomainEntity: domainlayer.DomainEntity{Id: id}, ProjectName: "p1", FirstCommitAuthoredDate: ptrTime(firstCommit)}
	}
	w.create(
		botAccount(),
		// g1 took 24 hours: 4 coding and 14 in review, so 75%
		mergedPR("g1", "repo-1", "acct:1", "2026-12-01 04:00", "2026-12-02 00:00", 10),
		prComment("c1", "g1", "acct:2", "NORMAL", "", "2026-12-01 10:00"),
		metric("g1", "2026-12-01 00:00"),
		// g2's first commit was authored after its first review, so 22 active hours of a 12 hour cycle count as 100%
		mergedPR("g2", "repo-1", "acct:1", "2026-12-05 00:00", "2026-12-06 00:00", 10),
		prComment("c2", "g2", "acct:2", "NORMAL", "", "2026-12-05 02:00"),
		metric("g2", "2026-12-05 12:00"),
	)
	requireRow(t, wantRow{value: ptr(87.5), n: 2}, w.runMetric(models.MetricFlowEfficiencyPct, "p1", 28, fixedNow))
}

func TestWipPerDevIsRebuiltAtTheEnd(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	rows := []interface{}{
		// w1 is in progress from 1 December and done on 8 December; its assignee changes on 7 December
		flowIssue("w1", "DONE", "Done", "acct:2", "2026-11-01 00:00"),
		fieldChange("a1", "w1", "status", "To Do", "In Progress", "2026-12-01 00:00"),
		fieldChange("a2", "w1", "status", "In Progress", "Done", "2026-12-08 00:00"),
		fieldChange("a3", "w1", "assignee", "", "acct:1", "2026-11-02 00:00"),
		fieldChange("a4", "w1", "assignee", "acct:1", "acct:2", "2026-12-07 00:00"),
		// w2 has no status history, and its status is in progress since creation
		flowIssue("w2", "IN_PROGRESS", "In Progress", "acct:1", "2026-11-01 00:00"),
		// w3 was assigned to acct:3 on 1 December
		flowIssue("w3", "IN_PROGRESS", "In Progress", "acct:3", "2026-11-01 00:00"),
		fieldChange("a5", "w3", "status", "To Do", "In Progress", "2026-11-20 00:00"),
		fieldChange("a6", "w3", "assignee", "acct:9", "acct:3", "2026-12-01 00:00"),
		flowIssue("w4", "TODO", "To Do", "acct:4", "2026-11-01 00:00"),
		// w5 is created on 7 December
		flowIssue("w5", "IN_PROGRESS", "In Progress", "acct:4", "2026-12-07 00:00"),
	}
	rows = append(rows, onBoard("board-1", "w1", "w2", "w3", "w4", "w5")...)
	w.create(rows...)

	// on 5 December w1, w2 and w3 are in progress, for acct:1 and acct:3
	requireRow(t, wantRow{value: ptr(1.5), n: 3, numerator: ptr(3), denominator: ptr(2)}, w.runMetric(models.MetricWipPerDev, "p1", 0, at("2026-12-05 12:00")))
	// on 9 December w1 is done and w5 has started, for acct:1, acct:3 and acct:4
	requireRow(t, wantRow{value: ptr(1), n: 3, numerator: ptr(3), denominator: ptr(3)}, w.runMetric(models.MetricWipPerDev, "p1", 0, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricWipPerDev, "p2", 0, fixedNow))
}

func TestAgingWipShareUsesTheProjectThresholdForSmallBoards(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	resolved := func(id string, lead uint, when string) *ticket.Issue {
		issue := flowIssue(id, "DONE", "Done", "acct:9", "2026-06-01 00:00")
		issue.ResolutionDate = ptrTime(when)
		issue.LeadTimeMinutes = &lead
		return issue
	}
	aged := func(id string, minutes int) *ticket.Issue {
		issue := flowIssue(id, "IN_PROGRESS", "In Progress", "acct:1", "2026-06-01 00:00")
		created := fixedNow.Add(-time.Duration(minutes) * time.Minute)
		issue.CreatedDate = &created
		return issue
	}
	rows := []interface{}{
		&crossdomain.ProjectMapping{ProjectName: "p1", Table: "boards", RowId: "board-9"},
		// board-1 resolved two issues, so it uses the project threshold
		resolved("b1", 10000, "2026-12-01 00:00"), resolved("b2", 20000, "2026-12-01 00:00"),
		// board-9 resolved ten issues of 100 to 1000 minutes, and one outside the 180 days
		resolved("old", 99999, "2026-01-01 00:00"),
		aged("a1", 15000), aged("a2", 5000), aged("a3", 950), aged("a4", 500),
	}
	ids := []string{"old"}
	for i := 1; i <= 10; i++ {
		id := "c" + string(rune('a'+i))
		ids = append(ids, id)
		rows = append(rows, resolved(id, uint(i*100), "2026-12-02 00:00"))
	}
	rows = append(rows, onBoard("board-1", "b1", "b2", "a1", "a2")...)
	rows = append(rows, onBoard("board-9", append(ids, "a3", "a4")...)...)
	w.create(rows...)

	// the project p85 is 10000 and board-9's own is 900: a1 and a3 are the aging ones
	requireRow(t, wantRow{value: ptr(0.5), n: 4, numerator: ptr(2), denominator: ptr(4)}, w.runMetric(models.MetricAgingWipShare, "p1", 0, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricAgingWipShare, "p2", 0, fixedNow))
}

func TestNetFlowRatio(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	issue := func(id, created, resolved string) *ticket.Issue {
		row := flowIssue(id, "DONE", "Done", "", created)
		if resolved != "" {
			row.ResolutionDate = ptrTime(resolved)
		}
		return row
	}
	rows := []interface{}{
		// n1 and n2 are created in the window, n3 is created and resolved in it
		issue("n1", "2026-11-20 00:00", ""), issue("n2", "2026-11-21 00:00", ""), issue("n3", "2026-11-22 00:00", "2026-12-01 00:00"),
		// n4 was created earlier and its last update is long ago
		issue("n4", "2026-09-01 00:00", "2026-12-02 00:00"),
		// n5 was resolved before the window, and n6 belongs to no board of p1
		issue("n5", "2026-09-01 00:00", "2026-10-01 00:00"), issue("n6", "2026-11-22 00:00", "2026-12-01 00:00"),
	}
	rows = append(rows, onBoard("board-1", "n1", "n2", "n3", "n4", "n5")...)
	rows = append(rows, onBoard("other-board", "n6")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(1.5), n: 2, numerator: ptr(3), denominator: ptr(2)}, w.runMetric(models.MetricNetFlowRatio, "p1", 28, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricNetFlowRatio, "p3", 28, fixedNow))
}

func TestStgToProdLag(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	ship := func(id, sha, env, when string) interface{} {
		row := successfulDeployment(id, "dep-"+id, sha, when)
		row.Environment = env
		return row
	}
	w.create(
		// sha-x reaches staging on 30 November and qa later, then production 24 hours after the first
		ship("x1", "sha-x", "staging", "2026-11-30 20:00"), ship("x2", "sha-x", "qa", "2026-12-01 08:00"), ship("x3", "sha-x", "prod", "2026-12-01 20:00"),
		ship("y1", "sha-y", "uat", "2026-12-02 00:00"), ship("y2", "sha-y", "prod", "2026-12-02 06:00"),
		ship("v1", "sha-v", "demo", "2026-12-06 00:00"), ship("v2", "sha-v", "prod", "2026-12-06 12:00"),
		// prod-test matches both patterns and is production only, so sha-z has no staging
		ship("z1", "sha-z", "prod-test", "2026-12-03 10:00"), ship("z2", "sha-z", "prod", "2026-12-03 12:00"),
		// sha-w reached staging after production
		ship("w1", "sha-w", "dev", "2026-12-05 00:00"), ship("w2", "sha-w", "prod", "2026-12-04 00:00"),
	)
	// 6, 12 and 24 hours
	requireRow(t, wantRow{value: ptr(12), n: 3}, w.runMetric(models.MetricStgToProdLagH, "p1", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricStgToProdLagH, "p3", 28, fixedNow))
}

func TestReviewRoundsP50(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	commit := func(pr, sha, when string) *code.PullRequestCommit {
		return &code.PullRequestCommit{PullRequestId: pr, CommitSha: sha, CommitAuthoredDate: at(when)}
	}
	w.create(
		botAccount(),
		// v1: two comment and commit cycles make three rounds, and two comments before one commit are one round
		mergedPR("v1", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-06 00:00", 10),
		prComment("c1", "v1", "acct:2", "REVIEW", "CHANGES_REQUESTED", "2026-12-02 00:00"),
		prComment("c1b", "v1", "acct:2", "DIFF", "", "2026-12-02 06:00"),
		commit("v1", "k1", "2026-12-02 12:00"),
		prComment("c2", "v1", "acct:2", "DIFF", "", "2026-12-03 00:00"),
		commit("v1", "k2", "2026-12-03 12:00"),
		// v2: a comment with a commit only before it adds no round
		mergedPR("v2", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-06 00:00", 10),
		commit("v2", "k3", "2026-12-01 12:00"),
		prComment("c3", "v2", "acct:2", "NORMAL", "", "2026-12-02 00:00"),
		// v3: an approval alone, and v4: no comments at all, are not reviewed
		mergedPR("v3", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-06 00:00", 10),
		prComment("c4", "v3", "acct:2", "REVIEW", "APPROVED", "2026-12-02 00:00"),
		commit("v3", "k4", "2026-12-03 00:00"),
		mergedPR("v4", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-06 00:00", 10),
		commit("v4", "k5", "2026-12-03 00:00"),
		// v5: the author's own and a bot's comments are ignored
		mergedPR("v5", "repo-1", "acct:1", "2026-12-01 00:00", "2026-12-06 00:00", 10),
		prComment("c5", "v5", "acct:1", "NORMAL", "", "2026-12-02 00:00"),
		prComment("c6", "v5", "acct:bot", "REVIEW", "CHANGES_REQUESTED", "2026-12-02 00:00"),
		commit("v5", "k6", "2026-12-03 00:00"),
	)
	// v1 has 3 rounds and v2 has 1; v3, v4 and v5 are not reviewed
	requireRow(t, wantRow{value: ptr(2), n: 2}, w.runMetric(models.MetricReviewRoundsP50, "p1", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricReviewRoundsP50, "p2", 28, fixedNow))
}

func TestPickupTimeLeavesOutReviewsAfterTheMerge(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		mergedPR("pa", "repo-1", "acct:1", "2026-11-25 00:00", "2026-12-01 00:00", 10),
		mergedPR("pb", "repo-1", "acct:1", "2026-11-25 00:00", "2026-12-01 00:00", 10),
		prComment("f1", "pa", "acct:2", "REVIEW", "APPROVED", "2026-11-25 04:00"),
		// pb is only reviewed a week after it merged
		prComment("f2", "pb", "acct:2", "REVIEW", "APPROVED", "2026-12-08 00:00"),
	)
	requireRow(t, wantRow{value: ptr(4), n: 1}, w.runMetric(models.MetricPickupTimeHP50, "p1", 28, fixedNow))
}

func TestWipPerDevLeavesOutUnassignedIssues(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	rows := []interface{}{
		flowIssue("u1", "IN_PROGRESS", "In Progress", "acct:1", "2026-11-01 00:00"),
		flowIssue("u2", "IN_PROGRESS", "In Progress", "", "2026-11-01 00:00"),
	}
	rows = append(rows, onBoard("board-1", "u1", "u2")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricWipPerDev, "p1", 0, fixedNow))
}

func TestNetFlowRatioDoesNotCountWontDoAsResolved(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	rows := []interface{}{
		flowIssue("d1", "DONE", "Done", "", "2026-11-20 00:00"),
		flowIssue("d2", "DONE", "Won't Do", "", "2026-11-21 00:00"),
	}
	rows[0].(*ticket.Issue).ResolutionDate = ptrTime("2026-12-01 00:00")
	rows[1].(*ticket.Issue).ResolutionDate = ptrTime("2026-12-01 00:00")
	rows = append(rows, onBoard("board-1", "d1", "d2")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(2), n: 1, numerator: ptr(2), denominator: ptr(1)}, w.runMetric(models.MetricNetFlowRatio, "p1", 28, fixedNow))
}
