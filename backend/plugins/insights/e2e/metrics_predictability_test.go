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
	"math"
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/plugins/insights/models"
)

func (w *world) flushSprintTables() {
	w.flushCiFlowTables()
	for _, table := range []dal.Tabler{&ticket.Sprint{}, &ticket.SprintIssue{}, &ticket.BoardSprint{}} {
		w.tester.FlushTabler(table)
	}
}

func sprintRows(id, board, started, ended string) []interface{} {
	return []interface{}{
		&ticket.Sprint{DomainEntity: domainlayer.DomainEntity{Id: id}, StartedDate: ptrTime(started), EndedDate: ptrTime(ended), CompletedDate: ptrTime(ended)},
		&ticket.BoardSprint{BoardId: board, SprintId: id},
	}
}

func inSprint(sprint string, issues ...string) []interface{} {
	rows := make([]interface{}, 0, len(issues))
	for _, issue := range issues {
		rows = append(rows, &ticket.SprintIssue{SprintId: sprint, IssueId: issue})
	}
	return rows
}

// resolvedIssue is a resolved issue on board-1 with a lead time in minutes.
func resolvedIssue(id, status, resolved string, lead uint) *ticket.Issue {
	issue := flowIssue(id, "DONE", status, "", "2026-01-01 00:00")
	issue.ResolutionDate = ptrTime(resolved)
	issue.LeadTimeMinutes = &lead
	return issue
}

// sprintFixture is one sprint of p1 from 10 to 24 November with changes in the Sprint field.
func (w *world) sprintFixture() {
	w.flushSprintTables()
	issue := func(id, status, resolved string) *ticket.Issue {
		row := flowIssue(id, "DONE", status, "", "2026-10-01 00:00")
		row.ResolutionDate = ptrTime(resolved)
		return row
	}
	rows := []interface{}{
		issue("c1", "Done", "2026-11-20 00:00"),
		issue("c2", "Done", "2026-11-26 00:00"),
		issue("c3", "Done", "2026-11-20 00:00"),
		issue("c4", "Done", "2026-11-20 00:00"),
		issue("c5", "Done", "2026-11-18 00:00"),
		issue("c6", "Cancelled", "2026-11-22 00:00"),
		issue("c7", "Done", "2026-11-23 00:00"),
		issue("c8", "Done", "2026-11-23 00:00"),
		issue("c9", "Done", "2026-07-20 00:00"),
		// c1 is in at the start, c3 joins after it, c4 leaves before it and c5 leaves during it; c6 is in a list of sprints
		fieldChange("h1", "c1", "Sprint", "", "s1", "2026-11-05 00:00"),
		fieldChange("h2", "c3", "Sprint", "", "s1", "2026-11-15 00:00"),
		fieldChange("h3", "c4", "Sprint", "", "s1", "2026-11-02 00:00"),
		fieldChange("h4", "c4", "Sprint", "s1", "", "2026-11-08 00:00"),
		fieldChange("h5", "c5", "Sprint", "", "s1", "2026-11-05 00:00"),
		fieldChange("h6", "c5", "Sprint", "s1", "", "2026-11-15 00:00"),
		fieldChange("h7", "c6", "Sprint", "", "s0, s1", "2026-11-05 00:00"),
		// c7 has a Sprint change, so being in sprint_issues is not enough; c8 has none
		fieldChange("h8", "c7", "Sprint", "", "s2", "2026-11-12 00:00"),
	}
	rows = append(rows, onBoard("board-1", "c1", "c2", "c3", "c4", "c5", "c6", "c7", "c8", "c9")...)
	rows = append(rows, sprintRows("s1", "board-1", "2026-11-10 00:00", "2026-11-24 00:00")...)
	// s0 ended before the window; p2's sprint is on a board p1 does not own
	rows = append(rows, sprintRows("s0", "board-1", "2026-07-01 00:00", "2026-08-01 00:00")...)
	rows = append(rows, &crossdomain.ProjectMapping{ProjectName: "p2", Table: "boards", RowId: "board-2"})
	rows = append(rows, sprintRows("sp2", "board-2", "2026-11-10 00:00", "2026-11-24 00:00")...)
	rows = append(rows, inSprint("s1", "c1", "c2", "c3", "c6", "c7", "c8")...)
	rows = append(rows, inSprint("s0", "c9")...)
	rows = append(rows, inSprint("sp2", "c2")...)
	w.create(rows...)
}

func TestSprintCompletionPctRebuildsTheCommitment(t *testing.T) {
	w := newWorld(t)
	w.sprintFixture()
	// c1, c2, c5, c6 and c8 are committed: c3 joined late, c4 left early, and c7 only changed sprint after the start
	// c1, c5 and c8 are resolved by the end; c2 is resolved after it and c6 is cancelled
	requireRow(t, wantRow{value: ptr(60), n: 1, numerator: ptr(3), denominator: ptr(5)}, w.runMetric(models.MetricSprintCompletionPct, "p1", 90, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricSprintCompletionPct, "p3", 90, fixedNow))
}

func TestScopeChurnCountsAddsAndRemovalsDuringTheSprint(t *testing.T) {
	w := newWorld(t)
	w.sprintFixture()
	// c3 is added and c5 is removed after the start, against a commitment of five
	requireRow(t, wantRow{value: ptr(0.4), n: 1, numerator: ptr(2), denominator: ptr(5)}, w.runMetric(models.MetricScopeChurn, "p1", 90, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricScopeChurn, "p3", 90, fixedNow))
}

func TestScopeChurnCountsAnIssueCreatedIntoARunningSprint(t *testing.T) {
	w := newWorld(t)
	w.sprintFixture()
	rows := []interface{}{flowIssue("c10", "TODO", "To Do", "", "2026-11-12 00:00")}
	rows = append(rows, onBoard("board-1", "c10")...)
	rows = append(rows, inSprint("s1", "c10")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(0.6), n: 1, numerator: ptr(3), denominator: ptr(5)}, w.runMetric(models.MetricScopeChurn, "p1", 90, fixedNow))
}

func TestScopeChurnCountsACreatedIssueCarriedOverAfterTheSprint(t *testing.T) {
	w := newWorld(t)
	w.sprintFixture()
	rows := []interface{}{
		flowIssue("c10", "TODO", "To Do", "", "2026-11-12 00:00"),
		fieldChange("h9", "c10", "Sprint", "s1", "s1, s2", "2026-11-25 00:00"),
	}
	rows = append(rows, onBoard("board-1", "c10")...)
	rows = append(rows, inSprint("s1", "c10")...)
	w.create(rows...)
	// c10 joins c3 and c5 as churn against a commitment of five
	requireRow(t, wantRow{value: ptr(0.6), n: 1, numerator: ptr(3), denominator: ptr(5)}, w.runMetric(models.MetricScopeChurn, "p1", 90, fixedNow))
}

func TestSprintCompletionLeavesOutWorkResolvedBeforeTheStart(t *testing.T) {
	w := newWorld(t)
	w.flushSprintTables()
	rows := sprintRows("k0", "board-1", "2026-10-15 00:00", "2026-10-28 00:00")
	rows = append(rows, sprintRows("k1", "board-1", "2026-11-10 00:00", "2026-11-24 00:00")...)
	rows = append(rows,
		resolvedIssue("e0", "Done", "2026-10-20 00:00", 10),
		resolvedIssue("e1", "Done", "2026-11-05 00:00", 10),
		resolvedIssue("e2", "Done", "2026-11-20 00:00", 10),
	)
	rows = append(rows, onBoard("board-1", "e0", "e1", "e2")...)
	rows = append(rows, inSprint("k0", "e0")...)
	rows = append(rows, inSprint("k1", "e1", "e2")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(200.0 / 3), n: 2, numerator: ptr(2), denominator: ptr(3)}, w.runMetric(models.MetricSprintCompletionPct, "p1", 90, fixedNow))
	// each sprint completed one issue
	requireRow(t, wantRow{value: ptr(1), n: 2}, w.runMetric(models.MetricVelocityStability, "p1", 90, fixedNow))
}

// commitmentWorld is a p1 board with one sprint k1 from 10 to 24 November and the given issues created on the given dates.
func (w *world) commitmentWorld(created map[string]string, extra ...interface{}) {
	w.flushSprintTables()
	var rows []interface{}
	for id, when := range created {
		issue := flowIssue(id, "DONE", "Done", "", when)
		issue.ResolutionDate = ptrTime("2026-11-20 00:00")
		rows = append(rows, issue)
		rows = append(rows, onBoard("board-1", id)...)
		rows = append(rows, inSprint("k1", id)...)
	}
	rows = append(rows, sprintRows("k1", "board-1", "2026-11-10 00:00", "2026-11-24 00:00")...)
	w.create(append(rows, extra...)...)
}

func TestSprintCommitmentKeepsAnIssueRemovedAfterTheStart(t *testing.T) {
	w := newWorld(t)
	// d1 was in the sprint before it started with no earlier change, and left after it
	w.commitmentWorld(map[string]string{"d1": "2026-10-01 00:00"}, fieldChange("e1", "d1", "Sprint", "k1", "", "2026-11-15 00:00"))
	requireRow(t, wantRow{value: ptr(100), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricSprintCompletionPct, "p1", 90, fixedNow))
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricScopeChurn, "p1", 90, fixedNow))
}

func TestSprintCommitmentLeavesOutAnIssueCreatedAfterTheStart(t *testing.T) {
	w := newWorld(t)
	w.commitmentWorld(map[string]string{"d2": "2026-11-12 00:00"})
	requireRow(t, wantRow{n: 1, numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricSprintCompletionPct, "p1", 90, fixedNow))
}

func TestSprintsWithoutACompletedDateAreNotCounted(t *testing.T) {
	w := newWorld(t)
	w.flushSprintTables()
	// k2 was never completed, so its planned end does not count
	rows := sprintRows("k2", "board-1", "2026-11-01 00:00", "2026-11-20 00:00")
	rows[0].(*ticket.Sprint).CompletedDate = nil
	w.create(rows...)
	requireRow(t, wantRow{n: 0, numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricSprintCompletionPct, "p1", 90, fixedNow))
}

func TestVelocityStabilityIsOneMinusTheVariationOfCompletedIssues(t *testing.T) {
	w := newWorld(t)
	w.flushSprintTables()
	rows := []interface{}{
		&crossdomain.ProjectMapping{ProjectName: "p2", Table: "boards", RowId: "board-2"},
	}
	rows = append(rows, sprintRows("v1", "board-1", "2026-10-01 00:00", "2026-10-14 00:00")...)
	rows = append(rows, sprintRows("v2", "board-1", "2026-10-15 00:00", "2026-10-28 00:00")...)
	rows = append(rows, sprintRows("v3", "board-2", "2026-10-15 00:00", "2026-10-28 00:00")...)
	// v1 completes two issues; v2 completes four, and its fifth member is open and its sixth is cancelled
	for i := 1; i <= 2; i++ {
		id := fmt.Sprintf("a%d", i)
		rows = append(rows, resolvedIssue(id, "Done", "2026-10-10 00:00", 10), inSprint("v1", id)[0])
	}
	for i := 1; i <= 4; i++ {
		id := fmt.Sprintf("b%d", i)
		rows = append(rows, resolvedIssue(id, "Done", "2026-10-20 00:00", 10), inSprint("v2", id)[0])
	}
	open := flowIssue("b5", "IN_PROGRESS", "In Progress", "", "2026-10-01 00:00")
	rows = append(rows, open, resolvedIssue("b6", "Cancelled", "2026-10-20 00:00", 10), resolvedIssue("late", "Done", "2026-11-20 00:00", 10))
	rows = append(rows, inSprint("v2", "b5", "b6", "late")...)
	rows = append(rows, resolvedIssue("other", "Done", "2026-10-20 00:00", 10), inSprint("v3", "other")[0])
	// an issue from another project's board in v2 is not p1's work
	rows = append(rows, resolvedIssue("alien", "Done", "2026-10-20 00:00", 10), inSprint("v2", "alien")[0])
	rows = append(rows, onBoard("board-1", "a1", "a2", "b1", "b2", "b3", "b4", "b5", "b6", "late")...)
	rows = append(rows, onBoard("board-2", "other", "alien")...)
	w.create(rows...)

	// 2 and 4 issues: mean 3 and deviation 1
	requireRow(t, wantRow{value: ptr(1 - 1.0/3), n: 2}, w.runMetric(models.MetricVelocityStability, "p1", 90, fixedNow))
	// p2's single sprint has no variation
	requireRow(t, wantRow{value: ptr(1), n: 1}, w.runMetric(models.MetricVelocityStability, "p2", 90, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricVelocityStability, "p3", 90, fixedNow))
}

func TestThroughputStabilityCountsEmptyWeeksAsZero(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	// three issues in each of six of the eight weeks counted back from 9 December; weeks 2 and 7 are empty
	for _, day := range []string{"2026-12-05", "2026-11-28", "2026-11-15", "2026-11-08", "2026-11-01", "2026-10-25"} {
		for i := 1; i <= 3; i++ {
			id := fmt.Sprintf("t-%s-%d", day, i)
			rows = append(rows, resolvedIssue(id, "Done", day+" 12:00", 10))
			rows = append(rows, onBoard("board-1", id)...)
		}
	}
	rows = append(rows,
		// a cancelled issue in an empty week, one before the window and one on another board
		resolvedIssue("t-cancelled", "Cancelled", "2026-11-22 12:00", 10),
		resolvedIssue("t-old", "Done", "2026-10-14 01:00", 10),
		resolvedIssue("t-other", "Done", "2026-12-05 12:00", 10),
		// weeks are 7-day steps back from 12:00: 6 days 18 hours before is week 0, and the window's first day after 12:00 is week 7
		resolvedIssue("t-edge-0", "Done", "2026-12-02 18:00", 10),
		resolvedIssue("t-edge-7", "Done", "2026-10-14 18:00", 10),
	)
	rows = append(rows, onBoard("board-1", "t-cancelled", "t-old", "t-edge-0", "t-edge-7")...)
	rows = append(rows, onBoard("other-board", "t-other")...)
	w.create(rows...)

	// counts 4, 3, 0, 3, 3, 3, 3, 1
	want := 1 - math.Sqrt(1.5)/2.5
	requireRow(t, wantRow{value: ptr(want), n: 7}, w.runMetric(models.MetricThroughputStability, "p1", 56, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricThroughputStability, "p3", 56, fixedNow))
}

func TestSleAttainment(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	// twenty issues resolved before the window with 50 to 1000 minutes make a threshold of 850
	for i := 1; i <= 20; i++ {
		id := fmt.Sprintf("h%d", i)
		rows = append(rows, resolvedIssue(id, "Done", "2026-10-01 00:00", uint(i*50)))
		rows = append(rows, onBoard("board-1", id)...)
	}
	// in the window: 100, 500 and 850 meet it, 1000 does not; one issue has no lead time and one was cancelled
	for id, lead := range map[string]uint{"w1": 100, "w2": 500, "w3": 850, "w4": 1000, "w5": 0} {
		rows = append(rows, resolvedIssue(id, "Done", "2026-12-01 00:00", lead))
		rows = append(rows, onBoard("board-1", id)...)
	}
	rows = append(rows, resolvedIssue("w6", "Cancelled", "2026-12-01 00:00", 50))
	rows = append(rows, onBoard("board-1", "w6")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(0.75), n: 4, numerator: ptr(3), denominator: ptr(4)}, w.runMetric(models.MetricSleAttainment, "p1", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricSleAttainment, "p3", 28, fixedNow))
}

func TestSleAttainmentNeedsTwentyHistoryIssues(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	for i := 1; i <= 19; i++ {
		id := fmt.Sprintf("h%d", i)
		rows = append(rows, resolvedIssue(id, "Done", "2026-10-01 00:00", uint(i*50)))
		rows = append(rows, onBoard("board-1", id)...)
	}
	rows = append(rows, resolvedIssue("w1", "Done", "2026-12-01 00:00", 100))
	rows = append(rows, onBoard("board-1", "w1")...)
	w.create(rows...)
	requireRow(t, wantRow{}, w.runMetric(models.MetricSleAttainment, "p1", 28, fixedNow))
}

func TestDueDateHitRateAllowsOneDayOfGrace(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	due := func(id, status, dueDate, resolved string) *ticket.Issue {
		issue := resolvedIssue(id, status, resolved, 10)
		if dueDate != "" {
			issue.DueDate = ptrTime(dueDate)
		}
		return issue
	}
	w.create(
		// d1 resolves exactly one day after its due date, d2 an hour later, d3 early
		due("d1", "Done", "2026-12-01 00:00", "2026-12-02 00:00"),
		due("d2", "Done", "2026-12-01 00:00", "2026-12-02 01:00"),
		due("d3", "Done", "2026-12-05 00:00", "2026-12-04 00:00"),
		// no due date, cancelled, and outside the window
		due("d4", "Done", "", "2026-12-04 00:00"),
		due("d5", "Cancelled", "2026-12-01 00:00", "2026-12-04 00:00"),
		due("d6", "Done", "2026-10-01 00:00", "2026-10-02 00:00"),
	)
	w.create(onBoard("board-1", "d1", "d2", "d3", "d4", "d5", "d6")...)
	requireRow(t, wantRow{value: ptr(2.0 / 3), n: 3, numerator: ptr(2), denominator: ptr(3)}, w.runMetric(models.MetricDueDateHitRate, "p1", 28, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runMetric(models.MetricDueDateHitRate, "p3", 28, fixedNow))
}

func TestCycleTimeSpread(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	// lead times of 1, 2, 3, 4 and 10 hours; an issue without one and a cancelled issue are out
	for id, lead := range map[string]uint{"x1": 60, "x2": 120, "x3": 180, "x4": 240, "x5": 600, "x6": 0} {
		rows = append(rows, resolvedIssue(id, "Done", "2026-11-20 00:00", lead))
		rows = append(rows, onBoard("board-1", id)...)
	}
	rows = append(rows, resolvedIssue("x7", "Cancelled", "2026-11-20 00:00", 6000))
	rows = append(rows, onBoard("board-1", "x7")...)
	w.create(rows...)
	// p85 is 10 hours and the median is 3
	requireRow(t, wantRow{value: ptr(10.0 / 3), n: 5}, w.runMetric(models.MetricCycleTimeSpread, "p1", 90, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricCycleTimeSpread, "p3", 90, fixedNow))
}
