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

	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/models/domainlayer/devops"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

func (w *world) runPooled(metric service.Metric, project string, days int, to time.Time) models.MetricRow {
	row, err := w.metricReader().Run(context.Background(), metric, project, service.MetricWindow{From: to.AddDate(0, 0, -days), To: to})
	require.NoError(w.t, err)
	return row
}

func (w *world) runFact(key models.MetricKey, project string, days int, to time.Time) models.MetricRow {
	for _, fact := range service.DefaultFacts() {
		if fact.Key == key {
			return w.runPooled(fact, project, days, to)
		}
	}
	require.FailNow(w.t, "unknown fact", key)
	return models.MetricRow{}
}

func TestContributorsLeaveOutBots(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	// dev1 under two spellings, dev2, a bot, p2's author and an author before the window
	rows = append(rows, commitRows("a1", "repo-1", "Dev One", "Dev1@Example.test", "2026-11-20 10:00")...)
	rows = append(rows, commitRows("a2", "repo-1", "Dev One", "dev1@example.test", "2026-11-21 10:00")...)
	rows = append(rows, commitRows("a3", "repo-1", "Dev Two", "dev2@example.test", "2026-11-22 10:00")...)
	rows = append(rows, commitRows("a4", "repo-1", "ci[bot]", "ci@example.test", "2026-11-22 10:00")...)
	rows = append(rows, commitRows("a5", "repo-2", "Dev Nine", "dev9@example.test", "2026-11-22 10:00")...)
	rows = append(rows, commitRows("a6", "repo-1", "Dev Eight", "dev8@example.test", "2026-06-01 10:00")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(2), n: 2}, w.runFact(models.FactContributors, "p1", 90, fixedNow))
	requireRow(t, wantRow{value: ptr(1), n: 1}, w.runFact(models.FactContributors, "p2", 90, fixedNow))
	requireRow(t, wantRow{value: ptr(0)}, w.runFact(models.FactContributors, "p3", 90, fixedNow))
}

func TestSprintsPresent(t *testing.T) {
	w := newWorld(t)
	w.flushSprintTables()
	var rows []interface{}
	rows = append(rows, &crossdomain.ProjectMapping{ProjectName: "p2", Table: "boards", RowId: "board-2"})
	rows = append(rows, sprintRows("s1", "board-1", "2026-11-10 00:00", "2026-11-24 00:00")...)
	rows = append(rows, sprintRows("s2", "board-1", "2026-11-24 00:00", "2026-12-08 00:00")...)
	rows = append(rows, sprintRows("s0", "board-1", "2026-07-01 00:00", "2026-07-14 00:00")...)
	rows = append(rows, sprintRows("sp2", "board-2", "2026-11-10 00:00", "2026-11-24 00:00")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(2), n: 2}, w.runFact(models.FactSprintsPresent, "p1", 90, fixedNow))
	requireRow(t, wantRow{value: ptr(0)}, w.runFact(models.FactSprintsPresent, "p3", 90, fixedNow))
}

func TestPrsPerDeploy(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	w.create(
		mergedPR("p1", "repo-1", "acct:1", "2026-11-20 00:00", "2026-12-01 00:00", 10),
		mergedPR("p2", "repo-1", "acct:1", "2026-11-20 00:00", "2026-12-02 00:00", 10),
		mergedPR("p3", "repo-1", "acct:1", "2026-11-20 00:00", "2026-12-03 00:00", 10),
	)
	// no deployments: the value is empty and the pull requests still show
	requireRow(t, wantRow{numerator: ptr(3), denominator: ptr(0)}, w.runFact(models.FactPrsPerDeploy, "p1", 28, fixedNow))

	// d2 repeats d1 within the hour and counts once; d3 is a staging run
	staging := successfulDeployment("d3", "dep3", "sha-b", "2026-12-04 10:00")
	staging.Environment = "staging"
	w.create(
		successfulDeployment("d1", "dep1", "sha-a", "2026-12-04 10:00"),
		successfulDeployment("d2", "dep2", "sha-a", "2026-12-04 10:20"),
		successfulDeployment("d4", "dep4", "sha-c", "2026-12-05 10:00"),
		staging,
	)
	requireRow(t, wantRow{value: ptr(1.5), n: 2, numerator: ptr(3), denominator: ptr(2)}, w.runFact(models.FactPrsPerDeploy, "p1", 28, fixedNow))
}

func TestPrsPerDeployCountsAMultiRepoReleaseOnce(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.seedMultiRepoReleases()
	w.create(mergedPR("mr1", "r1", "acct:1", "2026-12-01 00:00", "2026-12-02 00:00", 10))
	// three releases of two repos each are three deployments, not six
	got := w.runFact(models.FactPrsPerDeploy, "p7", 28, fixedNow)
	requireFloat(t, ptr(3), got.Denominator, "denominator")
	require.EqualValues(t, 3, got.N)
}

func TestActivityCountsAMultiRepoReleaseOnce(t *testing.T) {
	w := newWorld(t)
	w.importThroughputFixtures()
	w.seedMultiRepoReleases()
	got := w.runFact(models.FactActivity, "p7", 28, fixedNow)
	requireFloat(t, ptr(3), got.Extras["deploys"], "deploys")
}

func TestActivityReturnsItsSixCounts(t *testing.T) {
	w := newWorld(t)
	w.flushAiTables()
	issue := func(id, updated string) *ticket.Issue {
		row := flowIssue(id, "TODO", "To Do", "", "2026-10-01 00:00")
		row.UpdatedDate = ptrTime(updated)
		return row
	}
	pipeline := func(id, finished string) *devops.CICDPipeline {
		return &devops.CICDPipeline{
			DomainEntity: domainlayer.DomainEntity{Id: id}, Name: "build", Result: "SUCCESS", CicdScopeId: "scope-1",
			TaskDatesInfo: devops.TaskDatesInfo{CreatedDate: at(finished), FinishedDate: ptrTime(finished)},
		}
	}
	rows := []interface{}{
		&code.Repo{DomainEntity: domainlayer.DomainEntity{Id: "repo-1"}, Url: "https://github.com/acme/api"},
		&otelConnectionProject{ID: 1, ConnectionId: 1, ProjectName: "p1"},
		// four runs in the window and one before it
		pipeline("pl1", "2026-12-01 10:00"), pipeline("pl2", "2026-12-02 10:00"), pipeline("pl3", "2026-12-03 10:00"), pipeline("pl4", "2026-12-04 10:00"),
		pipeline("pl0", "2026-09-01 10:00"),
		mergedPR("r1", "repo-1", "acct:1", "2026-11-20 00:00", "2026-12-01 00:00", 10),
		mergedPR("r2", "repo-1", "acct:1", "2026-12-02 00:00", "2026-12-03 00:00", 10),
		mergedPR("r3", "repo-1", "acct:1", "2026-09-02 00:00", "2026-12-03 00:00", 10),
		successfulDeployment("d1", "dep1", "sha-a", "2026-12-04 10:00"),
		issue("i1", "2026-12-01 00:00"), issue("i2", "2026-12-02 00:00"), issue("i3", "2026-08-02 00:00"),
		promptRow(promptSpec{"pa", "s-1", "2026-11-20 10:00", "dev1@example.test", 1, "https://github.com/acme/api", 1, 1, 1, "1.0"}),
		promptRow(promptSpec{"pb", "s-1", "2026-11-21 10:00", "dev1@example.test", 1, "", 1, 1, 1, "1.0"}),
	}
	rows = append(rows, onBoard("board-1", "i1", "i2", "i3")...)
	rows = append(rows, commitRows("a1", "repo-1", "Dev", "dev@example.test", "2026-11-20 10:00")...)
	rows = append(rows, commitRows("a2", "repo-1", "Dev", "dev@example.test", "2026-11-21 10:00")...)
	rows = append(rows, commitRows("a3", "repo-1", "ci[bot]", "ci@example.test", "2026-11-22 10:00")...)
	rows = append(rows, commitRows("a4", "repo-1", "Dev", "dev@example.test", "2026-06-22 10:00")...)
	w.create(rows...)
	want := wantRow{value: ptr(14), n: 14, extras: map[string]*float64{
		"commits": ptr(3), "prs": ptr(2), "ci": ptr(4), "deploys": ptr(1), "issues": ptr(2), "prompts": ptr(2),
	}}
	// r3 was created before the window, so two pull requests count; a bot's commit counts as activity
	got := w.runFact(models.FactActivity, "p1", 28, fixedNow)
	requireRow(t, want, got)
	require.Zero(t, w.runFact(models.FactActivity, "p3", 28, fixedNow).N)
}

func TestCiOnAws(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	requireRow(t, wantRow{value: ptr(0), n: 1}, w.runFact(models.FactCiOnAws, "p1", 0, fixedNow))
	w.create(&crossdomain.ProjectMapping{ProjectName: "p1", Table: "cicd_scopes", RowId: awsPipelineScope})
	requireRow(t, wantRow{value: ptr(1), n: 1}, w.runFact(models.FactCiOnAws, "p1", 0, fixedNow))
	requireRow(t, wantRow{value: ptr(0), n: 1}, w.runFact(models.FactCiOnAws, "p2", 0, fixedNow))
}

func TestPromptsWithRepoURL(t *testing.T) {
	w := newWorld(t)
	w.aiFixture()
	// three of the four attributed prompts report a repository
	requireRow(t, wantRow{value: ptr(0.75), n: 4, numerator: ptr(3), denominator: ptr(4)}, w.runFact(models.FactPromptsWithRepoURL, "p1", 28, fixedNow))
	requireRow(t, wantRow{numerator: ptr(0), denominator: ptr(0)}, w.runFact(models.FactPromptsWithRepoURL, "p3", 28, fixedNow))
}

func TestContributorsLeaveOutEmptyEmailsAndGitlabBots(t *testing.T) {
	w := newWorld(t)
	w.flushCiFlowTables()
	var rows []interface{}
	rows = append(rows, commitRows("b1", "repo-1", "Dev One", "dev1@example.test", "2026-11-20 10:00")...)
	rows = append(rows, commitRows("b2", "repo-1", "Name A", "", "2026-11-21 10:00")...)
	rows = append(rows, commitRows("b3", "repo-1", "Name B", "", "2026-11-22 10:00")...)
	rows = append(rows, commitRows("b4", "repo-1", "Release Helper", "project_304_bot_abc@noreply.example.test", "2026-11-22 10:00")...)
	w.create(rows...)
	requireRow(t, wantRow{value: ptr(1), n: 1}, w.runFact(models.FactContributors, "p1", 90, fixedNow))
}
