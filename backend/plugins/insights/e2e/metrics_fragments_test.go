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
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

func (w *world) flushFragmentTables() {
	w.flushMetricTables()
	for _, table := range []dal.Tabler{&ai.AiCommit{}, &ai.AiPrompt{}, &code.Repo{}, &otelConnectionProject{}} {
		w.tester.FlushTabler(table)
	}
}

// fragmentRows runs a probe over the fragments and scans its rows into dest.
func (w *world) fragmentRows(dest interface{}, final string, to time.Time, fragments ...string) {
	includes := make([]string, 0, len(fragments))
	for _, name := range fragments {
		includes = append(includes, "-- include: "+name)
	}
	probe := service.ExpandFragments("WITH\n"+strings.Join(includes, "\n,\n")+"\nSELECT * FROM "+final) + " WHERE 'p1' IN (@projects)"
	candidates := []sql.NamedArg{
		sql.Named("projects", []string{"p1"}),
		sql.Named("from", to.AddDate(0, 0, -28)),
		sql.Named("to", to),
		sql.Named("prod_pattern", "prod"),
	}
	args := make([]interface{}, 0, len(candidates))
	for _, arg := range candidates {
		if strings.Contains(probe, "@"+arg.Name) {
			args = append(args, arg)
		}
	}
	require.NoError(w.t, w.reader().Raw(probe, args...).Scan(dest).Error)
}

func TestFragmentsRunOnTheMigratedSchema(t *testing.T) {
	w := newWorld(t)
	w.flushFragmentTables()
	cases := []struct {
		final     string
		fragments []string
	}{
		{"bots", []string{"bots"}},
		{"prod_deployments", []string{"prod_deployments"}},
		{"prod_deployments", []string{"prod_deployments_history"}},
		{"merged_prs", []string{"merged_prs"}},
		{"ai_prs", []string{"merged_prs", "ai_prs"}},
		{"first_human_review", []string{"bots", "merged_prs", "first_human_review"}},
		{"attributed_prompts", []string{"attributed_prompts"}},
		{"issue_status_at", []string{"issue_status_at"}},
		{"done_names", []string{"status_lists"}},
		{"excluded_names", []string{"status_lists"}},
		{"in_progress_names", []string{"status_lists"}},
	}
	for _, tc := range cases {
		t.Run(tc.final, func(t *testing.T) {
			var rows []map[string]interface{}
			w.fragmentRows(&rows, tc.final, fixedNow, tc.fragments...)
		})
	}
}

func TestStatusListsHoldTheNamedStatuses(t *testing.T) {
	w := newWorld(t)
	w.flushFragmentTables()
	w.create(
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s1"}, Status: "IN_PROGRESS", OriginalStatus: " Code Review "},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s2"}, Status: "IN_PROGRESS", OriginalStatus: "Closed"},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s3"}, Status: "IN_PROGRESS", OriginalStatus: "Ready for Dev"},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s4"}, Status: "TODO", OriginalStatus: "Backlog"},
	)
	var rows []struct{ Name string }
	w.fragmentRows(&rows, "in_progress_names", fixedNow, "status_lists")
	got := make([]string, 0, len(rows))
	for _, row := range rows {
		got = append(got, row.Name)
	}
	require.ElementsMatch(t, []string{"code review", "blocked", "tech block", "business block", "re-open"}, got)
}

func TestIssueStatusAtRebuildsStatusAndAssignee(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	change := func(id, issue, field, from, to, when string) *ticket.IssueChangelogs {
		return &ticket.IssueChangelogs{
			DomainEntity: domainlayer.DomainEntity{Id: id}, IssueId: issue, FieldName: field,
			OriginalFromValue: from, OriginalToValue: to, CreatedDate: at(when),
		}
	}
	w.create(
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s1"}, CreatedDate: ptrTime("2026-11-01 00:00"), OriginalStatus: "Done", AssigneeId: "acct:2"},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s2"}, CreatedDate: ptrTime("2026-11-01 00:00"), OriginalStatus: " Review ", AssigneeId: "acct:3"},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s3"}, CreatedDate: ptrTime("2026-12-08 00:00"), OriginalStatus: "To Do"},
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: "s4"}, CreatedDate: ptrTime("2026-11-01 00:00"), OriginalStatus: "To Do"},
		&ticket.BoardIssue{BoardId: "board-1", IssueId: "s1"}, &ticket.BoardIssue{BoardId: "board-1", IssueId: "s2"},
		&ticket.BoardIssue{BoardId: "board-1", IssueId: "s3"}, &ticket.BoardIssue{BoardId: "other-board", IssueId: "s4"},
		change("a1", "s1", "status", "To Do", "In Progress", "2026-11-10 00:00"),
		change("a2", "s1", "status", "In Progress", "Done", "2026-12-05 00:00"),
		change("a3", "s1", "assignee", "", "acct:1", "2026-11-10 00:00"),
		change("a4", "s1", "assignee", "acct:1", "acct:2", "2026-12-06 00:00"),
	)
	type row struct{ IssueId, StatusName, AssigneeId string }
	statusAt := func(to time.Time) map[string]row {
		var rows []row
		w.fragmentRows(&rows, "issue_status_at", to, "issue_status_at")
		out := map[string]row{}
		for _, r := range rows {
			out[r.IssueId] = r
		}
		return out
	}
	now := statusAt(fixedNow)
	require.Equal(t, row{"s1", "done", "acct:2"}, now["s1"])
	require.Equal(t, row{"s2", "review", "acct:3"}, now["s2"])
	require.Equal(t, row{"s3", "to do", ""}, now["s3"])
	require.NotContains(t, now, "s4")

	mid := statusAt(at("2026-11-20 12:00"))
	require.Equal(t, row{"s1", "in progress", "acct:1"}, mid["s1"])
	require.NotContains(t, mid, "s3")

	// before the first change, the status and assignee are the ones the first change moved away from
	early := statusAt(at("2026-11-05 12:00"))
	require.Equal(t, row{"s1", "to do", ""}, early["s1"])
	require.Equal(t, row{"s2", "review", "acct:3"}, early["s2"])
}
