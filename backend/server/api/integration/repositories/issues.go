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

// resolvedIn picks the issues resolved in the window [?, ?). An issue counts only while it is DONE: one reopened after
// it was resolved keeps its resolution date, but it is open again. A DONE issue with no resolution date can't be placed
// in a window, so it doesn't count.
const resolvedIn = "(i.status = 'DONE' AND i.resolution_date >= ? AND i.resolution_date < ?)"

// assignedIssues joins the issues to the account they are assigned to.
const assignedIssues = "issues i JOIN accounts a ON a.id = i.assignee_id"

// resolvedByEngineer picks the source's issues assigned to an email and resolved in the window. Params: idLike, email, from, to.
const resolvedByEngineer = "i.id LIKE ? AND LOWER(a.email) = ? AND " + resolvedIn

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
