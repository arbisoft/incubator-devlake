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
	"strconv"
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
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
	landingRepo  = "github:GithubRepo:1:100"
	landingScope = "jenkins:CicdScope:1:5"
	landingBoard = "jira:JiraBoard:1:1"
)

func runLanding[Row any](t *testing.T, svc *service.Insights, id models.QueryID, project string, params map[string]string) []Row {
	resp, err := svc.RunQuery(context.Background(), service.Caller{Admin: true}, models.QueryRequest{Query: id, Projects: []string{project}, Params: params})
	require.NoError(t, err)
	result, ok := resp.(service.Result[Row])
	require.True(t, ok)
	return result.Rows
}

// landingProject seeds one project with a repo, a deployment scope and a board, and returns a service over it.
func (w *world) landingProject(name string) *service.Insights {
	w.flushAiTables()
	w.seedNamedProjects(name)
	w.create(
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: landingRepo}, Name: "acme/api", Url: "https://github.com/acme/api"},
		&crossdomain.ProjectMapping{ProjectName: name, Table: "repos", RowId: landingRepo},
		&crossdomain.ProjectMapping{ProjectName: name, Table: "cicd_scopes", RowId: landingScope},
		&crossdomain.ProjectMapping{ProjectName: name, Table: "boards", RowId: landingBoard},
	)
	return w.tokensService()
}

func landingDeployment(id, sha, env, result, finished string) *devops.CicdDeploymentCommit {
	return &devops.CicdDeploymentCommit{
		DomainEntity: domainlayer.DomainEntity{Id: id}, CicdScopeId: landingScope, CicdDeploymentId: "dep-" + id, Result: result,
		Environment: env, CommitSha: sha, RepoId: landingRepo, RepoUrl: "https://github.com/acme/api",
		TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: at(finished), FinishedDate: ptrTime(finished)},
	}
}

const landingOtherRepo = "github:GithubRepo:1:200"

// addOtherRepo maps a second repository into the project.
func (w *world) addOtherRepo(project string) {
	w.create(
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: landingOtherRepo}, Name: "acme/web", Url: "https://github.com/acme/web"},
		&crossdomain.ProjectMapping{ProjectName: project, Table: "repos", RowId: landingOtherRepo},
	)
}

func inOtherRepo(pr *code.PullRequest) *code.PullRequest {
	pr.BaseRepoId = landingOtherRepo
	return pr
}

func landingPR(id string, key int, title, merged string) *code.PullRequest {
	return &code.PullRequest{
		DomainEntity: domainlayer.DomainEntity{Id: id}, BaseRepoId: landingRepo, AuthorId: "github:GithubAccount:1:1", PullRequestKey: key,
		Title: title, Url: "https://github.com/acme/api/pull/" + title, CreatedDate: at("2026-10-01 00:00"), MergedDate: ptrTime(merged),
	}
}

func landingIssue(id, kind, created string) []interface{} {
	return []interface{}{
		&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: id}, Type: kind, CreatedDate: ptrTime(created)},
		&ticket.BoardIssue{BoardId: landingBoard, IssueId: id},
	}
}

func i64(v int64) *int64 { return &v }

func prMetric(id, project string, mutate func(m *crossdomain.ProjectPrMetric)) *crossdomain.ProjectPrMetric {
	row := &crossdomain.ProjectPrMetric{DomainEntity: domainlayer.DomainEntity{Id: id}, ProjectName: project}
	mutate(row)
	return row
}

func weekParams(from, to string) map[string]string {
	return map[string]string{"from": from, "to": to, "bucket": "week"}
}

func rangeOnly(from, to string) map[string]string {
	return map[string]string{"from": from, "to": to}
}

func requireFloatPtr(t *testing.T, want *float64, got *float64, what string) {
	if want == nil {
		require.Nil(t, got, what)
		return
	}
	require.NotNil(t, got, what)
	require.InDelta(t, *want, *got, 1e-6, what)
}

func (w *world) seedDoraSeries() *service.Insights {
	svc := w.landingProject("Dora")
	const prod = "production"
	w.create(
		landingDeployment("jenkins:Deploy:1:1", "sha-a", prod, "SUCCESS", "2026-11-03 10:00"),
		// a re-run of the same sha within the hour counts once
		landingDeployment("jenkins:Deploy:1:2", "sha-a", prod, "SUCCESS", "2026-11-03 10:30"),
		landingDeployment("jenkins:Deploy:1:3", "sha-b", prod, "FAILURE", "2026-11-04 12:00"),
		landingDeployment("jenkins:Deploy:1:4", "sha-e", prod, "SUCCESS", "2026-11-04 18:00"),
		// a cancelled run is not a failure
		&devops.CicdDeploymentCommit{
			DomainEntity: domainlayer.DomainEntity{Id: "jenkins:Deploy:1:5"}, CicdScopeId: landingScope, CicdDeploymentId: "dep-5", Result: "FAILURE",
			OriginalResult: "cancelled", Environment: prod, CommitSha: "sha-c", RepoId: landingRepo, RepoUrl: "https://github.com/acme/api",
			TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: at("2026-11-05 10:00"), FinishedDate: ptrTime("2026-11-05 10:00")},
		},
		landingDeployment("jenkins:Deploy:1:6", "sha-d", prod, "SUCCESS", "2026-11-10 09:00"),
		landingDeployment("jenkins:Deploy:1:7", "sha-f", "dev", "SUCCESS", "2026-11-10 08:00"),
		landingDeployment("jenkins:Deploy:1:8", "sha-g", "staging", "SUCCESS", "2026-11-30 10:00"),
		landingDeployment("jenkins:Deploy:1:9", "sha-h", "live", "SUCCESS", "2026-11-04 15:00"),

		landingPR("github:GithubPullRequest:1:101", 101, "101", "2026-11-03 09:00"),
		landingPR("github:GithubPullRequest:1:102", 102, "102", "2026-11-09 12:00"),
		landingPR("github:GithubPullRequest:1:103", 103, "103", "2026-11-10 12:00"),
		landingPR("github:GithubPullRequest:1:104", 104, "104", "2026-11-17 12:00"),
		prMetric("github:GithubPullRequest:1:101", "Dora", func(m *crossdomain.ProjectPrMetric) {
			m.FirstCommitAuthoredDate, m.PrMergedDate, m.PrDeployedDate = ptrTime("2026-11-02 08:00"), ptrTime("2026-11-03 09:00"), ptrTime("2026-11-03 10:00")
			m.DeploymentCommitId = "jenkins:Deploy:1:1"
		}),
		prMetric("github:GithubPullRequest:1:102", "Dora", func(m *crossdomain.ProjectPrMetric) {
			m.FirstCommitAuthoredDate, m.PrMergedDate, m.PrDeployedDate = ptrTime("2026-11-03 00:00"), ptrTime("2026-11-09 12:00"), ptrTime("2026-11-10 09:00")
			m.DeploymentCommitId = "jenkins:Deploy:1:6"
		}),
	)
	// i1 follows a production deploy, i3 follows production and dev deploys, i2 only a staging deploy, i5 comes before any deploy
	w.create(landingIssue("jira:JiraIssue:1:1", "BUG", "2026-11-04 09:00")...)
	w.create(landingIssue("jira:JiraIssue:1:2", "BUG", "2026-12-01 10:00")...)
	w.create(landingIssue("jira:JiraIssue:1:3", "INCIDENT", "2026-11-11 10:00")...)
	w.create(landingIssue("jira:JiraIssue:1:4", "REQUIREMENT", "2026-11-04 09:00")...)
	w.create(landingIssue("jira:JiraIssue:1:5", "BUG", "2026-11-02 08:00")...)
	return svc
}

func TestLandingDoraSeries(t *testing.T) {
	w := newWorld(t)
	svc := w.seedDoraSeries()
	run := func(params map[string]string) []models.DoraSeriesRow {
		return runLanding[models.DoraSeriesRow](t, svc, models.QueryDoraSeries, "Dora", params)
	}
	type want struct {
		period                    string
		deploys, failures, prs    int64
		defectsProd, defectsStage int64
		cfr, lead, recovery       *float64
		prodPer100, stagingPer100 *float64
	}
	check := func(t *testing.T, got []models.DoraSeriesRow, wants []want) {
		require.Len(t, got, len(wants))
		for i, w := range wants {
			row := got[i]
			require.Equal(t, w.period, row.Period)
			require.Equal(t, w.deploys, row.Deploys, w.period)
			require.Equal(t, w.failures, row.Failures, w.period)
			require.Equal(t, w.prs, row.PrsMerged, w.period)
			require.Equal(t, w.defectsProd, row.DefectsProd, w.period)
			require.Equal(t, w.defectsStage, row.DefectsStaging, w.period)
			requireFloatPtr(t, w.cfr, row.ChangeFailureRate, w.period+" cfr")
			requireFloatPtr(t, w.lead, row.LeadTimeP50H, w.period+" lead")
			requireFloatPtr(t, w.recovery, row.RecoveryP50H, w.period+" recovery")
			requireFloatPtr(t, w.prodPer100, row.DefectsProdPer100, w.period+" prod per 100")
			requireFloatPtr(t, w.stagingPer100, row.DefectsStagingPer100, w.period+" staging per 100")
		}
	}

	t.Run("weekly periods count a re-run once and ignore a cancelled failure", func(t *testing.T) {
		check(t, run(weekParams("2026-11-02", "2026-12-07")), []want{
			// week of 2 November: two deploys (the re-run is dropped), one failure, recovered after six hours, i1 is a prod defect
			{period: "2026-11-02", deploys: 2, failures: 1, prs: 1, defectsProd: 1, cfr: ptr(1.0 / 3), lead: ptr(26), recovery: ptr(6), prodPer100: ptr(100), stagingPer100: ptr(0)},
			// week of 9 November: i3 follows both a prod and a dev deploy and counts as prod only
			{period: "2026-11-09", deploys: 1, prs: 2, defectsProd: 1, cfr: ptr(0), lead: ptr(177), prodPer100: ptr(50), stagingPer100: ptr(0)},
			// week of 16 November: a merged PR and no defects is a rate of zero, so the defect line stays joined
			{period: "2026-11-16", prs: 1, prodPer100: ptr(0), stagingPer100: ptr(0)},
			// week of 30 November: only a staging defect, i2, with no merged PRs
			{period: "2026-11-30", defectsStage: 1},
		})
	})

	t.Run("monthly buckets", func(t *testing.T) {
		check(t, run(map[string]string{"from": "2026-11-01", "to": "2026-12-14", "bucket": "month"}), []want{
			{period: "2026-11-01", deploys: 3, failures: 1, prs: 4, defectsProd: 2, cfr: ptr(0.25), lead: ptr(26), recovery: ptr(6), prodPer100: ptr(50), stagingPer100: ptr(0)},
			{period: "2026-12-01", defectsStage: 1},
		})
	})

	t.Run("an end inside a week or a month leaves out what happened after it", func(t *testing.T) {
		check(t, run(weekParams("2026-11-09", "2026-11-10")), []want{
			{period: "2026-11-09", prs: 1, prodPer100: ptr(0), stagingPer100: ptr(0)},
		})
		check(t, run(map[string]string{"from": "2026-11-01", "to": "2026-11-10", "bucket": "month"}), []want{
			{period: "2026-11-01", deploys: 2, failures: 1, prs: 2, defectsProd: 1, cfr: ptr(1.0 / 3), lead: ptr(26), recovery: ptr(6), prodPer100: ptr(50), stagingPer100: ptr(0)},
		})
	})

	t.Run("project settings decide which environment is production", func(t *testing.T) {
		require.NoError(t, w.settingsStore().Put("Dora", service.ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"live"}}, "test"))
		rows := run(weekParams("2026-11-02", "2026-11-09"))
		require.Len(t, rows, 1)
		require.Equal(t, int64(1), rows[0].Deploys)
		require.Zero(t, rows[0].Failures)
		require.Zero(t, rows[0].DefectsProd)
	})

	t.Run("a project with no board has no defect rate rather than zero", func(t *testing.T) {
		require.NoError(t, w.tester.Dal.Delete(&crossdomain.ProjectMapping{}, dal.Where("project_name = ? AND `table` = ?", "Dora", "boards")))
		rows := run(weekParams("2026-11-16", "2026-11-23"))
		require.Len(t, rows, 1)
		require.Equal(t, int64(1), rows[0].PrsMerged)
		require.Nil(t, rows[0].DefectsProdPer100)
		require.Nil(t, rows[0].DefectsStagingPer100)
	})

	t.Run("no production deployment in range has no production defect rate rather than zero", func(t *testing.T) {
		w := newWorld(t)
		svc := w.landingProject("NoProd")
		w.create(
			landingDeployment("jenkins:Deploy:6:1", "sha-s", "staging", "SUCCESS", "2026-11-03 10:00"),
			// a failed production run and one older than the 14 day look-back do not count
			landingDeployment("jenkins:Deploy:6:2", "sha-f", "production", "FAILURE", "2026-11-04 10:00"),
			landingDeployment("jenkins:Deploy:6:3", "sha-o", "production", "SUCCESS", "2026-10-01 10:00"),
			landingPR("github:GithubPullRequest:1:601", 601, "Add thing", "2026-11-05 10:00"),
		)
		w.create(landingIssue("jira:JiraIssue:6:1", "BUG", "2026-11-04 09:00")...)
		rows := runLanding[models.DoraSeriesRow](t, svc, models.QueryDoraSeries, "NoProd", weekParams("2026-11-02", "2026-11-09"))
		require.Len(t, rows, 1)
		require.Equal(t, int64(1), rows[0].PrsMerged)
		require.Equal(t, int64(1), rows[0].DefectsStaging)
		require.Nil(t, rows[0].DefectsProdPer100)
		requireFloatPtr(t, ptr(100), rows[0].DefectsStagingPer100, "staging per 100")
	})
}

// multiRepoDoraWeek seeds releases that each deploy two repositories under one deployment id, in the week of 2 November.
func (w *world) multiRepoDoraWeek(name string) *service.Insights {
	svc := w.landingProject(name)
	w.addOtherRepo(name)
	// the second release fails in both repos and the third succeeds, which recovers it
	w.multiRepoRelease("1", "SUCCESS", "2026-11-03 10:00", "2026-11-03 10:05")
	w.multiRepoRelease("2", "FAILURE", "2026-11-04 12:00", "2026-11-04 12:05")
	w.multiRepoRelease("3", "SUCCESS", "2026-11-04 18:00", "2026-11-04 18:05")
	return svc
}

// multiRepoRelease deploys the project's two repositories under one deployment id.
func (w *world) multiRepoRelease(n, result, first, second string) {
	a := landingDeployment("jenkins:Deploy:9:"+n+"a", "sha-"+n+"a", "production", result, first)
	b := landingDeployment("jenkins:Deploy:9:"+n+"b", "sha-"+n+"b", "production", result, second)
	b.RepoId, b.RepoUrl = landingOtherRepo, "https://github.com/acme/web"
	a.CicdDeploymentId, b.CicdDeploymentId = "rel-"+n, "rel-"+n
	w.create(a, b)
}

// multiRepoDoraRow returns the landing bucket and the Health rows for the same window.
func (w *world) multiRepoDoraRow(name string) (models.DoraSeriesRow, map[models.MetricKey]models.MetricRow) {
	svc := w.multiRepoDoraWeek(name)
	rows := runLanding[models.DoraSeriesRow](w.t, svc, models.QueryDoraSeries, name, weekParams("2026-11-02", "2026-11-09"))
	require.Len(w.t, rows, 1)
	health := map[models.MetricKey]models.MetricRow{}
	for _, key := range []models.MetricKey{models.MetricDeployFreqPerDay, models.MetricChangeFailureRate, models.MetricRecoveryHP50} {
		health[key] = w.runMetric(key, name, 7, at("2026-11-09 00:00"))
	}
	return rows[0], health
}

func TestLandingDoraSeriesCountsAMultiRepoReleaseOnceForDeploys(t *testing.T) {
	got, health := newWorld(t).multiRepoDoraRow("DoraMulti")
	requireFloatPtr(t, health[models.MetricDeployFreqPerDay].Numerator, ptr(float64(got.Deploys)), "deploys")
	require.Equal(t, int64(2), got.Deploys)
}

func TestLandingDoraSeriesCountsAMultiRepoReleaseOnceForChangeFailures(t *testing.T) {
	got, health := newWorld(t).multiRepoDoraRow("DoraMulti")
	cfr := health[models.MetricChangeFailureRate]
	requireFloatPtr(t, cfr.Numerator, ptr(float64(got.Failures)), "failures")
	requireFloatPtr(t, cfr.Value, got.ChangeFailureRate, "change failure rate")
	require.Equal(t, int64(1), got.Failures)
	requireFloatPtr(t, ptr(3), cfr.Denominator, "denominator")
}

func TestLandingDoraSeriesCountsAMultiRepoReleaseOnceForRecovery(t *testing.T) {
	got, health := newWorld(t).multiRepoDoraRow("DoraMulti")
	requireFloatPtr(t, health[models.MetricRecoveryHP50].Value, got.RecoveryP50H, "recovery")
	requireFloatPtr(t, ptr(6), got.RecoveryP50H, "recovery hours")
}

func TestLandingDoraSeriesAppliesTheIncidentRuleFromTheWeekOfTheFirstLink(t *testing.T) {
	w := newWorld(t)
	svc := w.landingProject("DoraRuleSwitch")
	w.create(
		// week of 2 November on the CI rule: two successes, a failure and the success that recovers it six hours later
		landingDeployment("jenkins:Deploy:8:1", "sha-1", "production", "SUCCESS", "2026-11-03 10:00"),
		landingDeployment("jenkins:Deploy:8:2", "sha-2", "production", "FAILURE", "2026-11-04 10:00"),
		landingDeployment("jenkins:Deploy:8:3", "sha-3", "production", "SUCCESS", "2026-11-04 16:00"),
		// week of 14 December: the first linked incident, resolved four hours after it opened
		landingDeployment("jenkins:Deploy:8:4", "sha-4", "production", "SUCCESS", "2026-12-15 10:00"),
		landingDeployment("jenkins:Deploy:8:5", "sha-5", "production", "SUCCESS", "2026-12-16 10:00"),
		cicdDeployment("dep-jenkins:Deploy:8:4", "2026-12-15 10:00"),
		&ticket.Incident{DomainEntity: domainlayer.DomainEntity{Id: "inc-8"}, CreatedDate: ptrTime("2026-12-15 11:00"), ResolutionDate: ptrTime("2026-12-15 15:00")},
		&crossdomain.ProjectIncidentDeploymentRelationship{DomainEntity: domainlayer.DomainEntity{Id: "inc-8"}, ProjectName: "DoraRuleSwitch", DeploymentId: "dep-jenkins:Deploy:8:4"},
	)
	rows := runLanding[models.DoraSeriesRow](t, svc, models.QueryDoraSeries, "DoraRuleSwitch", weekParams("2026-11-02", "2026-12-21"))
	byPeriod := map[string]models.DoraSeriesRow{}
	for _, row := range rows {
		byPeriod[row.Period] = row
	}

	early := byPeriod["2026-11-02"]
	health := map[models.MetricKey]models.MetricRow{}
	for _, key := range []models.MetricKey{models.MetricChangeFailureRate, models.MetricRecoveryHP50} {
		health[key] = w.runMetric(key, "DoraRuleSwitch", 7, at("2026-11-09 00:00"))
	}
	cfr := health[models.MetricChangeFailureRate]
	requireFloatPtr(t, cfr.Numerator, ptr(float64(early.Failures)), "early failures")
	requireFloatPtr(t, cfr.Value, early.ChangeFailureRate, "early change failure rate")
	requireFloatPtr(t, ptr(3.0), cfr.Denominator, "early denominator")
	requireFloatPtr(t, health[models.MetricRecoveryHP50].Value, early.RecoveryP50H, "early recovery")
	require.Equal(t, int64(1), early.Failures)
	requireFloatPtr(t, ptr(6), early.RecoveryP50H, "early recovery hours")

	// the linked week uses the incident rule: one of two deployments fails and recovery is the incident's four hours
	late := byPeriod["2026-12-14"]
	require.Equal(t, int64(2), late.Deploys)
	require.Equal(t, int64(1), late.Failures)
	requireFloatPtr(t, ptr(0.5), late.ChangeFailureRate, "late change failure rate")
	requireFloatPtr(t, ptr(4), late.RecoveryP50H, "late recovery hours")
}

func TestLandingDoraSeriesRevertFailures(t *testing.T) {
	w := newWorld(t)
	svc := w.landingProject("DoraRevert")
	w.create(
		landingDeployment("jenkins:Deploy:4:1", "sha-a", "production", "SUCCESS", "2026-11-03 10:00"),
		landingDeployment("jenkins:Deploy:4:2", "sha-b", "production", "SUCCESS", "2026-11-10 10:00"),
		// a revert two days after the first deploy fails it, a revert eight days after the second does not
		landingPR("github:GithubPullRequest:1:401", 401, "Revert first", "2026-11-05 10:00"),
		landingPR("github:GithubPullRequest:1:402", 402, "Revert second", "2026-11-18 10:00"),
	)
	rows := runLanding[models.DoraSeriesRow](t, svc, models.QueryDoraSeries, "DoraRevert", weekParams("2026-11-02", "2026-11-23"))
	byPeriod := map[string]models.DoraSeriesRow{}
	for _, row := range rows {
		byPeriod[row.Period] = row
	}
	first, second := byPeriod["2026-11-02"], byPeriod["2026-11-09"]
	require.Equal(t, int64(1), first.Deploys)
	require.Equal(t, int64(1), first.Failures)
	requireFloatPtr(t, ptr(1), first.ChangeFailureRate, "revert within 7 days")
	require.Equal(t, int64(1), second.Deploys)
	require.Zero(t, second.Failures)
	requireFloatPtr(t, ptr(0), second.ChangeFailureRate, "revert after 7 days")

	t.Run("a revert in another repository flags nothing", func(t *testing.T) {
		w := newWorld(t)
		svc := w.landingProject("DoraRevertRepo")
		w.addOtherRepo("DoraRevertRepo")
		w.create(
			landingDeployment("jenkins:Deploy:4:1", "sha-a", "production", "SUCCESS", "2026-11-03 10:00"),
			inOtherRepo(landingPR("github:GithubPullRequest:1:403", 403, "Revert elsewhere", "2026-11-05 10:00")),
		)
		rows := runLanding[models.DoraSeriesRow](t, svc, models.QueryDoraSeries, "DoraRevertRepo", weekParams("2026-11-02", "2026-11-09"))
		require.Len(t, rows, 1)
		require.Equal(t, int64(1), rows[0].Deploys)
		require.Zero(t, rows[0].Failures)
	})

	t.Run("only the latest deployment before a revert is flagged", func(t *testing.T) {
		w := newWorld(t)
		svc := w.landingProject("DoraRevertLatest")
		w.create(
			landingDeployment("jenkins:Deploy:4:1", "sha-a", "production", "SUCCESS", "2026-11-03 10:00"),
			landingDeployment("jenkins:Deploy:4:2", "sha-b", "production", "SUCCESS", "2026-11-04 10:00"),
			landingPR("github:GithubPullRequest:1:404", 404, "Revert latest", "2026-11-05 10:00"),
		)
		rows := runLanding[models.DoraSeriesRow](t, svc, models.QueryDoraSeries, "DoraRevertLatest", weekParams("2026-11-02", "2026-11-09"))
		require.Len(t, rows, 1)
		require.Equal(t, int64(2), rows[0].Deploys)
		require.Equal(t, int64(1), rows[0].Failures)
	})
}

func TestLandingDoraSeriesDoesNotMarkANoRepoDeploymentForARevertThatMatchedItsOwnRepo(t *testing.T) {
	w := newWorld(t)
	svc := w.landingProject("DoraRevertOwn")
	w.create(
		landingDeployment("jenkins:Deploy:4:1", "sha-a", "production", "SUCCESS", "2026-11-03 10:00"),
		noRepo(landingDeployment("jenkins:Deploy:4:2", "sha-b", "production", "SUCCESS", "2026-11-03 11:00")),
		landingPR("github:GithubPullRequest:1:405", 405, "Revert own", "2026-11-03 12:00"),
	)
	rows := runLanding[models.DoraSeriesRow](t, svc, models.QueryDoraSeries, "DoraRevertOwn", weekParams("2026-11-02", "2026-11-09"))
	require.Len(t, rows, 1)
	require.Equal(t, int64(2), rows[0].Deploys)
	require.Equal(t, int64(1), rows[0].Failures)
}

func TestLandingDoraStages(t *testing.T) {
	w := newWorld(t)
	svc := w.landingProject("Stages")
	stage := func(id, merged string, coding, pickup, review, deploy *int64) *crossdomain.ProjectPrMetric {
		return prMetric(id, "Stages", func(m *crossdomain.ProjectPrMetric) {
			m.PrMergedDate, m.PrCodingTime, m.PrPickupTime, m.PrReviewTime, m.PrDeployTime = ptrTime(merged), coding, pickup, review, deploy
		})
	}
	w.create(
		stage("github:GithubPullRequest:1:201", "2026-11-10 10:00", i64(120), i64(30), i64(60), i64(600)),
		stage("github:GithubPullRequest:1:202", "2026-11-12 10:00", i64(60), nil, i64(180), i64(1200)),
		stage("github:GithubPullRequest:1:203", "2026-11-03 10:00", i64(240), nil, nil, nil),
	)
	run := func(from, to string) []models.DoraStagesRow {
		return runLanding[models.DoraStagesRow](t, svc, models.QueryDoraStages, "Stages", rangeOnly(from, to))
	}
	t.Run("current and previous windows average each stage over its non-null values", func(t *testing.T) {
		rows := run("2026-11-09", "2026-11-16")
		require.Len(t, rows, 2)
		require.Equal(t, models.StageWindowCurrent, rows[0].Window)
		requireFloatPtr(t, ptr(1.5), rows[0].CodingH, "coding")
		requireFloatPtr(t, ptr(0.5), rows[0].PickupH, "pickup")
		requireFloatPtr(t, ptr(2), rows[0].ReviewH, "review")
		requireFloatPtr(t, ptr(15), rows[0].DeployH, "deploy")
		require.Equal(t, int64(2), rows[0].N)
		require.Equal(t, models.StageWindowPrevious, rows[1].Window)
		requireFloatPtr(t, ptr(4), rows[1].CodingH, "previous coding")
		require.Nil(t, rows[1].PickupH)
		require.Equal(t, int64(1), rows[1].N)
	})
	t.Run("an empty previous window gives null averages and n 0", func(t *testing.T) {
		rows := run("2026-11-02", "2026-11-09")
		require.Len(t, rows, 2)
		require.Equal(t, int64(1), rows[0].N)
		require.Equal(t, models.StageWindowPrevious, rows[1].Window)
		require.Nil(t, rows[1].CodingH)
		require.Nil(t, rows[1].DeployH)
		require.Zero(t, rows[1].N)
	})
}

func TestLandingCycleTimeHistogram(t *testing.T) {
	w := newWorld(t)
	svc := w.landingProject("Cycle")
	minutes := []int64{59, 60, 479, 480, 1439, 1440, 10079, 10080, 40319, 40320}
	for i, mins := range minutes {
		w.create(prMetric("github:GithubPullRequest:1:"+string(rune('a'+i)), "Cycle", func(m *crossdomain.ProjectPrMetric) {
			m.PrMergedDate, m.PrCycleTime = ptrTime("2026-11-05 10:00"), i64(mins)
		}))
	}
	// a PR without a cycle time and one merged outside the window are skipped
	w.create(
		prMetric("github:GithubPullRequest:1:x", "Cycle", func(m *crossdomain.ProjectPrMetric) { m.PrMergedDate = ptrTime("2026-11-05 10:00") }),
		prMetric("github:GithubPullRequest:1:y", "Cycle", func(m *crossdomain.ProjectPrMetric) {
			m.PrMergedDate, m.PrCycleTime = ptrTime("2026-12-05 10:00"), i64(10)
		}),
	)
	buckets := []models.CycleTimeBucket{models.CycleTimeLt1h, models.CycleTime1hTo8h, models.CycleTime8hTo1d, models.CycleTime1dTo1w, models.CycleTime1wTo4w, models.CycleTimeGte4w}
	run := func(from, to string) []models.CycleTimeHistogramRow {
		return runLanding[models.CycleTimeHistogramRow](t, svc, models.QueryCycleTimeHistogram, "Cycle", rangeOnly(from, to))
	}
	t.Run("each bucket edge lands in the right bucket", func(t *testing.T) {
		rows := run("2026-11-02", "2026-11-16")
		require.Len(t, rows, 6)
		wantPrs := []int64{1, 2, 2, 2, 2, 1}
		for i, row := range rows {
			require.Equal(t, buckets[i], row.Bucket)
			require.Equal(t, wantPrs[i], row.Prs, string(row.Bucket))
			require.InDelta(t, float64(wantPrs[i])/10, row.Share, 1e-9, string(row.Bucket))
		}
	})
	t.Run("an empty window still returns all six rows", func(t *testing.T) {
		rows := run("2026-01-05", "2026-01-12")
		require.Len(t, rows, 6)
		for i, row := range rows {
			require.Equal(t, buckets[i], row.Bucket)
			require.Zero(t, row.Prs)
			require.Zero(t, row.Share)
		}
	})
}

func TestLandingRecoverySummary(t *testing.T) {
	w := newWorld(t)
	svc := w.landingProject("Recovery")
	const prod = "production"
	w.create(
		landingDeployment("jenkins:Deploy:2:1", "sha-1", prod, "FAILURE", "2026-11-02 10:00"),
		landingDeployment("jenkins:Deploy:2:2", "sha-2", prod, "SUCCESS", "2026-11-02 12:00"),
		landingDeployment("jenkins:Deploy:2:3", "sha-3", prod, "FAILURE", "2026-11-03 10:00"),
		landingDeployment("jenkins:Deploy:2:4", "sha-4", prod, "SUCCESS", "2026-11-03 20:00"),
		landingDeployment("jenkins:Deploy:2:5", "sha-5", prod, "FAILURE", "2026-11-20 10:00"),
	)
	rows := runLanding[models.RecoverySummaryRow](t, svc, models.QueryRecoverySummary, "Recovery", rangeOnly("2026-11-01", "2026-12-01"))
	require.Len(t, rows, 1)
	requireFloatPtr(t, ptr(6), rows[0].MeanH, "mean")
	requireFloatPtr(t, ptr(2), rows[0].MedianH, "median")
	requireFloatPtr(t, ptr(10), rows[0].WorstH, "worst")
	require.Equal(t, int64(2), rows[0].N)

	empty := runLanding[models.RecoverySummaryRow](t, svc, models.QueryRecoverySummary, "Recovery", rangeOnly("2026-01-01", "2026-01-08"))
	require.Len(t, empty, 1)
	require.Nil(t, empty[0].MeanH)
	require.Zero(t, empty[0].N)
}

func TestLandingRecoverySummaryCountsAMultiRepoReleaseOnce(t *testing.T) {
	w := newWorld(t)
	svc := w.multiRepoDoraWeek("RecoveryMulti")
	rows := runLanding[models.RecoverySummaryRow](t, svc, models.QueryRecoverySummary, "RecoveryMulti", rangeOnly("2026-11-02", "2026-11-09"))
	require.Len(t, rows, 1)
	health := w.runMetric(models.MetricRecoveryHP50, "RecoveryMulti", 7, at("2026-11-09 00:00"))
	require.Equal(t, health.N, rows[0].N)
	requireFloatPtr(t, health.Value, rows[0].MedianH, "median")
	require.Equal(t, int64(1), rows[0].N)
}

func (w *world) seedPeriodPrs() *service.Insights {
	svc := w.landingProject("Prs")
	const prod = "production"
	account := "github:GithubAccount:1:"
	w.create(
		botAccount(),
		landingDeployment("jenkins:Deploy:3:1", "sha-a", prod, "SUCCESS", "2026-11-04 10:00"),
		landingDeployment("jenkins:Deploy:3:2", "sha-b", prod, "FAILURE", "2026-11-05 10:00"),
		landingDeployment("jenkins:Deploy:3:3", "sha-c", prod, "SUCCESS", "2026-11-06 10:00"),

		// 301 shipped in a failed deployment, 302 was reworked after review, 303 was never deployed, 304 is clean
		landingPR("github:GithubPullRequest:1:301", 301, "301", "2026-11-05 09:00"),
		landingPR("github:GithubPullRequest:1:302", 302, "302", "2026-11-07 09:00"),
		landingPR("github:GithubPullRequest:1:303", 303, "303", "2026-11-08 09:00"),
		landingPR("github:GithubPullRequest:1:304", 304, "304", "2026-11-06 09:00"),
		prMetric("github:GithubPullRequest:1:301", "Prs", func(m *crossdomain.ProjectPrMetric) {
			m.FirstCommitAuthoredDate, m.PrMergedDate, m.DeploymentCommitId = ptrTime("2026-11-05 00:00"), ptrTime("2026-11-05 09:00"), "jenkins:Deploy:3:2"
		}),
		prMetric("github:GithubPullRequest:1:302", "Prs", func(m *crossdomain.ProjectPrMetric) {
			m.PrMergedDate, m.DeploymentCommitId = ptrTime("2026-11-07 09:00"), "jenkins:Deploy:3:3"
		}),
		prMetric("github:GithubPullRequest:1:303", "Prs", func(m *crossdomain.ProjectPrMetric) { m.PrMergedDate = ptrTime("2026-11-08 09:00") }),
		prMetric("github:GithubPullRequest:1:304", "Prs", func(m *crossdomain.ProjectPrMetric) {
			m.PrMergedDate, m.DeploymentCommitId = ptrTime("2026-11-06 09:00"), "jenkins:Deploy:3:1"
		}),

		// 302 gets a human review on 4 November and a human commit after it
		&code.PullRequestComment{DomainEntity: domainlayer.DomainEntity{Id: "c1"}, PullRequestId: "github:GithubPullRequest:1:302", AccountId: account + "2", Type: "REVIEW", CreatedDate: at("2026-11-04 10:00")},
		&code.PullRequestCommit{PullRequestId: "github:GithubPullRequest:1:301", CommitSha: "c301", CommitAuthoredDate: at("2026-11-04 08:00")},
		&code.PullRequestCommit{PullRequestId: "github:GithubPullRequest:1:302", CommitSha: "c302a", CommitAuthoredDate: at("2026-11-03 08:00")},
		&code.PullRequestCommit{PullRequestId: "github:GithubPullRequest:1:302", CommitSha: "c302b", CommitAuthoredDate: at("2026-11-04 11:00")},
		&code.PullRequestCommit{PullRequestId: "github:GithubPullRequest:1:304", CommitSha: "c304", CommitAuthoredDate: at("2026-11-05 08:00")},

		// models: 301 one prompt with two models, 302 two prompts with different models, 304 one prompt with one model, 303 none
		aiPrompt("prompt-1", "claude-haiku-5-5,claude-opus-5-5"),
		aiPrompt("prompt-2", opus),
		aiPrompt("prompt-3", sonnet),
		aiPrompt("prompt-4", opus),
		&ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac1"}, CommitSha: "c301", PromptId: "prompt-1", FirstSeenAt: at("2026-11-03 08:00")},
		&ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac2"}, CommitSha: "c302a", PromptId: "prompt-2", FirstSeenAt: at("2026-11-03 08:00")},
		&ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac3"}, CommitSha: "c302b", PromptId: "prompt-3", FirstSeenAt: at("2026-11-03 08:00")},
		&ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac4"}, CommitSha: "c304", PromptId: "prompt-4", FirstSeenAt: at("2026-11-03 08:00")},
	)
	return svc
}

func aiPrompt(id, modelsUsed string) *ai.AiPrompt {
	return &ai.AiPrompt{
		DomainEntity: domainlayer.DomainEntity{Id: id}, Provider: "claude", SourceType: "otel", StartedAt: at("2026-11-03 08:00"), EndedAt: at("2026-11-03 08:00"),
		ModelsUsed: modelsUsed, EstimatedCostUsd: "0",
	}
}

func TestLandingPeriodPrs(t *testing.T) {
	w := newWorld(t)
	svc := w.seedPeriodPrs()
	run := func(limit, offset string) []models.PeriodPrRow {
		params := rangeOnly("2026-11-02", "2026-11-16")
		params["limit"], params["offset"] = limit, offset
		return runLanding[models.PeriodPrRow](t, svc, models.QueryPeriodPrs, "Prs", params)
	}

	t.Run("outcome, model and flags of each pull request, newest first", func(t *testing.T) {
		rows := run("50", "0")
		require.Len(t, rows, 4)
		type want struct {
			id, key, model string
			ai             bool
			outcome        models.PrOutcome
		}
		wants := []want{
			{"github:GithubPullRequest:1:303", "303", "", false, models.PrOutcomeNotDeployed},
			{"github:GithubPullRequest:1:302", "302", mixed, true, models.PrOutcomeReworked},
			{"github:GithubPullRequest:1:304", "304", opus, true, models.PrOutcomeClean},
			{"github:GithubPullRequest:1:301", "301", mixed, true, models.PrOutcomeFailedDeployment},
		}
		for i, want := range wants {
			require.Equal(t, want.id, rows[i].ID)
			require.Equal(t, want.key, rows[i].Key)
			require.Equal(t, want.model, rows[i].Model, want.key)
			require.Equal(t, want.ai, rows[i].Ai, want.key)
			require.Equal(t, want.outcome, rows[i].Outcome, want.key)
			require.Equal(t, "acme/api", rows[i].Repo)
			require.Equal(t, "https://github.com/acme/api/pull/"+want.key, rows[i].Url)
			require.Equal(t, int64(4), rows[i].Total)
		}
		requireFloatPtr(t, ptr(9), rows[3].ToMergeH, "time to merge of 301")
		require.Nil(t, rows[0].ToMergeH)
	})

	t.Run("limit 2 offset 2 returns the third and fourth rows with the same total", func(t *testing.T) {
		rows := run("2", "2")
		require.Len(t, rows, 2)
		require.Equal(t, "304", rows[0].Key)
		require.Equal(t, "301", rows[1].Key)
		require.Equal(t, int64(4), rows[0].Total)
		require.Equal(t, int64(4), rows[1].Total)
	})

	t.Run("limit 51 is a 400", func(t *testing.T) {
		params := rangeOnly("2026-11-02", "2026-11-16")
		params["limit"], params["offset"] = "51", "0"
		_, err := svc.RunQuery(context.Background(), service.Caller{Admin: true}, models.QueryRequest{Query: models.QueryPeriodPrs, Projects: []string{"Prs"}, Params: params})
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
	})
}

func TestLandingPeriodPrsLaterEvents(t *testing.T) {
	deploy := func(id, finished string) *devops.CicdDeploymentCommit {
		return landingDeployment("jenkins:Deploy:5:"+id, "sha-"+id, "production", "SUCCESS", finished)
	}
	pr := func(key int, title, merged, deployID string) []interface{} {
		id := "github:GithubPullRequest:1:" + strconv.Itoa(key)
		return []interface{}{
			landingPR(id, key, title, merged),
			prMetric(id, "LaterEvents", func(m *crossdomain.ProjectPrMetric) {
				m.PrMergedDate, m.DeploymentCommitId = ptrTime(merged), "jenkins:Deploy:5:"+deployID
			}),
		}
	}
	outcomeOf := func(t *testing.T, key string, seed func(w *world)) models.PrOutcome {
		w := newWorld(t)
		svc := w.landingProject("LaterEvents")
		seed(w)
		params := rangeOnly("2026-11-02", "2026-11-16")
		params["limit"], params["offset"] = "50", "0"
		rows := runLanding[models.PeriodPrRow](t, svc, models.QueryPeriodPrs, "LaterEvents", params)
		for _, row := range rows {
			if row.Key == key {
				return row.Outcome
			}
		}
		require.Fail(t, "pull request not listed", key)
		return ""
	}

	t.Run("a pull request deployed after the period end is clean", func(t *testing.T) {
		got := outcomeOf(t, "501", func(w *world) {
			w.create(deploy("1", "2026-11-18 10:00"))
			w.create(pr(501, "Late ship", "2026-11-15 09:00", "1")...)
		})
		require.Equal(t, models.PrOutcomeClean, got)
	})

	t.Run("a pull request reverted by title after the period end is a failed deployment", func(t *testing.T) {
		got := outcomeOf(t, "502", func(w *world) {
			w.create(deploy("1", "2026-11-04 10:00"))
			w.create(pr(502, "Fix cart", "2026-11-03 09:00", "1")...)
			w.create(landingPR("github:GithubPullRequest:1:900", 900, `Revert "Fix cart"`, "2026-11-19 10:00"))
		})
		require.Equal(t, models.PrOutcomeFailedDeployment, got)
	})

	t.Run("a deployment followed by a revert pull request within 7 days is a failed deployment", func(t *testing.T) {
		got := outcomeOf(t, "503", func(w *world) {
			w.create(deploy("1", "2026-11-13 10:00"))
			w.create(pr(503, "Add search", "2026-11-12 09:00", "1")...)
			w.create(landingPR("github:GithubPullRequest:1:901", 901, "Revert unrelated change", "2026-11-14 10:00"))
		})
		require.Equal(t, models.PrOutcomeFailedDeployment, got)
	})

	t.Run("a revert in another repository flags nothing", func(t *testing.T) {
		got := outcomeOf(t, "504", func(w *world) {
			w.addOtherRepo("LaterEvents")
			w.create(deploy("1", "2026-11-04 10:00"))
			w.create(pr(504, "Add cart", "2026-11-03 09:00", "1")...)
			w.create(inOtherRepo(landingPR("github:GithubPullRequest:1:902", 902, "Revert elsewhere", "2026-11-05 10:00")))
		})
		require.Equal(t, models.PrOutcomeClean, got)
	})

	t.Run("a revert of a longer title or of another repository's pull request flags nothing", func(t *testing.T) {
		got := outcomeOf(t, "507", func(w *world) {
			w.addOtherRepo("LaterEvents")
			w.create(
				landingPR("github:GithubPullRequest:1:507", 507, "Fix login", "2026-11-03 09:00"),
				inOtherRepo(landingPR("github:GithubPullRequest:1:904", 904, `Revert "Fix login timeout on mobile"`, "2026-11-04 09:00")),
				inOtherRepo(landingPR("github:GithubPullRequest:1:905", 905, `Revert "Fix login"`, "2026-11-04 09:00")),
				landingPR("github:GithubPullRequest:1:906", 906, `Revert "Fix login timeout"`, "2026-11-04 09:00"),
			)
		})
		require.Equal(t, models.PrOutcomeNotDeployed, got)
	})

	t.Run("only the latest deployment before a revert is a failed deployment", func(t *testing.T) {
		seed := func(w *world) {
			w.create(deploy("1", "2026-11-04 10:00"), deploy("2", "2026-11-06 10:00"))
			w.create(pr(505, "Add earlier", "2026-11-03 09:00", "1")...)
			w.create(pr(506, "Add later", "2026-11-05 09:00", "2")...)
			w.create(landingPR("github:GithubPullRequest:1:903", 903, "Revert something", "2026-11-08 10:00"))
		}
		require.Equal(t, models.PrOutcomeClean, outcomeOf(t, "505", seed))
		require.Equal(t, models.PrOutcomeFailedDeployment, outcomeOf(t, "506", seed))
	})

	t.Run("a linked incident replaces the CI rule and a revert by title still counts", func(t *testing.T) {
		seed := func(w *world) {
			w.create(deploy("1", "2026-11-04 10:00"), deploy("3", "2026-11-06 10:00"),
				landingDeployment("jenkins:Deploy:5:2", "sha-2", "production", "FAILURE", "2026-11-05 10:00"),
				cicdDeployment("dep-jenkins:Deploy:5:1", "2026-11-04 10:00"),
				&crossdomain.ProjectIncidentDeploymentRelationship{DomainEntity: domainlayer.DomainEntity{Id: "inc-1"}, ProjectName: "LaterEvents", DeploymentId: "dep-jenkins:Deploy:5:1"},
				landingPR("github:GithubPullRequest:1:900", 900, `Revert "Fix c"`, "2026-11-14 10:00"))
			w.create(pr(601, "Add a", "2026-11-03 09:00", "1")...)
			w.create(pr(602, "Add b", "2026-11-04 09:00", "2")...)
			w.create(pr(603, "Fix c", "2026-11-05 09:00", "3")...)
		}
		require.Equal(t, models.PrOutcomeFailedDeployment, outcomeOf(t, "601", seed))
		require.Equal(t, models.PrOutcomeNotDeployed, outcomeOf(t, "602", seed))
		require.Equal(t, models.PrOutcomeFailedDeployment, outcomeOf(t, "603", seed))
	})
}

func TestLandingAiVsOther(t *testing.T) {
	w := newWorld(t)
	svc := w.landingProject("Ai")
	const prod = "production"
	account := "github:GithubAccount:1:"
	pr := func(id string, key int, merged string, additions, deletions int) *code.PullRequest {
		row := landingPR(id, key, id, merged)
		row.Additions, row.Deletions = additions, deletions
		return row
	}
	w.create(
		botAccount(),
		landingDeployment("jenkins:Deploy:4:1", "sha-a", prod, "FAILURE", "2026-11-03 12:00"),
		landingDeployment("jenkins:Deploy:4:2", "sha-b", prod, "SUCCESS", "2026-11-04 22:00"),
		// the AI pull request: 10 hours to merge, 40 lines, one change request, one of two commits after the first review, a failed deploy
		pr("github:GithubPullRequest:1:401", 401, "2026-11-03 10:00", 30, 10),
		prMetric("github:GithubPullRequest:1:401", "Ai", func(m *crossdomain.ProjectPrMetric) {
			m.FirstCommitAuthoredDate, m.PrMergedDate, m.DeploymentCommitId = ptrTime("2026-11-03 00:00"), ptrTime("2026-11-03 10:00"), "jenkins:Deploy:4:1"
		}),
		&code.PullRequestComment{DomainEntity: domainlayer.DomainEntity{Id: "c401"}, PullRequestId: "github:GithubPullRequest:1:401", AccountId: account + "2", Type: "REVIEW", Status: "CHANGES_REQUESTED", CreatedDate: at("2026-11-03 06:00")},
		&code.PullRequestCommit{PullRequestId: "github:GithubPullRequest:1:401", CommitSha: "c401a", CommitAuthoredDate: at("2026-11-03 01:00")},
		&code.PullRequestCommit{PullRequestId: "github:GithubPullRequest:1:401", CommitSha: "c401b", CommitAuthoredDate: at("2026-11-03 08:00")},
		&ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac1"}, CommitSha: "c401a", PromptId: "prompt-1", FirstSeenAt: at("2026-11-03 08:00")},
		// the other pull request: 20 hours to merge, 100 lines, no change request, no rework, a good deploy
		pr("github:GithubPullRequest:1:402", 402, "2026-11-04 20:00", 80, 20),
		prMetric("github:GithubPullRequest:1:402", "Ai", func(m *crossdomain.ProjectPrMetric) {
			m.FirstCommitAuthoredDate, m.PrMergedDate, m.DeploymentCommitId = ptrTime("2026-11-04 00:00"), ptrTime("2026-11-04 20:00"), "jenkins:Deploy:4:2"
		}),
		&code.PullRequestComment{DomainEntity: domainlayer.DomainEntity{Id: "c402"}, PullRequestId: "github:GithubPullRequest:1:402", AccountId: account + "2", Type: "REVIEW", Status: "APPROVED", CreatedDate: at("2026-11-04 10:00")},
		&code.PullRequestCommit{PullRequestId: "github:GithubPullRequest:1:402", CommitSha: "c402a", CommitAuthoredDate: at("2026-11-04 01:00")},
		&code.PullRequestCommit{PullRequestId: "github:GithubPullRequest:1:402", CommitSha: "c402b", CommitAuthoredDate: at("2026-11-04 02:00")},
	)
	metrics := []models.AiVsOtherMetric{
		models.AiVsOtherLeadTimeP50H, models.AiVsOtherRework, models.AiVsOtherFailedDeployPer100,
		models.AiVsOtherReviewRoundsP50, models.AiVsOtherPrSizeLocP50,
	}
	run := func(from, to string) []models.AiVsOtherRow {
		return runLanding[models.AiVsOtherRow](t, svc, models.QueryAiVsOther, "Ai", rangeOnly(from, to))
	}

	t.Run("five rows with each side's figure", func(t *testing.T) {
		rows := run("2026-11-02", "2026-11-09")
		type want struct {
			ai, other *float64
			aiN, n    int64
		}
		wants := []want{
			{ptr(10), ptr(20), 1, 1},
			{ptr(0.5), ptr(0), 1, 1},
			{ptr(100), ptr(0), 1, 1},
			{ptr(2), nil, 1, 0},
			{ptr(40), ptr(100), 1, 1},
		}
		require.Len(t, rows, 5)
		for i, want := range wants {
			require.Equal(t, metrics[i], rows[i].Metric)
			requireFloatPtr(t, want.ai, rows[i].Ai, string(rows[i].Metric)+" ai")
			requireFloatPtr(t, want.other, rows[i].Other, string(rows[i].Metric)+" other")
			require.Equal(t, want.aiN, rows[i].AiN, string(rows[i].Metric))
			require.Equal(t, want.n, rows[i].OtherN, string(rows[i].Metric))
		}
	})

	t.Run("review rounds are the mean over reviewed pull requests only", func(t *testing.T) {
		commit := func(id, sha, when string) *code.PullRequestCommit {
			return &code.PullRequestCommit{PullRequestId: "github:GithubPullRequest:1:" + id, CommitSha: sha, CommitAuthoredDate: at(when)}
		}
		comment := func(id, pr, typ, status, when string) *code.PullRequestComment {
			return &code.PullRequestComment{DomainEntity: domainlayer.DomainEntity{Id: id}, PullRequestId: "github:GithubPullRequest:1:" + pr, AccountId: account + "2", Type: typ, Status: status, CreatedDate: at(when)}
		}
		aiCommit := func(id, sha string) *ai.AiCommit {
			return &ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: id}, CommitSha: sha, PromptId: "prompt-1", FirstSeenAt: at("2026-12-01 00:00")}
		}
		w.create(
			// AI: a diff comment then a commit, a change request then a commit, three rounds
			pr("github:GithubPullRequest:1:411", 411, "2026-12-02 12:00", 5, 5),
			commit("411", "c411a", "2026-12-02 01:00"), commit("411", "c411b", "2026-12-02 07:00"), commit("411", "c411c", "2026-12-02 11:00"),
			comment("c411a", "411", "DIFF", "", "2026-12-02 06:00"), comment("c411b", "411", "REVIEW", "CHANGES_REQUESTED", "2026-12-02 09:00"),
			aiCommit("ac411", "c411a"),
			// AI: one review followed by a commit, two rounds
			pr("github:GithubPullRequest:1:412", 412, "2026-12-03 12:00", 5, 5),
			commit("412", "c412a", "2026-12-03 01:00"), commit("412", "c412b", "2026-12-03 08:00"),
			comment("c412a", "412", "REVIEW", "COMMENTED", "2026-12-03 06:00"),
			aiCommit("ac412", "c412a"),
			// other: a comment with no commit after it, one round
			pr("github:GithubPullRequest:1:413", 413, "2026-12-04 12:00", 5, 5),
			commit("413", "c413a", "2026-12-04 01:00"), comment("c413a", "413", "NORMAL", "", "2026-12-04 06:00"),
			// other: no review at all, and one that was only approved, neither is counted
			pr("github:GithubPullRequest:1:414", 414, "2026-12-05 12:00", 5, 5),
			commit("414", "c414a", "2026-12-05 01:00"),
			pr("github:GithubPullRequest:1:415", 415, "2026-12-06 12:00", 5, 5),
			commit("415", "c415a", "2026-12-06 01:00"), comment("c415a", "415", "REVIEW", "APPROVED", "2026-12-06 06:00"),
		)
		rows := run("2026-12-01", "2026-12-08")
		require.Equal(t, models.AiVsOtherReviewRoundsP50, rows[3].Metric)
		requireFloatPtr(t, ptr(2.5), rows[3].Ai, "ai rounds")
		requireFloatPtr(t, ptr(1), rows[3].Other, "other rounds")
		require.Equal(t, int64(2), rows[3].AiN)
		require.Equal(t, int64(1), rows[3].OtherN)
	})

	t.Run("a linked incident replaces the CI rule", func(t *testing.T) {
		w.create(
			cicdDeployment("dep-jenkins:Deploy:4:2", "2026-11-04 22:00"),
			&crossdomain.ProjectIncidentDeploymentRelationship{DomainEntity: domainlayer.DomainEntity{Id: "inc-1"}, ProjectName: "Ai", DeploymentId: "dep-jenkins:Deploy:4:2"},
		)
		// a window not asked for before, so the cached result from the earlier subtests is not reused
		rows := run("2026-11-01", "2026-11-09")
		require.Equal(t, models.AiVsOtherFailedDeployPer100, rows[2].Metric)
		requireFloatPtr(t, ptr(0), rows[2].Ai, "ai")
		requireFloatPtr(t, ptr(100), rows[2].Other, "other")
	})

	t.Run("an empty window still returns the five rows", func(t *testing.T) {
		rows := run("2026-01-05", "2026-01-12")
		require.Len(t, rows, 5)
		for i, row := range rows {
			require.Equal(t, metrics[i], row.Metric)
			require.Nil(t, row.Ai)
			require.Nil(t, row.Other)
			require.Zero(t, row.AiN)
			require.Zero(t, row.OtherN)
		}
	})
}

// noRepo strips the repo id and url from a deployment.
func noRepo(d *devops.CicdDeploymentCommit) *devops.CicdDeploymentCommit {
	d.RepoId, d.RepoUrl = "", ""
	return d
}

func TestLandingDoraSeriesMarksTheLatestDeploymentWithNoKnownRepo(t *testing.T) {
	run := func(t *testing.T, seed ...interface{}) models.DoraSeriesRow {
		w := newWorld(t)
		svc := w.landingProject("DoraNoRepo")
		w.create(seed...)
		w.create(landingPR("github:GithubPullRequest:1:411", 411, "Revert something", "2026-11-05 10:00"))
		rows := runLanding[models.DoraSeriesRow](t, svc, models.QueryDoraSeries, "DoraNoRepo", weekParams("2026-11-02", "2026-11-09"))
		require.Len(t, rows, 1)
		return rows[0]
	}

	t.Run("alone", func(t *testing.T) {
		row := run(t, noRepo(landingDeployment("jenkins:Deploy:4:1", "sha-a", "production", "SUCCESS", "2026-11-03 10:00")))
		require.Equal(t, int64(1), row.Deploys)
		require.Equal(t, int64(1), row.Failures)
	})

	t.Run("a later deployment with a known repo takes the mark", func(t *testing.T) {
		row := run(t,
			noRepo(landingDeployment("jenkins:Deploy:4:1", "sha-a", "production", "SUCCESS", "2026-11-03 10:00")),
			landingDeployment("jenkins:Deploy:4:2", "sha-b", "production", "SUCCESS", "2026-11-04 10:00"),
		)
		require.Equal(t, int64(2), row.Deploys)
		require.Equal(t, int64(1), row.Failures)
	})
}

func TestLandingDoraSeriesMatchesDefectTypesByWholeWord(t *testing.T) {
	w := newWorld(t)
	svc := w.landingProject("DoraDefectWords")
	w.create(landingDeployment("jenkins:Deploy:4:1", "sha-a", "production", "SUCCESS", "2026-11-03 10:00"))
	for id, original := range map[string]string{"jira:JiraIssue:7:1": "Bugfix task", "jira:JiraIssue:7:2": "Production Bugs"} {
		w.create(
			&ticket.Issue{DomainEntity: domainlayer.DomainEntity{Id: id}, Type: "REQUIREMENT", OriginalType: original, CreatedDate: ptrTime("2026-11-04 09:00")},
			&ticket.BoardIssue{BoardId: landingBoard, IssueId: id},
		)
	}
	rows := runLanding[models.DoraSeriesRow](t, svc, models.QueryDoraSeries, "DoraDefectWords", weekParams("2026-11-02", "2026-11-09"))
	require.Len(t, rows, 1)
	require.Equal(t, int64(1), rows[0].DefectsProd)
}

// deployedPrOutcome seeds deployments, a pull request shipped by the first one and a later revert, and returns its outcome.
func deployedPrOutcome(t *testing.T, deployments ...*devops.CicdDeploymentCommit) models.PrOutcome {
	return deployedPrOutcomeWith(t, nil, deployments...)
}

// deployedPrOutcomeWith is deployedPrOutcome with extra rows seeded.
func deployedPrOutcomeWith(t *testing.T, extra []interface{}, deployments ...*devops.CicdDeploymentCommit) models.PrOutcome {
	w := newWorld(t)
	svc := w.landingProject("PrRepo")
	w.create(extra...)
	for _, d := range deployments {
		w.create(d)
	}
	const id = "github:GithubPullRequest:1:701"
	w.create(
		landingPR(id, 701, "Add cart", "2026-11-03 09:00"),
		prMetric(id, "PrRepo", func(m *crossdomain.ProjectPrMetric) {
			m.PrMergedDate, m.DeploymentCommitId = ptrTime("2026-11-03 09:00"), deployments[0].Id
		}),
		landingPR("github:GithubPullRequest:1:910", 910, "Revert something", "2026-11-08 10:00"),
	)
	params := rangeOnly("2026-11-02", "2026-11-08")
	params["limit"], params["offset"] = "50", "0"
	rows := runLanding[models.PeriodPrRow](t, svc, models.QueryPeriodPrs, "PrRepo", params)
	require.Len(t, rows, 1)
	return rows[0].Outcome
}

func TestLandingPeriodPrsResolvesTheDeploymentRepoByUrl(t *testing.T) {
	deploy := landingDeployment("jenkins:Deploy:7:1", "sha-a", "production", "SUCCESS", "2026-11-04 10:00")
	deploy.RepoId = deploy.RepoUrl
	require.Equal(t, models.PrOutcomeFailedDeployment, deployedPrOutcome(t, deploy))
}

func TestLandingPeriodPrsMarksTheLatestDeploymentWithNoKnownRepo(t *testing.T) {
	unknown := func() *devops.CicdDeploymentCommit {
		return noRepo(landingDeployment("jenkins:Deploy:7:1", "sha-a", "production", "SUCCESS", "2026-11-04 10:00"))
	}
	t.Run("alone", func(t *testing.T) {
		require.Equal(t, models.PrOutcomeFailedDeployment, deployedPrOutcome(t, unknown()))
	})
	t.Run("a later deployment with a known repo takes the mark", func(t *testing.T) {
		later := landingDeployment("jenkins:Deploy:7:2", "sha-b", "production", "SUCCESS", "2026-11-06 10:00")
		require.Equal(t, models.PrOutcomeClean, deployedPrOutcome(t, unknown(), later))
	})
}

func TestLandingPeriodPrsDoesNotMarkANoRepoDeploymentForARevertThatMatchedItsOwnRepo(t *testing.T) {
	unknown := noRepo(landingDeployment("jenkins:Deploy:7:2", "sha-b", "production", "SUCCESS", "2026-11-08 09:00"))
	known := landingDeployment("jenkins:Deploy:7:1", "sha-a", "production", "SUCCESS", "2026-11-08 08:00")
	require.Equal(t, models.PrOutcomeClean, deployedPrOutcome(t, unknown, known))
}

func TestLandingPeriodPrsKeepsAnUnmappedRepoApart(t *testing.T) {
	const unmapped = "github:GithubRepo:1:300"
	deploy := landingDeployment("jenkins:Deploy:7:1", "sha-a", "production", "SUCCESS", "2026-11-04 10:00")
	deploy.RepoId, deploy.RepoUrl = unmapped, "https://github.com/acme/other"
	repo := &code.Repo{DomainEntity: domainlayer.DomainEntity{Id: unmapped}, Name: "acme/other", Url: deploy.RepoUrl}
	require.Equal(t, models.PrOutcomeClean, deployedPrOutcomeWith(t, []interface{}{repo}, deploy))
}

func TestLandingRevertTitlesMayCarryThePullRequestNumber(t *testing.T) {
	w := newWorld(t)
	svc := w.landingProject("RevertNumber")
	w.create(
		landingPR("github:GithubPullRequest:1:11", 11, "Fix login", "2026-11-03 09:00"),
		landingPR("github:GithubPullRequest:1:12", 12, "Fix cart", "2026-11-03 09:00"),
		// same title as 12, but no revert names its number
		landingPR("github:GithubPullRequest:1:15", 15, "Fix cart", "2026-11-03 09:00"),
		landingPR("github:GithubPullRequest:1:13", 13, `Revert "Fix login (#11)"`, "2026-11-04 09:00"),
		landingPR("github:GithubPullRequest:1:14", 14, `Revert "Fix cart (pull request #12)"`, "2026-11-04 09:00"),
	)
	params := rangeOnly("2026-11-02", "2026-11-09")
	sides := runLanding[models.AiVsOtherRow](t, svc, models.QueryAiVsOther, "RevertNumber", params)
	require.Equal(t, models.AiVsOtherFailedDeployPer100, sides[2].Metric)
	require.Equal(t, int64(5), sides[2].OtherN)
	requireFloatPtr(t, ptr(40), sides[2].Other, "failed per 100")

	params["limit"], params["offset"] = "50", "0"
	got := map[string]models.PrOutcome{}
	for _, row := range runLanding[models.PeriodPrRow](t, svc, models.QueryPeriodPrs, "RevertNumber", params) {
		got[row.Key] = row.Outcome
	}
	require.Equal(t, models.PrOutcomeFailedDeployment, got["11"])
	require.Equal(t, models.PrOutcomeFailedDeployment, got["12"])
	require.Equal(t, models.PrOutcomeNotDeployed, got["15"])
}

func TestLandingReworkFollowsTheHealthRule(t *testing.T) {
	params := rangeOnly(fixedNow.AddDate(0, 0, -28).Format("2006-01-02"), fixedNow.AddDate(0, 0, 1).Format("2006-01-02"))
	prParams := rangeOnly(params["from"], params["to"])
	prParams["limit"], prParams["offset"] = "50", "0"
	const day = minutesPerDay
	aiCommit := func(sha string) *ai.AiCommit {
		return &ai.AiCommit{DomainEntity: domainlayer.DomainEntity{Id: "ac-" + sha}, CommitSha: sha, FirstSeenAt: at("2026-11-01 00:00")}
	}

	t.Run("a line comment before the merge followed by a commit is rework", func(t *testing.T) {
		w := newWorld(t)
		svc := w.actionProject("Act")
		w.create(actionPR("d1", ago(2*day), nil), prComment("k1", prID("d1"), actionReviewer, "DIFF", "", ago(2*day+600)), aiCommit("sha-d1-1"))
		w.create(prCommit(prID("d1"), "sha-d1-1", "dev@example.test", ago(2*day+700))...)
		w.create(prCommit(prID("d1"), "sha-d1-2", "dev@example.test", ago(2*day+300))...)

		health := w.runMetric(models.MetricReworkRate, "Act", 28, fixedNow)
		requireFloatPtr(t, ptr(0.5), health.Value, "health rework")
		sides := runLanding[models.AiVsOtherRow](t, svc, models.QueryAiVsOther, "Act", params)
		require.Equal(t, models.AiVsOtherRework, sides[1].Metric)
		requireFloatPtr(t, health.Value, sides[1].Ai, "ai rework")
		rows := runLanding[models.PeriodPrRow](t, svc, models.QueryPeriodPrs, "Act", prParams)
		require.Len(t, rows, 1)
		require.Equal(t, models.PrOutcomeReworked, rows[0].Outcome)
		items := itemsOf(actionRows(t, svc, "Act", "all", 100, 0), models.ActionTypeAiPrReworked)
		require.Len(t, items, 1)
		requireFloatPtr(t, health.Value, items[prID("d1")].Share, "queue share")
	})

	t.Run("a review after the merge and a GitLab bot commit are not rework", func(t *testing.T) {
		w := newWorld(t)
		svc := w.actionProject("Act")
		// e1 is reviewed after its merge, e2 gets only a bot's commit after its review
		w.create(actionPR("e1", ago(3*day), nil), review("k2", "e1", actionReviewer, ago(2*day)), aiCommit("sha-e1-1"))
		w.create(prCommit(prID("e1"), "sha-e1-1", "dev@example.test", ago(day))...)
		w.create(actionPR("e2", ago(3*day), nil), review("k3", "e2", actionReviewer, ago(3*day+600)), aiCommit("sha-e2-1"))
		w.create(prCommit(prID("e2"), "sha-e2-1", "dev@example.test", ago(3*day+700))...)
		w.create(prCommit(prID("e2"), "sha-e2-2", "project_9_bot_x@noreply.example.test", ago(3*day+300))...)

		rows := runLanding[models.PeriodPrRow](t, svc, models.QueryPeriodPrs, "Act", prParams)
		require.Len(t, rows, 2)
		for _, row := range rows {
			require.Equal(t, models.PrOutcomeNotDeployed, row.Outcome, row.Key)
		}
		require.Empty(t, itemsOf(actionRows(t, svc, "Act", "all", 100, 0), models.ActionTypeAiPrReworked))
		sides := runLanding[models.AiVsOtherRow](t, svc, models.QueryAiVsOther, "Act", params)
		require.Equal(t, models.AiVsOtherRework, sides[1].Metric)
		requireFloatPtr(t, ptr(0), sides[1].Ai, "ai rework")
	})
}

func TestLandingDoraSeriesLeavesDefectRatesEmptyWithoutBoardIssues(t *testing.T) {
	w := newWorld(t)
	svc := w.landingProject("DoraNoIssues")
	w.create(
		landingDeployment("jenkins:Deploy:1:1", "sha-a", "production", "SUCCESS", "2026-11-03 10:00"),
		landingPR("github:GithubPullRequest:1:101", 101, "101", "2026-11-03 09:00"),
	)
	rows := runLanding[models.DoraSeriesRow](t, svc, models.QueryDoraSeries, "DoraNoIssues", weekParams("2026-11-02", "2026-11-09"))
	require.Len(t, rows, 1)
	require.Nil(t, rows[0].DefectsProdPer100)
	require.Nil(t, rows[0].DefectsStagingPer100)
	require.Nil(t, w.runMetric(models.MetricEscapedDefectRate, "DoraNoIssues", 7, at("2026-11-09 00:00")).Value)
}
