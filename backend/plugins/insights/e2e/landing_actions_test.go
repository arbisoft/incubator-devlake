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
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/models/domainlayer/devops"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

const (
	actionAuthor   = "github:GithubAccount:1:1"
	actionReviewer = "github:GithubAccount:1:2"
	actionBot      = "github:GithubAccount:1:3"
	minutesPerDay  = 24 * 60
)

// insightsAt builds the service over the world's database with the clock fixed at now.
func (w *world) insightsAt(now time.Time) *service.Insights {
	registry, err := service.NewRegistry(service.DefaultQueries()...)
	require.NoError(w.t, err)
	settingsStore, err := service.NewProjectSettingsStore(w.tester.Dal)
	require.NoError(w.t, err)
	healthStore, err := service.NewHealthSettingsStore(w.tester.Dal)
	require.NoError(w.t, err)
	metricReader, err := service.NewMetricReader(w.reader(), w.tester.Log, time.Now, settingsStore)
	require.NoError(w.t, err)
	dailyValues, err := service.NewDailyValueStore(w.tester.Dal)
	require.NoError(w.t, err)
	svc, err := service.NewInsights(service.Deps{
		Scope:    service.NewMappingScope(w.tester.Dal),
		Reader:   w.reader(),
		Registry: registry,
		Cache:    service.NewCache(time.Now, 10),
		Now:      func() time.Time { return now },
		Settings: settingsStore,
		Logger:   w.tester.Log,

		HealthSettings: healthStore,
		Metrics:        service.DefaultMetrics(),
		Facts:          service.DefaultFacts(),
		MetricRunner:   metricReader,
		StoredValues:   dailyValues,
		Gate:           service.NewHealthGate(2),
		QueryGate:      service.NewQueryGate(4),
		PipelineState:  service.NewPipelineStateReader(w.reader()),
	})
	require.NoError(w.t, err)
	return svc
}

// actionProject seeds one project with production environments prod-a, prod-b and prod-c.
func (w *world) actionProject(name string) *service.Insights {
	w.landingProject(name)
	require.NoError(w.t, w.tester.Dal.AutoMigrate(&devops.CicdScope{}))
	require.NoError(w.t, w.tester.Dal.Exec("DELETE FROM cicd_scopes"))
	w.create(
		&devops.CicdScope{DomainEntity: domainlayer.DomainEntity{Id: landingScope}, Name: "deploy-main"},
		&crossdomain.Account{DomainEntity: domainlayer.DomainEntity{Id: actionBot}, UserName: "ci[bot]"},
	)
	require.NoError(w.t, w.settingsStore().Put(name, service.ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod-a", "prod-b", "prod-c"}}, "test"))
	return w.insightsAt(fixedNow)
}

// ago is the time that many minutes before the fixed clock, as the string at() reads.
func ago(minutes int) string {
	return fixedNow.Add(-time.Duration(minutes) * time.Minute).Format("2006-01-02 15:04")
}

func prID(key string) string { return "github:GithubPullRequest:1:" + key }

func actionPR(key, merged string, mutate func(p *code.PullRequest)) *code.PullRequest {
	p := &code.PullRequest{
		DomainEntity: domainlayer.DomainEntity{Id: prID(key)}, BaseRepoId: landingRepo, AuthorId: actionAuthor, AuthorName: "alice",
		Title: "pr " + key, Url: "https://github.com/acme/api/pull/" + key, Status: "MERGED", HeadCommitSha: "sha-" + key,
		CreatedDate: at(merged).Add(-24 * time.Hour), MergedDate: ptrTime(merged),
	}
	if mutate != nil {
		mutate(p)
	}
	return p
}

func openPR(key string, createdAgo int, mutate func(p *code.PullRequest)) *code.PullRequest {
	p := &code.PullRequest{
		DomainEntity: domainlayer.DomainEntity{Id: prID(key)}, BaseRepoId: landingRepo, AuthorId: actionAuthor, AuthorName: "alice",
		Title: "open " + key, Url: "https://github.com/acme/api/pull/" + key, Status: "OPEN", CreatedDate: at(ago(createdAgo)),
		Additions: 30, Deletions: 12,
	}
	if mutate != nil {
		mutate(p)
	}
	return p
}

func review(id, pr, account, when string) *code.PullRequestComment {
	return prComment(id, prID(pr), account, "REVIEW", "APPROVED", when)
}

func actionRows(t *testing.T, svc *service.Insights, project, axis string, limit, offset int) []models.ActionItemRow {
	return runLanding[models.ActionItemRow](t, svc, models.QueryActionQueue, project, map[string]string{
		"axis": axis, "limit": strconv.Itoa(limit), "offset": strconv.Itoa(offset),
	})
}

// itemsOf returns the items of one type by entity id.
func itemsOf(rows []models.ActionItemRow, kind models.ActionType) map[string]models.ActionItemRow {
	out := map[string]models.ActionItemRow{}
	for _, row := range rows {
		if row.Type == kind {
			out[row.EntityId] = row
		}
	}
	return out
}

// requireSeverities checks the listed entities and their severities; an entity left out of want must not be listed.
func requireSeverities(t *testing.T, rows []models.ActionItemRow, kind models.ActionType, want map[string]int64) {
	got := map[string]int64{}
	for id, row := range itemsOf(rows, kind) {
		got[id] = row.Severity
	}
	require.Equal(t, want, got)
}

func TestActionQueuePrAwaitingReview(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	w.create(
		openPR("o72", 72*60, nil), openPR("o72m", 72*60-1, nil), openPR("o24", 24*60, nil), openPR("o24m", 24*60-1, nil),
		openPR("o8", 8*60, nil), openPR("o8m", 8*60-1, nil),
		openPR("draft", 100*60, func(p *code.PullRequest) { p.IsDraft = true }),
		openPR("merged", 100*60, func(p *code.PullRequest) { p.Status = "MERGED" }),
		openPR("botpr", 100*60, func(p *code.PullRequest) { p.AuthorId = actionBot }),
		openPR("reviewed", 100*60, nil), openPR("selfreview", 100*60, nil), openPR("botreview", 100*60, nil), openPR("comment", 100*60, nil),
		review("c1", "reviewed", actionReviewer, ago(60*60)),
		review("c2", "selfreview", actionAuthor, ago(60*60)),
		review("c3", "botreview", actionBot, ago(60*60)),
		prComment("c4", prID("comment"), actionReviewer, "NORMAL", "", ago(60*60)),
	)
	rows := actionRows(t, svc, "Act", "all", 100, 0)
	want := map[string]int64{"o72": 1, "o72m": 2, "o24": 2, "o24m": 3, "o8": 3, "selfreview": 1, "botreview": 1, "comment": 1}
	got := map[string]int64{}
	for id, row := range itemsOf(rows, models.ActionTypePrAwaitingReview) {
		got[id[len(prID("")):]] = row.Severity
	}
	require.Equal(t, want, got)

	row := itemsOf(rows, models.ActionTypePrAwaitingReview)[prID("o72")]
	require.Equal(t, models.AxisFlow, row.Axis)
	require.Equal(t, "open o72", row.Title)
	require.Equal(t, "https://github.com/acme/api/pull/o72", row.Url)
	require.Equal(t, "alice", row.Owner)
	requireFloatPtr(t, ptr(72), row.Hours, "hours")
	requireFloatPtr(t, ptr(3), row.AgeDays, "age")
	require.NotNil(t, row.Lines)
	require.Equal(t, int64(42), *row.Lines)
	require.Nil(t, row.Failed)
	require.Nil(t, row.Share)
}

func TestActionQueueAgingWorkItem(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	issue := func(key, status, original string, createdAgo int) []interface{} {
		id := "jira:JiraIssue:1:" + key
		return []interface{}{
			&ticket.Issue{
				DomainEntity: domainlayer.DomainEntity{Id: id}, IssueKey: "K-" + key, Title: "title " + key, Url: "https://jira/K-" + key,
				Status: status, OriginalStatus: original, AssigneeName: "bob", CreatedDate: ptrTime(ago(createdAgo)),
			},
			&ticket.BoardIssue{BoardId: landingBoard, IssueId: id},
		}
	}
	change := func(key, field string, changedAgo int) *ticket.IssueChangelogs {
		return &ticket.IssueChangelogs{
			DomainEntity: domainlayer.DomainEntity{Id: "cl-" + key + field}, IssueId: "jira:JiraIssue:1:" + key, FieldName: field, CreatedDate: at(ago(changedAgo)),
		}
	}
	const progress = "In Progress"
	for _, rows := range [][]interface{}{
		issue("a", "IN_PROGRESS", progress, 30*minutesPerDay), issue("b", "IN_PROGRESS", progress, 40*minutesPerDay),
		issue("c", "IN_PROGRESS", progress, 20*minutesPerDay), issue("d", "IN_PROGRESS", progress, 7*minutesPerDay),
		issue("e", "IN_PROGRESS", progress, 7*minutesPerDay-1), issue("f", "IN_PROGRESS", progress, 20*minutesPerDay),
		issue("g", "DONE", "Done", 40*minutesPerDay), issue("h", "IN_PROGRESS", progress, 30*minutesPerDay-1),
	} {
		w.create(rows...)
	}
	w.create(
		change("a", "Status", 14*minutesPerDay), change("b", "status", 14*minutesPerDay-1), change("f", "assignee", minutesPerDay),
		change("h", "status", 14*minutesPerDay),
	)
	rows := actionRows(t, svc, "Act", "all", 100, 0)
	got := map[string]int64{}
	for id, row := range itemsOf(rows, models.ActionTypeAgingWorkItem) {
		got[id[len("jira:JiraIssue:1:"):]] = row.Severity
	}
	require.Equal(t, map[string]int64{"a": 1, "b": 3, "c": 2, "d": 3, "f": 2, "h": 2}, got)

	row := itemsOf(rows, models.ActionTypeAgingWorkItem)["jira:JiraIssue:1:a"]
	require.Equal(t, models.AxisFlow, row.Axis)
	require.Equal(t, "K-a title a", row.Title)
	require.Equal(t, "https://jira/K-a", row.Url)
	require.Equal(t, "bob", row.Owner)
	requireFloatPtr(t, ptr(30), row.AgeDays, "age")
	requireFloatPtr(t, ptr(14*24), row.Hours, "untouched hours")
}

func TestActionQueueFailingPipeline(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	n := 0
	runs := func(name string, child bool, endAgo int, results ...string) {
		for i, result := range results {
			n++
			finished := at(ago(endAgo + (len(results)-1-i)*10))
			original := ""
			if result == "CANCELLED" {
				original, result = result, "FAILURE"
			}
			w.create(&devops.CICDPipeline{
				DomainEntity: domainlayer.DomainEntity{Id: fmt.Sprintf("github:GithubRun:1:1:%d", n)}, Name: name, Result: result, OriginalResult: original, CicdScopeId: landingScope, IsChild: child,
				TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: finished, FinishedDate: &finished},
			})
		}
	}
	const f, s, c = "FAILURE", "SUCCESS", "CANCELLED"
	nine := []string{f, s, s, s, s, s, s, s, s, s}
	runs("p1", false, 60, f, s, s)
	runs("p2", false, 60, f, s)
	runs("p3", false, 60, nine...)
	runs("p5", false, 60, append(nine, s)...)
	runs("p6", false, 60, s, s, f, f)
	runs("p7", false, 60, f, f, s, s)
	runs("p8", false, 8*minutesPerDay, f, f, f)
	runs("p9", true, 60, f, f, f)
	runs("p11", false, 60, f, s, s, s)
	runs("p12", false, 60, f, s, s, s, s)
	runs("p13", false, 60, s, f, s, s, f)
	runs("p14", false, 60, f, f, "ABORT", "ABORT")
	runs("p15", false, 60, s, s, s, c, c)
	rows := actionRows(t, svc, "Act", "all", 100, 0)
	got := map[string]int64{}
	for id, row := range itemsOf(rows, models.ActionTypeFailingPipeline) {
		got[id] = row.Severity
	}
	require.Equal(t, map[string]int64{
		landingScope + "/p1": 2, landingScope + "/p3": 3, landingScope + "/p6": 1, landingScope + "/p7": 2, landingScope + "/p11": 2, landingScope + "/p12": 3, landingScope + "/p13": 2,
	}, got)

	row := itemsOf(rows, models.ActionTypeFailingPipeline)[landingScope+"/p6"]
	require.Equal(t, models.AxisCIHealth, row.Axis)
	require.Equal(t, "p6", row.Title)
	require.Nil(t, row.AgeDays)
	require.Equal(t, int64(2), *row.Failed)
	require.Equal(t, int64(4), *row.Total)
	requireFloatPtr(t, ptr(0.5), row.Share, "share")
}

func TestActionQueueFailingPipelineGroupsUniquelyNamedRunsByScope(t *testing.T) {
	for _, c := range []struct{ tool, id, scope, scopeName, title string }{
		{"gitlab", "gitlab:GitlabPipeline:1:%d", "gitlab:GitlabProject:1:1", "acme/web", "acme/web"},
		{"jenkins", "jenkins:JenkinsBuild:1:folder/Job#%d", "jenkins:JenkinsJob:1:folder/Job", "", "jenkins:JenkinsJob:1:folder/Job"},
		{"bitbucket", "bitbucket:BitbucketPipeline:1:{u%d}", landingScope, "", "deploy-main"},
		{"bamboo", "bamboo:BambooPlanBuild:1:PLAN-%d", landingScope, "", "deploy-main"},
	} {
		t.Run(c.tool, func(t *testing.T) {
			w := newWorld(t)
			svc := w.actionProject("Act")
			if c.scope != landingScope {
				w.create(&crossdomain.ProjectMapping{ProjectName: "Act", Table: "cicd_scopes", RowId: c.scope})
			}
			if c.scopeName != "" {
				w.create(&devops.CicdScope{DomainEntity: domainlayer.DomainEntity{Id: c.scope}, Name: c.scopeName})
			}
			for i := 1; i <= 6; i++ {
				id, finished := fmt.Sprintf(c.id, i), at(ago(60*i))
				w.create(&devops.CICDPipeline{
					DomainEntity: domainlayer.DomainEntity{Id: id}, Name: id, Result: "FAILURE", CicdScopeId: c.scope,
					TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: finished, FinishedDate: &finished},
				})
			}
			items := itemsOf(actionRows(t, svc, "Act", "all", 100, 0), models.ActionTypeFailingPipeline)
			require.Len(t, items, 1)
			row := items[c.scope+"/"]
			require.Equal(t, c.title, row.Title)
			require.Equal(t, int64(6), *row.Failed)
			require.Equal(t, int64(6), *row.Total)
		})
	}
}

func TestActionQueueMergedWithoutReview(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	day := minutesPerDay
	lines := func(n int) func(p *code.PullRequest) { return func(p *code.PullRequest) { p.Additions = n } }
	w.create(
		actionPR("m1", ago(2*day), lines(401)), actionPR("m2", ago(2*day), lines(400)), actionPR("m3", ago(2*day), lines(101)),
		actionPR("m4", ago(2*day), lines(100)), actionPR("m5", ago(2*day), lines(500)), actionPR("m6", ago(2*day), lines(10)),
		actionPR("m7", ago(7*day+1), lines(500)), actionPR("m8", ago(7*day), lines(10)),
		actionPR("m9", ago(2*day), func(p *code.PullRequest) { p.AuthorId = actionBot; p.Additions = 500 }),
		actionPR("m10", ago(2*day), lines(10)),
		review("c5", "m5", actionReviewer, ago(2*day+60)),
		review("c6", "m6", actionReviewer, ago(day)),
		review("c10", "m10", actionAuthor, ago(2*day+60)),
	)
	rows := actionRows(t, svc, "Act", "all", 100, 0)
	got := map[string]int64{}
	for id, row := range itemsOf(rows, models.ActionTypeMergedWithoutReview) {
		got[id[len(prID("")):]] = row.Severity
	}
	require.Equal(t, map[string]int64{"m1": 1, "m2": 2, "m3": 2, "m4": 3, "m6": 3, "m8": 3, "m10": 3}, got)

	row := itemsOf(rows, models.ActionTypeMergedWithoutReview)[prID("m1")]
	require.Equal(t, models.AxisCIHealth, row.Axis)
	require.Equal(t, "alice", row.Owner)
	require.Equal(t, int64(401), *row.Lines)
	requireFloatPtr(t, ptr(2), row.AgeDays, "age")
}

func TestActionQueueMergedWithRedCi(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	merged := ago(minutesPerDay)
	m := at(merged)
	n := 0
	run := func(key, result string, finished time.Time, child bool, mutate ...func(p *devops.CICDPipeline)) {
		n++
		pipeline := &devops.CICDPipeline{
			DomainEntity: domainlayer.DomainEntity{Id: fmt.Sprintf("jenkins:Pipeline:2:%d", n)}, Name: "ci", Result: result, CicdScopeId: landingScope, IsChild: child,
			TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: finished, FinishedDate: &finished},
		}
		for _, change := range mutate {
			change(pipeline)
		}
		w.create(pipeline, &devops.CiCDPipelineCommit{PipelineId: pipeline.Id, CommitSha: "sha-" + key})
	}
	github := func(workflow string) func(p *devops.CICDPipeline) {
		return func(p *devops.CICDPipeline) { p.Id, p.Name = fmt.Sprintf("github:GithubRun:1:1:%d", n), workflow }
	}
	gitlab := func(p *devops.CICDPipeline) {
		p.Id = fmt.Sprintf("gitlab:GitlabPipeline:1:%d", n)
		p.Name = p.Id
	}
	cancelled := func(p *devops.CICDPipeline) { p.OriginalResult = "CANCELLED" }
	for _, key := range []string{"r1", "r2", "r3", "r4", "r5", "r6", "r7", "r9", "r10", "r11", "r12"} {
		w.create(actionPR(key, merged, nil))
	}
	run("r1", "FAILURE", m.Add(-time.Hour), false)
	run("r2", "FAILURE", m.Add(-time.Hour), false)
	run("r3", "FAILURE", m.Add(-3*time.Hour), false)
	run("r3", "SUCCESS", m.Add(-time.Hour), false)
	run("r4", "SUCCESS", m.Add(-3*time.Hour), false)
	run("r4", "FAILURE", m.Add(time.Hour), false)
	run("r5", "FAILURE", m.Add(-time.Hour), true)
	run("r6", "FAILURE", m, false)
	// a green workflow does not hide another one that failed
	run("r9", "FAILURE", m.Add(-3*time.Hour), false, github("unit-tests"))
	run("r9", "SUCCESS", m.Add(-time.Hour), false, github("lint"))
	// a later green pipeline replaces a failed one
	run("r10", "FAILURE", m.Add(-3*time.Hour), false, gitlab)
	run("r10", "SUCCESS", m.Add(-time.Hour), false, gitlab)
	// a cancelled run says nothing about the head
	run("r11", "SUCCESS", m.Add(-3*time.Hour), false)
	run("r11", "FAILURE", m.Add(-time.Hour), false, cancelled)
	run("r12", "FAILURE", m.Add(-3*time.Hour), false)
	run("r12", "FAILURE", m.Add(-time.Hour), false, cancelled)
	// a merge request with an empty head: its newest commit carries the failed run
	w.create(actionPR("r8", merged, func(p *code.PullRequest) { p.HeadCommitSha = "" }))
	w.create(
		&code.PullRequestCommit{PullRequestId: prID("r8"), CommitSha: "sha-r8-old", CommitAuthoredDate: m.Add(-5 * time.Hour)},
		&code.PullRequestCommit{PullRequestId: prID("r8"), CommitSha: "sha-r8", CommitAuthoredDate: m.Add(-2 * time.Hour)},
	)
	run("r8", "FAILURE", m.Add(-time.Hour), false)
	w.create(
		landingDeployment("jenkins:Deploy:5:1", "sha-r1", "prod-a", "SUCCESS", ago(minutesPerDay-60)),
		prMetric(prID("r1"), "Act", func(x *crossdomain.ProjectPrMetric) { x.DeploymentCommitId = "jenkins:Deploy:5:1" }),
	)
	rows := actionRows(t, svc, "Act", "all", 100, 0)
	got := map[string]int64{}
	for id, row := range itemsOf(rows, models.ActionTypeMergedWithRedCi) {
		got[id[len(prID("")):]] = row.Severity
	}
	require.Equal(t, map[string]int64{"r1": 1, "r2": 2, "r6": 2, "r8": 2, "r9": 2, "r12": 2}, got)
	row := itemsOf(rows, models.ActionTypeMergedWithRedCi)[prID("r1")]
	require.Equal(t, models.AxisCIHealth, row.Axis)
	require.Equal(t, "alice", row.Owner)
	requireFloatPtr(t, ptr(1), row.AgeDays, "age")
}

func TestActionQueueAiPrReworked(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	day := minutesPerDay
	aiPR := func(key string, mergedAgo int, commits ...[]interface{}) {
		w.create(actionPR(key, ago(mergedAgo), nil))
		for _, c := range commits {
			w.create(c...)
		}
		w.create(&ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac-" + key}, CommitSha: "sha-" + key + "-1", FirstSeenAt: at("2026-11-01 00:00")})
	}
	before, rev, after := ago(3*day+700), ago(3*day+600), ago(3*day+300)
	aiPR("a1", 3*day,
		prCommit(prID("a1"), "sha-a1-1", "dev@example.test", before),
		prCommit(prID("a1"), "sha-a1-2", "dev@example.test", after),
		prCommit(prID("a1"), "sha-a1-3", "ci[bot]@users.noreply.github.com", after))
	aiPR("a2", 3*day, prCommit(prID("a2"), "sha-a2-1", "dev@example.test", before))
	aiPR("a3", 28*day, prCommit(prID("a3"), "sha-a3-1", "dev@example.test", ago(28*day+300)))
	aiPR("a4", 28*day+1, prCommit(prID("a4"), "sha-a4-1", "dev@example.test", ago(28*day+301)))
	aiPR("a6", 3*day, prCommit(prID("a6"), "sha-a6-1", "dev@example.test", after))
	w.create(actionPR("a5", ago(3*day), nil))
	w.create(prCommit(prID("a5"), "sha-a5-1", "dev@example.test", after)...)
	w.create(
		review("c1", "a1", actionReviewer, rev), review("c2", "a2", actionReviewer, rev), review("c3", "a3", actionReviewer, ago(28*day+600)),
		review("c4", "a4", actionReviewer, ago(28*day+601)), review("c5", "a5", actionReviewer, rev),
	)
	rows := actionRows(t, svc, "Act", "all", 100, 0)
	got := map[string]int64{}
	for id, row := range itemsOf(rows, models.ActionTypeAiPrReworked) {
		got[id[len(prID("")):]] = row.Severity
	}
	require.Equal(t, map[string]int64{"a1": 2, "a3": 2}, got)
	row := itemsOf(rows, models.ActionTypeAiPrReworked)[prID("a1")]
	require.Equal(t, models.AxisAILeverage, row.Axis)
	require.Equal(t, "alice", row.Owner)
	requireFloatPtr(t, ptr(0.5), row.Share, "share")
	requireFloatPtr(t, ptr(3), row.AgeDays, "age")
}

func TestActionQueueDominantAuthor(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	const when = "2026-11-20 10:00"
	var rows []interface{}
	repo := func(key, name string, groups ...[]interface{}) {
		id := "github:GithubRepo:1:" + key
		rows = append(rows,
			&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: id}, Name: name, Url: "https://github.com/acme/" + name},
			&crossdomain.ProjectMapping{ProjectName: "Act", Table: "repos", RowId: id})
		for _, g := range groups {
			rows = append(rows, g...)
		}
	}
	id := func(key string) string { return "github:GithubRepo:1:" + key }
	repo("301", "ra", commitsBy("ra-a", id("301"), "Alice", "alice@example.test", when, 16), commitsBy("ra-b", id("301"), "Bob", "bob@example.test", when, 4))
	repo("302", "rb", commitsBy("rb-a", id("302"), "Alice", "Alice@Example.test", when, 9), commitsBy("rb-c", id("302"), "Alice", "alice@example.test", when, 9),
		commitsBy("rb-b", id("302"), "Bob", "bob@example.test", when, 2))
	repo("303", "rc", commitsBy("rc-a", id("303"), "Alice", "alice@example.test", when, 19))
	repo("304", "rd", commitsBy("rd-a", id("304"), "Alice", "alice@example.test", when, 15), commitsBy("rd-b", id("304"), "Bob", "bob@example.test", when, 5))
	repo("305", "re", commitsBy("re-a", id("305"), "Alice", "alice@example.test", when, 18), commitsBy("re-b", id("305"), "dep[bot]", "dep[bot]@example.test", when, 3))
	// blank emails dominate the first and a GitLab bot the second, neither is an author
	repo("306", "rf", commitsBy("rf-a", id("306"), "nobody", "", when, 20), commitsBy("rf-b", id("306"), "Alice", "alice@example.test", when, 4))
	repo("307", "rg", commitsBy("rg-a", id("307"), "Release Helper", "project_9_bot_x@noreply.example.test", when, 20),
		commitsBy("rg-b", id("307"), "Alice", "alice@example.test", when, 4))
	w.create(rows...)
	got := map[string]int64{}
	all := actionRows(t, svc, "Act", "all", 100, 0)
	for key, row := range itemsOf(all, models.ActionTypeDominantAuthor) {
		got[key] = row.Severity
	}
	require.Equal(t, map[string]int64{id("301"): 3, id("302"): 2}, got)
	row := itemsOf(all, models.ActionTypeDominantAuthor)[id("302")]
	require.Equal(t, models.AxisQuality, row.Axis)
	require.Equal(t, "rb", row.Title)
	require.Equal(t, "Alice", row.Owner)
	require.Equal(t, int64(20), *row.Total)
	requireFloatPtr(t, ptr(0.9), row.Share, "share")
	require.Nil(t, row.Failed)
	require.Nil(t, row.AgeDays)
}

func TestActionQueueDeployments(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	dep := func(key, sha, env, result string, finishedAgo int) *devops.CicdDeploymentCommit {
		return landingDeployment("jenkins:Deploy:8:"+key, sha, env, result, ago(finishedAgo))
	}
	cancelled := dep("b2", "sha-b2", "prod-b", "FAILURE", 10)
	cancelled.OriginalResult = "cancelled"
	w.create(
		dep("a0", "sha-a0", "prod-a", "FAILURE", 7*minutesPerDay+1), dep("a00", "sha-a00", "prod-a", "SUCCESS", 6*minutesPerDay),
		dep("a1", "sha-a1", "prod-a", "FAILURE", 60),
		dep("b0", "sha-b0", "prod-b", "FAILURE", 7*minutesPerDay), dep("b00", "sha-b00", "prod-b", "SUCCESS", 6*minutesPerDay),
		dep("b1", "sha-b1", "prod-b", "FAILURE", 59), cancelled,
		dep("c0", "sha-c0", "prod-c", "FAILURE", 360), dep("c1", "sha-c1", "prod-c", "FAILURE", 300), dep("c2", "sha-c2", "prod-c", "SUCCESS", 60),
		dep("d1", "sha-d1", "dev", "FAILURE", 30),
	)
	rows := actionRows(t, svc, "Act", "all", 100, 0)
	open := map[string]int64{}
	for key, row := range itemsOf(rows, models.ActionTypeOpenFailedDeployment) {
		open[key] = row.Severity
	}
	require.Equal(t, map[string]int64{"jenkins:Deploy:8:a1": 1, "jenkins:Deploy:8:b1": 2}, open)
	row := itemsOf(rows, models.ActionTypeOpenFailedDeployment)["jenkins:Deploy:8:a1"]
	require.Equal(t, models.AxisStability, row.Axis)
	require.Equal(t, "prod-a · deploy-main", row.Title)
	requireFloatPtr(t, ptr(1), row.Hours, "hours")
	requireFloatPtr(t, ptr(1.0/24), row.AgeDays, "age")

	recovered := map[string]int64{}
	for key, item := range itemsOf(rows, models.ActionTypeRecoveredFailedDeployment) {
		recovered[key] = item.Severity
	}
	require.Equal(t, map[string]int64{landingScope + "/prod-b": 3, landingScope + "/prod-c": 3}, recovered)
	row = itemsOf(rows, models.ActionTypeRecoveredFailedDeployment)[landingScope+"/prod-c"]
	require.Equal(t, models.AxisStability, row.Axis)
	require.Equal(t, "prod-c · deploy-main", row.Title)
	require.Equal(t, int64(2), *row.Failed)
	requireFloatPtr(t, ptr(5), row.Hours, "worst hours to recover")
	requireFloatPtr(t, ptr(5.0/24), row.AgeDays, "age")
	row = itemsOf(rows, models.ActionTypeRecoveredFailedDeployment)[landingScope+"/prod-b"]
	require.Equal(t, int64(1), *row.Failed)
	requireFloatPtr(t, ptr(24), row.Hours, "hours to recover")
}

func TestActionQueueRecoveredCountsAMultiRepoReleaseOnce(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	w.addOtherRepo("Act")
	require.NoError(t, w.settingsStore().Put("Act", service.ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"production"}}, "test"))
	w.multiRepoRelease("1", "FAILURE", ago(300), ago(295))
	w.multiRepoRelease("2", "SUCCESS", ago(60), ago(55))
	row := itemsOf(actionRows(t, svc, "Act", "all", 100, 0), models.ActionTypeRecoveredFailedDeployment)[landingScope+"/production"]
	require.Equal(t, int64(1), *row.Failed)
	requireFloatPtr(t, ptr(4), row.Hours, "worst hours to recover")
}

func TestActionQueueDeploymentsWithIncidents(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	require.NoError(t, w.settingsStore().Put("Act", service.ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod-a", "prod-b", "prod-g", "prod-h", "prod-i", "prod-j", "prod-k", "prod-r", "prod-o"}}, "test"))
	day := minutesPerDay
	dep := func(key, env, result string, finishedAgo int) *devops.CicdDeploymentCommit {
		return landingDeployment("jenkins:Deploy:10:"+key, "dsha-"+key, env, result, ago(finishedAgo))
	}
	// the CI rule would report these, linked incidents switch it off
	w.create(
		dep("ci1", "prod-a", "FAILURE", 60),
		dep("ci2", "prod-b", "FAILURE", 300), dep("ci3", "prod-b", "SUCCESS", 60),
	)
	incidents := []struct {
		key, env                       string
		created, resolved, deployedAgo int
	}{
		{"open-old", "prod-i", 120, 0, 3 * day},
		{"open-new", "prod-j", 30, 0, 3 * day},
		{"rec-1", "prod-r", 3 * day, 3*day - 600, 4 * day},
		{"rec-2", "prod-r", 2 * day, 2*day - 240, 4 * day},
		{"old", "prod-o", 8*day + 120, 8 * day, 9 * day},
		// unresolved, so listed although its deployment is older than the history read
		{"open-ancient", "prod-k", 94 * day, 0, 94 * day},
	}
	for _, in := range incidents {
		inc := &ticket.Incident{
			DomainEntity: domainlayer.DomainEntity{Id: "inc-" + in.key}, Title: "title " + in.key, Url: "https://example.test/" + in.key,
			CreatedDate: ptrTime(ago(in.created)),
		}
		if in.resolved > 0 {
			inc.ResolutionDate = ptrTime(ago(in.resolved))
		}
		w.create(
			dep(in.key, in.env, "SUCCESS", in.deployedAgo), cicdDeployment("dep-jenkins:Deploy:10:"+in.key, ago(in.deployedAgo)), inc,
			&crossdomain.ProjectIncidentDeploymentRelationship{DomainEntity: domainlayer.DomainEntity{Id: inc.Id}, ProjectName: "Act", DeploymentId: "dep-jenkins:Deploy:10:" + in.key},
		)
	}
	deployed := func(key string, isAi bool, deployment *devops.CicdDeploymentCommit) {
		w.create(actionPR(key, ago(5*day), nil), deployment,
			prMetric(prID(key), "Act", func(x *crossdomain.ProjectPrMetric) { x.DeploymentCommitId = deployment.Id }))
		if isAi {
			w.create(prCommit(prID(key), "sha-"+key+"-1", "dev@example.test", ago(5*day+60))...)
			w.create(&ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac-" + key}, CommitSha: "sha-" + key + "-1", FirstSeenAt: at("2026-11-01 00:00")})
		}
	}
	// an AI PR deployed by a deployment with a linked incident, and one deployed by a CI failure without one
	deployed("g1", true, dep("g1", "prod-g", "SUCCESS", 5*day-60))
	w.create(
		cicdDeployment("dep-jenkins:Deploy:10:g1", ago(5*day-60)),
		&ticket.Incident{DomainEntity: domainlayer.DomainEntity{Id: "inc-g1"}, CreatedDate: ptrTime(ago(5*day - 120)), ResolutionDate: ptrTime(ago(5*day - 300))},
		&crossdomain.ProjectIncidentDeploymentRelationship{DomainEntity: domainlayer.DomainEntity{Id: "inc-g1"}, ProjectName: "Act", DeploymentId: "dep-jenkins:Deploy:10:g1"},
	)
	deployed("g2", true, dep("g2", "prod-h", "FAILURE", 5*day-60))

	rows := actionRows(t, svc, "Act", "all", 100, 0)
	open := map[string]int64{}
	for key, row := range itemsOf(rows, models.ActionTypeOpenFailedDeployment) {
		open[key] = row.Severity
	}
	require.Equal(t, map[string]int64{"inc-open-ancient": 1, "inc-open-old": 1, "inc-open-new": 2}, open)
	row := itemsOf(rows, models.ActionTypeOpenFailedDeployment)["inc-open-old"]
	require.Equal(t, models.AxisStability, row.Axis)
	require.Equal(t, "title open-old · prod-i", row.Title)
	require.Equal(t, "https://example.test/open-old", row.Url)
	requireFloatPtr(t, ptr(2), row.Hours, "hours")

	recovered := map[string]int64{}
	for key, item := range itemsOf(rows, models.ActionTypeRecoveredFailedDeployment) {
		recovered[key] = item.Severity
	}
	require.Equal(t, map[string]int64{landingScope + "/prod-r": 3, landingScope + "/prod-g": 3}, recovered)
	row = itemsOf(rows, models.ActionTypeRecoveredFailedDeployment)[landingScope+"/prod-r"]
	require.Equal(t, int64(2), *row.Failed)
	requireFloatPtr(t, ptr(10), row.Hours, "worst hours to recover")
	requireFloatPtr(t, ptr(2), row.AgeDays, "age")

	got := map[string]int64{}
	for id, item := range itemsOf(rows, models.ActionTypeAiPrFailedDeployment) {
		got[id[len(prID("")):]] = item.Severity
	}
	require.Equal(t, map[string]int64{"g1": 2}, got)
}

func TestActionQueueAiPrFailedDeployment(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	day := minutesPerDay
	deployed := func(key string, mergedAgo int, isAi bool, deployment *devops.CicdDeploymentCommit) {
		w.create(actionPR(key, ago(mergedAgo), nil), deployment,
			prMetric(prID(key), "Act", func(x *crossdomain.ProjectPrMetric) { x.DeploymentCommitId = deployment.Id }))
		if isAi {
			w.create(prCommit(prID(key), "sha-"+key+"-1", "dev@example.test", ago(mergedAgo+60))...)
			w.create(&ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac-" + key}, CommitSha: "sha-" + key + "-1", FirstSeenAt: at("2026-11-01 00:00")})
		}
	}
	dep := func(key, env, result string, finishedAgo int) *devops.CicdDeploymentCommit {
		return landingDeployment("jenkins:Deploy:9:"+key, "dsha-"+key, env, result, ago(finishedAgo))
	}
	deployed("f1", 5*day, true, dep("1", "prod-a", "FAILURE", 5*day-60))
	deployed("f2", 5*day, true, dep("2", "prod-b", "SUCCESS", 5*day-60))
	deployed("f3", 22*day, true, dep("3", "prod-c", "SUCCESS", 22*day-60))
	deployed("f4", 5*day, false, dep("4", "prod-a", "FAILURE", 5*day-120))
	deployed("f5", 28*day+1, true, dep("5", "prod-c", "FAILURE", 28*day-120))
	deployed("f6", 28*day, true, dep("6", "prod-c", "FAILURE", 28*day-60))
	// a revert merged two days after f2 deployed fails that deployment, and f3 deployed too long before it
	w.create(actionPR("rv", ago(3*day-60), func(p *code.PullRequest) { p.Title = "Revert pr f2" }))
	rows := actionRows(t, svc, "Act", "all", 100, 0)
	got := map[string]int64{}
	for id, row := range itemsOf(rows, models.ActionTypeAiPrFailedDeployment) {
		got[id[len(prID("")):]] = row.Severity
	}
	require.Equal(t, map[string]int64{"f1": 2, "f2": 2, "f6": 2}, got)
	row := itemsOf(rows, models.ActionTypeAiPrFailedDeployment)[prID("f1")]
	require.Equal(t, models.AxisAILeverage, row.Axis)
	require.Equal(t, "alice", row.Owner)
	requireFloatPtr(t, ptr(5), row.AgeDays, "age")
}

func TestActionQueuePagination(t *testing.T) {
	w := newWorld(t)
	svc := w.actionProject("Act")
	w.seedNamedProjects("Other")
	const otherRepo = "github:GithubRepo:1:200"
	w.create(
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: otherRepo}, Name: "other", Url: "https://github.com/acme/other"},
		&crossdomain.ProjectMapping{ProjectName: "Other", Table: "repos", RowId: otherRepo},
		openPR("other", 200*60, func(p *code.PullRequest) { p.BaseRepoId = otherRepo }),
		openPR("p100", 100*60, nil), openPR("p50", 50*60, nil), openPR("p10", 10*60, nil),
		actionPR("mw", ago(2*minutesPerDay), func(p *code.PullRequest) { p.Additions = 500 }),
		landingDeployment("jenkins:Deploy:7:1", "sha-x", "prod-a", "FAILURE", ago(120)),
	)
	wantOrder := []string{prID("p100"), prID("mw"), "jenkins:Deploy:7:1", prID("p50"), prID("p10")}
	idsOf := func(rows []models.ActionItemRow) []string {
		out := make([]string, 0, len(rows))
		for _, row := range rows {
			out = append(out, row.EntityId)
		}
		return out
	}
	requireTotals := func(rows []models.ActionItemRow, total int64) {
		for _, row := range rows {
			require.Equal(t, total, row.ItemsTotal)
			require.Equal(t, int64(3), row.Urgent)
			require.Equal(t, int64(3), row.FlowCount)
			require.Zero(t, row.QualityCount)
			require.Equal(t, int64(1), row.StabilityCount)
			require.Equal(t, int64(1), row.CiHealthCount)
			require.Zero(t, row.AiLeverageCount)
		}
	}

	all := actionRows(t, svc, "Act", "all", 100, 0)
	require.Equal(t, wantOrder, idsOf(all))
	requireTotals(all, 5)

	var paged []models.ActionItemRow
	for offset, size := range map[int]int{0: 2, 2: 2, 4: 1} {
		page := actionRows(t, svc, "Act", "all", 2, offset)
		require.Len(t, page, size, "offset %d", offset)
		requireTotals(page, 5)
		paged = append(paged, page...)
	}
	require.ElementsMatch(t, wantOrder, idsOf(paged))
	require.Equal(t, wantOrder[2:4], idsOf(actionRows(t, svc, "Act", "all", 2, 2)))

	flow := actionRows(t, svc, "Act", "flow", 100, 0)
	require.Equal(t, []string{prID("p100"), prID("p50"), prID("p10")}, idsOf(flow))
	requireTotals(flow, 3)

	_, err := svc.RunQuery(context.Background(), service.Caller{Admin: true}, models.QueryRequest{
		Query: models.QueryActionQueue, Projects: []string{"Act"}, Params: map[string]string{"axis": "all", "limit": "101", "offset": "0"},
	})
	require.Error(t, err)
	require.Equal(t, 400, err.GetType().GetHttpCode())
}
