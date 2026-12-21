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
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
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

func (w *world) flushMetricTables() {
	for _, table := range []dal.Tabler{
		&models.ProjectSetting{}, &crossdomain.ProjectMapping{}, &crossdomain.ProjectPrMetric{},
		&crossdomain.ProjectIncidentDeploymentRelationship{}, &crossdomain.Account{},
		&devops.CicdDeploymentCommit{}, &devops.CICDDeployment{}, &code.PullRequest{}, &code.PullRequestComment{}, &code.PullRequestCommit{},
		&code.Ref{}, &code.Commit{}, &codequality.CqIssue{}, &codequality.CqFileMetrics{},
		&ticket.Issue{}, &ticket.BoardIssue{}, &ticket.IssueLabel{}, &ticket.IssueChangelogs{}, &ticket.Incident{},
	} {
		w.tester.FlushTabler(table)
	}
}

func (w *world) importThroughputFixtures() {
	w.flushMetricTables()
	w.tester.ImportCsvIntoTabler("./metric_tables/project_mapping.csv", &crossdomain.ProjectMapping{})
	w.tester.ImportCsvIntoTabler("./metric_tables/cicd_deployment_commits.csv", &devops.CicdDeploymentCommit{})
	w.tester.ImportCsvIntoTabler("./metric_tables/project_pr_metrics.csv", &crossdomain.ProjectPrMetric{})
	w.tester.ImportCsvIntoTabler("./metric_tables/pull_requests.csv", &code.PullRequest{})
	w.tester.ImportCsvIntoTabler("./metric_tables/cq_issues.csv", &codequality.CqIssue{})
}

func (w *world) settingsStore() *service.ProjectSettingsStore {
	store, err := service.NewProjectSettingsStore(w.tester.Dal)
	require.NoError(w.t, err)
	return store
}

func (w *world) metricReader() *service.MetricReader {
	reader, err := service.NewMetricReader(w.reader(), w.tester.Log, time.Now, w.settingsStore())
	require.NoError(w.t, err)
	return reader
}

func (w *world) runMetric(key models.MetricKey, project string, days int, to time.Time) models.MetricRow {
	for _, metric := range service.DefaultMetrics() {
		if metric.Key != key {
			continue
		}
		row, err := w.metricReader().Run(context.Background(), metric, project, service.MetricWindow{From: to.AddDate(0, 0, -days), To: to})
		require.NoError(w.t, err)
		return row
	}
	require.FailNow(w.t, "unknown metric", key)
	return models.MetricRow{}
}

func requireFloat(t *testing.T, want *float64, got *float64, msg string) {
	if want == nil {
		require.Nil(t, got, msg)
		return
	}
	require.NotNil(t, got, msg)
	require.InDelta(t, *want, *got, 1e-6, msg)
}

func ptr(v float64) *float64 { return &v }

type wantRow struct {
	value, numerator, denominator *float64
	n                             int64
	extras                        map[string]*float64
}

func requireRow(t *testing.T, want wantRow, got models.MetricRow) {
	requireFloat(t, want.value, got.Value, "value")
	requireFloat(t, want.numerator, got.Numerator, "numerator")
	requireFloat(t, want.denominator, got.Denominator, "denominator")
	require.Equal(t, want.n, got.N, "n")
	require.Len(t, got.Extras, len(want.extras))
	for name, v := range want.extras {
		requireFloat(t, v, got.Extras[name], name)
	}
}

func TestDeployFreqPerDay(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	// d1 and d3 of sha-a, d4 in a second production env, and d8; d2 repeats d1 within the hour
	requireRow(t, wantRow{value: ptr(4.0 / 28), n: 4, numerator: ptr(4), denominator: ptr(28)}, w.runMetric(models.MetricDeployFreqPerDay, "p1", 28, fixedNow))

	require.NoError(t, w.settingsStore().Put("p1", service.ProjectSettings{Timezone: service.DefaultTimezone, ProductionEnvironments: []string{"prod", "theology"}}, "test"))
	requireRow(t, wantRow{value: ptr(5.0 / 28), n: 5, numerator: ptr(5), denominator: ptr(28)}, w.runMetric(models.MetricDeployFreqPerDay, "p1", 28, fixedNow))

	requireRow(t, wantRow{value: ptr(1.0 / 28), n: 1, numerator: ptr(1), denominator: ptr(28)}, w.runMetric(models.MetricDeployFreqPerDay, "p2", 28, fixedNow))
	// p3 has no deployment source at all
	requireRow(t, wantRow{}, w.runMetric(models.MetricDeployFreqPerDay, "p3", 28, fixedNow))

	// p5 has deployment rows, but only staging ones; p6 only rows older than the 120-day lookback
	staging := successfulDeployment("d20", "dep20", "sha-s", "2026-12-01 10:00")
	staging.CicdScopeId, staging.Environment = "scope-5", "staging"
	old := successfulDeployment("d21", "dep21", "sha-o", "2026-07-01 10:00")
	old.CicdScopeId = "scope-6"
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p5", Table: "cicd_scopes", RowId: "scope-5"},
		&crossdomain.ProjectMapping{ProjectName: "p6", Table: "cicd_scopes", RowId: "scope-6"},
		staging, old,
	)
	requireRow(t, wantRow{value: ptr(0), n: 0, numerator: ptr(0), denominator: ptr(28)}, w.runMetric(models.MetricDeployFreqPerDay, "p5", 28, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricDeployFreqPerDay, "p6", 28, fixedNow))
}

func TestLeadTimeHP50(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	// pr1..pr5 took 10, 20, 30, 40 and 100 hours to deploy; pr6 is linked to staging; pr7 is another project's
	want := wantRow{value: ptr(30), n: 5, extras: map[string]*float64{"p85_h": ptr(100), "to_merge_p50_h": ptr(4)}}
	requireRow(t, want, w.runMetric(models.MetricLeadTimeHP50, "p1", 28, fixedNow))

	empty := wantRow{extras: map[string]*float64{"p85_h": nil, "to_merge_p50_h": nil}}
	requireRow(t, empty, w.runMetric(models.MetricLeadTimeHP50, "p3", 28, fixedNow))
}

func TestChangeFailureRate(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	// five counted successes plus the failure f1; the cancelled f2 is out; only d8 is followed by a revert or hotfix, once
	requireRow(t, wantRow{value: ptr(2.0 / 6), n: 6, numerator: ptr(2), denominator: ptr(6)}, w.runMetric(models.MetricChangeFailureRate, "p1", 90, fixedNow))

	// one linked incident switches the project to the native rule: d3 of five counted successes
	w.create(
		cicdDeployment("dep3", "2026-12-01 12:20"),
		&crossdomain.ProjectIncidentDeploymentRelationship{DomainEntity: domainlayer.DomainEntity{Id: "incident-1"}, ProjectName: "p1", DeploymentId: "dep3"},
	)
	requireRow(t, wantRow{value: ptr(0.2), n: 5, numerator: ptr(1), denominator: ptr(5)}, w.runMetric(models.MetricChangeFailureRate, "p1", 90, fixedNow))
}

func TestChangeFailureRateIgnoresIncidentLinksOnLaterDeployments(t *testing.T) {
	w := newWorld(t)
	w.flushMetricTables()
	w.tester.ImportCsvIntoTabler("./metric_tables/project_mapping.csv", &crossdomain.ProjectMapping{})
	failed := successfulDeployment("n2", "dep-n2", "sha-n2", "2026-11-10 10:00")
	failed.Result, failed.OriginalResult = "FAILURE", "FAILURE"
	w.create(
		successfulDeployment("n1", "dep-n1", "sha-n1", "2026-11-05 10:00"), failed,
		successfulDeployment("n3", "dep-n3", "sha-n3", "2026-11-15 10:00"),
	)
	november := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	// three counted production deployments in November, one of them a CI failure
	requireRow(t, wantRow{value: ptr(1.0 / 3), n: 3, numerator: ptr(1), denominator: ptr(3)}, w.runMetric(models.MetricChangeFailureRate, "p1", 30, november))

	// an incident linked to a December deployment does not switch November to the incident rule
	w.create(
		successfulDeployment("dec", "dep-dec", "sha-dec", "2026-12-05 10:00"), cicdDeployment("dep-dec", "2026-12-05 10:00"),
		&crossdomain.ProjectIncidentDeploymentRelationship{DomainEntity: domainlayer.DomainEntity{Id: "incident-dec"}, ProjectName: "p1", DeploymentId: "dep-dec"},
	)
	requireRow(t, wantRow{value: ptr(1.0 / 3), n: 3, numerator: ptr(1), denominator: ptr(3)}, w.runMetric(models.MetricChangeFailureRate, "p1", 30, november))
}

func TestChangeFailureRateRevertFlagsOnlyTheLatestDeploymentOfItsRepo(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	w.create(&crossdomain.ProjectMapping{ProjectName: "p7", Table: "repos", RowId: "repo-8"})
	deploy := func(id, repo, sha, finished string) *devops.CicdDeploymentCommit {
		row := prodSuccessIn("scope-7", id, sha, finished)
		row.RepoId = repo
		return row
	}
	revert := func(id, repo, merged string) *code.PullRequest {
		row := mergedPR(id, repo, "acct:1", "2026-12-02 00:00", merged, 1)
		row.Title = `Revert "x"`
		return row
	}
	// a revert in repo-8, which has no deployment, leaves the repo-7 deployment alone
	w.create(deploy("c1", "repo-7", "sha-c1", "2026-12-01 10:00"), revert("rv9", "repo-8", "2026-12-03 00:00"))
	requireRow(t, wantRow{value: ptr(0), n: 1, numerator: ptr(0), denominator: ptr(1)}, w.runMetric(models.MetricChangeFailureRate, "p7", 28, fixedNow))

	// two deployments of repo-7 within a week before one revert: only the later one fails
	w.create(
		deploy("c2", "repo-7", "sha-c2", "2026-12-04 10:00"),
		deploy("c3", "repo-7", "sha-c3", "2026-12-05 10:00"),
		revert("rv10", "repo-7", "2026-12-06 00:00"),
	)
	requireRow(t, wantRow{value: ptr(1.0 / 3), n: 3, numerator: ptr(1), denominator: ptr(3)}, w.runMetric(models.MetricChangeFailureRate, "p7", 28, fixedNow))
}

// unknownRepoDeployment is a successful prod deployment on scope-7 that names no repository.
func unknownRepoDeployment(id, sha, finished string) *devops.CicdDeploymentCommit {
	row := prodSuccessIn("scope-7", id, sha, finished)
	row.RepoId, row.RepoUrl = "", ""
	return row
}

func repoSevenRevert(merged string) *code.PullRequest {
	row := mergedPR("rv30", "repo-7", "acct:1", "2026-12-01 00:00", merged, 1)
	row.Title = `Revert "x"`
	return row
}

func TestChangeFailureRateResolvesTheRepoByUrl(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.tester.FlushTabler(&code.Repo{})
	w.mapProject7()
	url := "https://github.com/acme/seven"
	deploy := prodSuccessIn("scope-7", "u1", "sha-u1", "2026-12-01 10:00")
	deploy.RepoId, deploy.RepoUrl = url, url
	w.create(&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: "repo-7"}, Url: url}, deploy, repoSevenRevert("2026-12-02 10:00"))
	requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricChangeFailureRate, "p7", 28, fixedNow))
}

func TestChangeFailureRateMarksTheLatestDeploymentWithNoKnownRepo(t *testing.T) {
	t.Run("alone", func(t *testing.T) {
		w := newWorld(t)
		w.importThroughputFixtures()
		w.mapProject7()
		w.create(unknownRepoDeployment("n1", "sha-n1", "2026-12-01 10:00"), repoSevenRevert("2026-12-02 10:00"))
		requireRow(t, wantRow{value: ptr(1), n: 1, numerator: ptr(1), denominator: ptr(1)}, w.runMetric(models.MetricChangeFailureRate, "p7", 28, fixedNow))
	})
	t.Run("before a deployment of the reverted repo", func(t *testing.T) {
		w := newWorld(t)
		w.importThroughputFixtures()
		w.mapProject7()
		known := prodSuccessIn("scope-7", "n2", "sha-n2", "2026-12-02 10:00")
		known.RepoId = "repo-7"
		w.create(unknownRepoDeployment("n1", "sha-n1", "2026-12-01 10:00"), known, repoSevenRevert("2026-12-03 10:00"))
		requireRow(t, wantRow{value: ptr(0.5), n: 2, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricChangeFailureRate, "p7", 28, fixedNow))
	})
}

func TestChangeFailureRateDoesNotMarkANoRepoDeploymentForARevertThatMatchedItsOwnRepo(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	known := prodSuccessIn("scope-7", "o1", "sha-o1", "2026-12-01 10:00")
	known.RepoId = "repo-7"
	w.create(known, unknownRepoDeployment("o2", "sha-o2", "2026-12-01 11:00"), repoSevenRevert("2026-12-01 12:00"))
	requireRow(t, wantRow{value: ptr(0.5), n: 2, numerator: ptr(1), denominator: ptr(2)}, w.runMetric(models.MetricChangeFailureRate, "p7", 28, fixedNow))
}

func TestRedeploysWithNoRepoIdFoldPerRepoUrl(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.tester.FlushTabler(&code.Repo{})
	w.mapProject7()
	w.create(
		&crossdomain.ProjectMapping{ProjectName: "p7", Table: "repos", RowId: "repo-8"},
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: "repo-7"}, Url: "https://github.com/acme/seven.git"},
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: "repo-8"}, Url: "https://github.com/acme/eight"},
	)
	deploy := func(id, url, sha, finished string) *devops.CicdDeploymentCommit {
		row := unknownRepoDeployment(id, sha, finished)
		row.RepoUrl = url
		return row
	}
	// two repos are redeployed in turn, and the URLs differ from the stored ones only by .git
	w.create(
		deploy("g1", "https://github.com/acme/seven", "sha-7", "2026-12-01 10:00"),
		deploy("g2", "https://github.com/acme/eight.git", "sha-8", "2026-12-01 10:05"),
		deploy("g3", "https://github.com/acme/seven", "sha-7", "2026-12-01 10:10"),
		deploy("g4", "https://github.com/acme/eight.git", "sha-8", "2026-12-01 10:15"),
	)
	requireRow(t, wantRow{value: ptr(2.0 / 28), n: 2, numerator: ptr(2), denominator: ptr(28)}, w.runMetric(models.MetricDeployFreqPerDay, "p7", 28, fixedNow))
}

func TestFailedRetriesOfOneShaCountOnce(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	failure := func(id, finished string) *devops.CicdDeploymentCommit {
		row := successfulDeployment(id, "dep-"+id, "sha-r", finished)
		row.Result, row.OriginalResult = "FAILURE", "FAILURE"
		return row
	}
	w.create(
		// three failures 10 minutes apart merge into one, the fourth comes two hours later
		failure("x1", "2026-12-06 10:00"), failure("x2", "2026-12-06 10:10"), failure("x3", "2026-12-06 10:20"), failure("x4", "2026-12-06 12:30"),
		successfulDeployment("x5", "dep-x5", "sha-r", "2026-12-06 13:00"),
	)
	// two failures and the success make three runs
	requireRow(t, wantRow{value: ptr(2.0 / 3), n: 3, numerator: ptr(2), denominator: ptr(3)}, w.runMetric(models.MetricChangeFailureRate, "p1", 90, fixedNow))
	// recovery takes 3 hours from the first failure and 30 minutes from the second
	requireRow(t, wantRow{value: ptr(0.5), n: 2}, w.runMetric(models.MetricRecoveryHP50, "p1", 90, fixedNow))
}

func TestVulnerabilityMetricsAreRebuiltAtTheEnd(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	earlier := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

	// v2 is open on 15 November and closed by 1 December
	requireRow(t, wantRow{value: ptr(2), n: 1}, w.runMetric(models.MetricCriticalVulnOpen, "p1", 0, earlier))
	requireRow(t, wantRow{value: ptr(1), n: 1}, w.runMetric(models.MetricCriticalVulnOpen, "p1", 0, fixedNow))

	// ages are 45 and 36 days on the earlier end, and 69 and 19 days on the later one
	requireRow(t, wantRow{value: ptr(45), n: 1}, w.runMetric(models.MetricVulnAgeP90Days, "p1", 0, earlier))
	requireRow(t, wantRow{value: ptr(69), n: 1}, w.runMetric(models.MetricVulnAgeP90Days, "p1", 0, fixedNow))

	// Sonar is mapped to p3 and nothing is open
	requireRow(t, wantRow{value: ptr(0), n: 1}, w.runMetric(models.MetricVulnAgeP90Days, "p3", 0, fixedNow))
	requireRow(t, wantRow{value: ptr(0), n: 1}, w.runMetric(models.MetricCriticalVulnOpen, "p3", 0, fixedNow))

	// p4 has no Sonar project
	requireRow(t, wantRow{}, w.runMetric(models.MetricVulnAgeP90Days, "p4", 0, fixedNow))
	requireRow(t, wantRow{}, w.runMetric(models.MetricCriticalVulnOpen, "p4", 0, fixedNow))
}

func TestDeployFreqReRunsAtTheWindowBoundary(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.mapProject7()
	// window opens at 11 November 12:00; a re-run ten minutes after a success from 30 minutes before is the same deployment
	w.create(
		prodSuccessIn("scope-7", "b1", "sha-s", "2026-11-11 11:30"),
		prodSuccessIn("scope-7", "b2", "sha-s", "2026-11-11 12:10"),
	)
	requireRow(t, wantRow{value: ptr(0), n: 0, numerator: ptr(0), denominator: ptr(28)}, w.runMetric(models.MetricDeployFreqPerDay, "p7", 28, fixedNow))

	// in a repo of its own, a re-run 100 minutes after the first success is a new deployment
	rerun := func(id, finished string) *devops.CicdDeploymentCommit {
		row := prodSuccessIn("scope-7", id, "sha-t", finished)
		row.RepoId = "repo-9"
		return row
	}
	w.create(rerun("b3", "2026-11-11 11:20"), rerun("b4", "2026-11-11 13:00"))
	requireRow(t, wantRow{value: ptr(1.0 / 28), n: 1, numerator: ptr(1), denominator: ptr(28)}, w.runMetric(models.MetricDeployFreqPerDay, "p7", 28, fixedNow))
}

func TestMultiRepoReleaseCountsOnceForDeployFreqAndChangeFailureRate(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.seedMultiRepoReleases()
	revert := mergedPR("rv20", "r2", "acct:1", "2026-12-05 11:00", "2026-12-06 00:00", 1)
	revert.Title = `Revert "x"`
	w.create(revert)
	requireRow(t, wantRow{value: ptr(3.0 / 28), n: 3, numerator: ptr(3), denominator: ptr(28)}, w.runMetric(models.MetricDeployFreqPerDay, "p7", 28, fixedNow))
	// the revert flags the r2 row of the third release, which flags that release once
	requireRow(t, wantRow{value: ptr(1.0 / 3), n: 3, numerator: ptr(1), denominator: ptr(3)}, w.runMetric(models.MetricChangeFailureRate, "p7", 28, fixedNow))
}
