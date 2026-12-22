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

package repositories

import (
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
)

// AssignedCounts summarizes the issues assigned to an engineer.
type AssignedCounts struct {
	// IssuesResolved, StoryPointsResolved and AvgResolutionHours cover the issues resolved in the window and DONE now.
	IssuesResolved      int64
	StoryPointsResolved float64
	AvgResolutionHours  float64
	// IssuesInProgress and IssuesTodo are the current counts, whatever the window.
	IssuesInProgress int64
	IssuesTodo       int64
}

// IssueTypeRow is the resolved work of one ticket type.
type IssueTypeRow struct {
	IssueType      string
	IssuesResolved int64   `gorm:"column:resolved_count"`
	StoryPoints    float64 `gorm:"column:points_total"`
}

// IssueTeamRow is the resolved work in one DevLake project.
type IssueTeamRow struct {
	Team           string
	IssuesResolved int64   `gorm:"column:resolved_count"`
	StoryPoints    float64 `gorm:"column:points_total"`
}

// IssueMonthRow is the resolved work of one UTC month.
type IssueMonthRow struct {
	Month              string
	IssuesResolved     int64   `gorm:"column:resolved_count"`
	StoryPoints        float64 `gorm:"column:points_total"`
	AvgResolutionHours float64
}

// IssueSizeRow is the resolved work of one story point band: XS, S, M, L, XL or UNSIZED.
type IssueSizeRow struct {
	Size           string
	IssuesResolved int64   `gorm:"column:resolved_count"`
	StoryPoints    float64 `gorm:"column:points_total"`
}

// CycleTimeRow is the cycle time of the issues resolved in one UTC month: how many had one, and their minutes added up.
type CycleTimeRow struct {
	Month   string
	Issues  int64
	Minutes int64
}

// ReopenRow counts the issues of one team, or of one engineer with an empty Team, that were reopened in the window and
// the issues resolved in it. HasHistory is whether any resolved issue has status changes recorded.
type ReopenRow struct {
	Team              string
	ReopenedIssues    int64
	ReopenDenominator int64
	HasHistory        bool
}

// resolvedIn picks the issues resolved in the window [?, ?). An issue counts only while it is DONE: one reopened after
// it was resolved keeps its resolution date, but it is open again. A DONE issue with no resolution date can't be placed
// in a window, so it doesn't count.
const resolvedIn = "(i.status = 'DONE' AND i.resolution_date >= ? AND i.resolution_date < ?)"

// assignedIssues joins the issues to the account they are assigned to.
const assignedIssues = "issues i JOIN accounts a ON a.id = i.assignee_id"

// resolvedByEngineer picks the source's issues assigned to an email and resolved in the window. Params: idLike, email, from, to.
const resolvedByEngineer = "i.id LIKE ? AND LOWER(a.email) = ? AND " + resolvedIn

// doneNames and cancelledNames are the original statuses, lowercased, that end an issue's work and that drop it.
// Same lists as the insights plugin's metrics/fragments/status_lists.sql; change them together.
const (
	doneNames      = "'done', 'closed', 'resolved', 'done - in prod'"
	cancelledNames = "'cancelled', 'canceled', 'invalid', 'won''t do', 'won''t fix', 'duplicate'"
)

// reopenRule picks the status changes that move an issue out of done. Changes with standard statuses on both sides go
// by those, so custom status names don't matter; the others go by the original status names.
const reopenRule = `CASE WHEN COALESCE(c.from_value, '') <> '' AND COALESCE(c.to_value, '') <> ''
	THEN c.from_value = 'DONE' AND c.to_value <> 'DONE'
		AND COALESCE(LOWER(TRIM(c.original_from_value)), '') NOT IN (` + cancelledNames + `)
	ELSE LOWER(TRIM(c.original_from_value)) IN (` + doneNames + `)
		AND LOWER(TRIM(c.original_to_value)) NOT IN (` + doneNames + `, ` + cancelledNames + `) END`

// activeStatus and doneStatus are the same start and end of work as the Cycle Time panel in the Jira High Level Summary
// dashboard, on the issue_status_history rows sh.
const (
	activeStatus = `LOWER(TRIM(sh.original_status)) = 'in progress'
		OR (sh.status = 'IN_PROGRESS' AND LOWER(TRIM(sh.original_status)) NOT IN ('in review', 'ready for qa', 'blocked'))`
	doneStatus = `sh.status = 'DONE' OR LOWER(TRIM(sh.original_status)) = 'done'`
)

// Issues reads one issue tracker's issues from the domain tables: the issues whose ids start with its source, such
// as jira. It is safe for concurrent use.
type Issues struct {
	db     rowsReader
	source string
	idLike string
}

// NewIssues returns a repository that reads source's issues through db. db must not be nil, and source must be a
// lowercase tool name such as jira (SourceJira).
func NewIssues(db rowsReader, source string) (*Issues, errors.Error) {
	if db == nil {
		return nil, errors.Default.New("issues repository: nil db")
	}
	like, err := idLike(source)
	if err != nil {
		return nil, err
	}
	return &Issues{db: db, source: source, idLike: like}, nil
}

// Assigned returns the counts of the issues assigned to email. An engineer with no issues gets zeros.
func (r *Issues) Assigned(email string, from, to time.Time) (AssignedCounts, errors.Error) {
	var rows []AssignedCounts
	if err := r.db.All(&rows,
		dal.Select(`COALESCE(SUM(`+resolvedIn+`), 0) AS issues_resolved,
			COALESCE(SUM(CASE WHEN `+resolvedIn+`
				THEN i.story_point END), 0) AS story_points_resolved,
			COALESCE(SUM(i.status = 'IN_PROGRESS'), 0) AS issues_in_progress,
			COALESCE(SUM(i.status = 'TODO'), 0) AS issues_todo,
			COALESCE(
				AVG(CASE WHEN `+resolvedIn+`
				THEN TIMESTAMPDIFF(MINUTE, i.created_date, i.resolution_date) END), 0
				) / 60 AS avg_resolution_hours`,
			from, to, from, to, from, to),
		dal.From(assignedIssues),
		dal.Where("i.id LIKE ? AND LOWER(a.email) = ?", r.idLike, email),
	); err != nil {
		return AssignedCounts{}, errors.Default.Wrap(err, "read "+r.source+" issues assigned to the engineer")
	}
	return singleRow(rows), nil
}

// Created counts the issues email created in the window.
func (r *Issues) Created(email string, from, to time.Time) (int64, errors.Error) {
	var rows []struct{ IssuesCreated int64 }
	if err := r.db.All(&rows,
		dal.Select("COUNT(*) AS issues_created"),
		dal.From("issues i JOIN accounts a ON a.id = i.creator_id"),
		dal.Where("i.id LIKE ? "+
			"AND LOWER(a.email) = ? "+
			"AND i.created_date >= ? "+
			"AND i.created_date < ?", r.idLike, email, from, to),
	); err != nil {
		return 0, errors.Default.Wrap(err, "read "+r.source+" issues created by the engineer")
	}
	return singleRow(rows).IssuesCreated, nil
}

// ResolvedByType splits the issues assigned to email and resolved in the window by ticket type, sorted by type.
// An issue with no type is UNKNOWN.
func (r *Issues) ResolvedByType(email string, from, to time.Time) ([]IssueTypeRow, errors.Error) {
	var rows []IssueTypeRow
	if err := r.db.All(&rows,
		dal.Select(`COALESCE(NULLIF(i.type, ''), 
			NULLIF(i.original_type, ''), 'UNKNOWN') AS issue_type,
			COUNT(*) AS resolved_count, 
			COALESCE(SUM(i.story_point), 0) AS points_total`),
		dal.From(assignedIssues),
		dal.Where(resolvedByEngineer, r.idLike, email, from, to),
		dal.Groupby("issue_type"),
		dal.Orderby("issue_type"),
	); err != nil {
		return nil, errors.Default.Wrap(err, "read "+r.source+" issues resolved by type")
	}
	return rows, nil
}

// ResolvedByTeam splits the same issues by DevLake project, sorted by project. An issue on several boards of one
// project counts once there.
func (r *Issues) ResolvedByTeam(email string, from, to time.Time) ([]IssueTeamRow, errors.Error) {
	var rows []IssueTeamRow
	if err := r.db.All(&rows,
		dal.Select("t.team AS team,"+
			" COUNT(*) AS resolved_count, "+
			"COALESCE(SUM(t.story_point), 0) AS points_total"),
		dal.From("(SELECT DISTINCT pm.project_name AS team, "+
			"i.id, i.story_point"+
			" FROM "+assignedIssues+
			" JOIN board_issues bi ON bi.issue_id = i.id"+
			" JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'"+
			" WHERE "+resolvedByEngineer+") t",
			r.idLike, email, from, to),
		dal.Groupby("t.team"),
		dal.Orderby("t.team"),
	); err != nil {
		return nil, errors.Default.Wrap(err, "read "+r.source+" issues resolved by team")
	}
	return rows, nil
}

// ResolvedByMonth splits the issues assigned to email and resolved in the window by UTC month, oldest first. Months
// with none are left out.
func (r *Issues) ResolvedByMonth(email string, from, to time.Time) ([]IssueMonthRow, errors.Error) {
	var rows []IssueMonthRow
	if err := r.db.All(&rows,
		dal.Select(`DATE_FORMAT(i.resolution_date, '%Y-%m') AS month,
			COUNT(*) AS resolved_count,
			COALESCE(SUM(i.story_point), 0) AS points_total,
			COALESCE(AVG(TIMESTAMPDIFF(MINUTE, i.created_date, i.resolution_date)), 0) / 60 AS avg_resolution_hours`),
		dal.From(assignedIssues),
		dal.Where(resolvedByEngineer, r.idLike, email, from, to),
		dal.Groupby("month"),
		dal.Orderby("month"),
	); err != nil {
		return nil, errors.Default.Wrap(err, "read "+r.source+" issues resolved by month")
	}
	return rows, nil
}

// ResolvedBySize splits the issues assigned to email and resolved in the window into story point bands, sized ones
// first by their points. A band holds the issues from its lower bound up to the next one: XS from above 0 to under 2,
// S under 5, M under 8, L under 13 and XL from 13. An issue without points is UNSIZED.
func (r *Issues) ResolvedBySize(email string, from, to time.Time) ([]IssueSizeRow, errors.Error) {
	var rows []IssueSizeRow
	if err := r.db.All(&rows,
		dal.Select(`CASE WHEN COALESCE(i.story_point, 0) <= 0 THEN 'UNSIZED'
				WHEN i.story_point < 2 THEN 'XS'
				WHEN i.story_point < 5 THEN 'S'
				WHEN i.story_point < 8 THEN 'M'
				WHEN i.story_point < 13 THEN 'L'
				ELSE 'XL' END AS size,
			COUNT(*) AS resolved_count,
			COALESCE(SUM(i.story_point), 0) AS points_total`),
		dal.From(assignedIssues),
		dal.Where(resolvedByEngineer, r.idLike, email, from, to),
		dal.Groupby("size"),
		dal.Orderby("size = 'UNSIZED', MIN(i.story_point)"),
	); err != nil {
		return nil, errors.Default.Wrap(err, "read "+r.source+" issues resolved by size")
	}
	return rows, nil
}

// CycleTimeByMonth adds up, per UTC month of resolution, the cycle time of the issues assigned to email and resolved
// in the window. It starts at the first in-progress status, where In Review, Ready for QA and Blocked don't count, and
// ends at the start of the latest status, when that status is done. Epics, subtasks, issues without status history,
// issues whose latest status isn't done and issues with no start before the end are left out, as are months with none.
// Window and months go by resolution date, like the other ticket figures; the Jira High Level Summary panel uses the
// time the done status was entered.
func (r *Issues) CycleTimeByMonth(email string, from, to time.Time) ([]CycleTimeRow, errors.Error) {
	var rows []CycleTimeRow
	if err := r.db.All(&rows,
		dal.Select("DATE_FORMAT(t.resolution_date, '%Y-%m') AS month, COUNT(*) AS issues, "+
			"SUM(TIMESTAMPDIFF(MINUTE, t.started, t.finished)) AS minutes"),
		dal.From(`(SELECT h.id, h.resolution_date,
				MIN(CASE WHEN h.active THEN h.start_date END) AS started,
				MAX(CASE WHEN h.latest = 1 AND h.done THEN h.start_date END) AS finished
			FROM (SELECT i.id, i.resolution_date, sh.start_date, (`+activeStatus+`) AS active, (`+doneStatus+`) AS done,
					ROW_NUMBER() OVER (PARTITION BY i.id ORDER BY sh.start_date DESC, (`+doneStatus+`) DESC) AS latest
				FROM `+assignedIssues+` JOIN issue_status_history sh ON sh.issue_id = i.id
				WHERE `+resolvedByEngineer+` AND COALESCE(i.original_type, '') <> 'Epic' AND COALESCE(i.is_subtask, 0) = 0) h
			GROUP BY h.id, h.resolution_date) t`, r.idLike, email, from, to),
		dal.Where("t.finished > t.started"),
		dal.Groupby("month"),
		dal.Orderby("month"),
	); err != nil {
		return nil, errors.Default.Wrap(err, "read "+r.source+" issue cycle time by month")
	}
	return rows, nil
}

// Reopens counts the issues assigned to email that were reopened in the window against those resolved in it, whatever
// their status now. Cancelled issues don't count as resolved.
func (r *Issues) Reopens(email string, from, to time.Time) (ReopenRow, errors.Error) {
	rows, err := r.reopens("SELECT '' AS team, i.id AS issue_id FROM "+assignedIssues+" WHERE i.id LIKE ? AND LOWER(a.email) = ?",
		[]interface{}{r.idLike, email}, from, to)
	if err != nil {
		return ReopenRow{}, err
	}
	return singleRow(rows), nil
}

// TeamReopens does the same for the issues on the boards of each named DevLake project. An issue on several boards of
// one project counts once there. An empty list reads no rows.
func (r *Issues) TeamReopens(teams []string, from, to time.Time) ([]ReopenRow, errors.Error) {
	return r.reopens("SELECT DISTINCT pm.project_name AS team, bi.issue_id FROM project_mapping pm "+
		"JOIN board_issues bi ON bi.board_id = pm.row_id "+
		"WHERE pm.`table` = 'boards' AND bi.issue_id LIKE ? AND pm.project_name IN ?",
		[]interface{}{r.idLike, teams}, from, to)
}

// reopens counts, per team of the (team, issue_id) rows that scope selects, the issues reopened in the window and the
// resolved ones. scopeParams are the scope's parameters.
func (r *Issues) reopens(scope string, scopeParams []interface{}, from, to time.Time) ([]ReopenRow, errors.Error) {
	var rows []ReopenRow
	params := append(append([]interface{}{from, to}, scopeParams...), from, to)
	if err := r.db.All(&rows,
		dal.Select(`s.team,
			COALESCE(SUM(s.reopened), 0) AS reopened_issues,
			COALESCE(SUM(s.resolved), 0) AS reopen_denominator,
			COALESCE(MAX(s.resolved AND EXISTS (SELECT 1 FROM issue_changelogs c
				WHERE c.issue_id = s.issue_id AND c.field_name = 'status')), 0) AS has_history`),
		dal.From(`(SELECT scope.team, i.id AS issue_id, r.issue_id IS NOT NULL AS reopened,
				(i.resolution_date >= ? AND i.resolution_date < ?
					AND COALESCE(LOWER(TRIM(i.original_status)), '') NOT IN (`+cancelledNames+`)) AS resolved
			FROM (`+scope+`) scope JOIN issues i ON i.id = scope.issue_id
			LEFT JOIN (SELECT DISTINCT c.issue_id FROM issue_changelogs c
				WHERE c.field_name = 'status' AND c.created_date >= ? AND c.created_date < ? AND `+reopenRule+`) r
				ON r.issue_id = i.id) s`, params...),
		dal.Groupby("s.team"),
	); err != nil {
		return nil, errors.Default.Wrap(err, "read "+r.source+" reopened issues")
	}
	return rows, nil
}
