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

package service

import (
	"context"
	"database/sql"
	"sync"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// trustRunner answers one registered query with a fixed response.
type trustRunner struct {
	spec  Spec
	empty Response
	resp  Response
	err   errors.Error

	mu    sync.Mutex
	calls int
	bound [][]string
}

func newTrustRunner(id models.QueryID, empty, resp Response) *trustRunner {
	return &trustRunner{
		spec: Spec{
			ID: id, SQL: "SELECT 1 AS n WHERE 1 IN @projects AND @from IS NOT NULL AND @to IS NOT NULL",
			CacheTTL: 5 * time.Minute, MaxRows: 10, PresentWindow: 90 * 24 * time.Hour,
		},
		empty: empty, resp: resp,
	}
}

func (r *trustRunner) Spec() Spec        { return r.spec }
func (r *trustRunner) Columns() []string { return []string{"n"} }
func (r *trustRunner) Empty() Response   { return r.empty }
func (r *trustRunner) Run(_ context.Context, _ *gorm.DB, _ string, _ int, args BoundArgs) (Response, errors.Error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	r.bound = append(r.bound, boundProjects(args))
	if r.err != nil {
		return nil, r.err
	}
	return r.resp, nil
}

func boundProjects(args BoundArgs) []string {
	for _, raw := range args.Named() {
		if arg, ok := raw.(sql.NamedArg); ok && arg.Name == projectsParam {
			projects, _ := arg.Value.([]string)
			return projects
		}
	}
	return nil
}

func (r *trustRunner) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

type trustFixture struct {
	*healthFixture
	checks, ci, attribution, protection *trustRunner
}

func newTrustFixture(t *testing.T, edit ...func(*Deps)) *trustFixture {
	f := &trustFixture{
		checks: newTrustRunner(models.QueryDataTrustChecks, Result[models.DataTrustCheckRow]{Rows: []models.DataTrustCheckRow{}}, Result[models.DataTrustCheckRow]{Rows: []models.DataTrustCheckRow{
			{Check: models.DataTrustGitCommitsFreshness, Status: models.DataTrustStatusOk, Value: fp(1)},
			{Check: models.DataTrustPrDeploymentLink, Status: models.DataTrustStatusPartial, Value: fp(0.2), Sample: 5},
			{Check: models.DataTrustCiQueueTime, Status: models.DataTrustStatusMissing, Note: models.DataTrustNoteExpectedWithoutAws},
			{Check: models.DataTrustSonarFreshness, Status: models.DataTrustStatusMissing},
			{Check: models.DataTrustReviewData, Status: models.DataTrustStatusOk, Value: fp(1), Sample: 3},
		}}),
		ci: newTrustRunner(models.QueryDataTrustCiOnPrCommits, Result[models.DataTrustCheckRow]{Rows: []models.DataTrustCheckRow{}}, Result[models.DataTrustCheckRow]{Rows: []models.DataTrustCheckRow{
			{Check: models.DataTrustCiOnPrCommits, Status: models.DataTrustStatusOk, Value: fp(0.9), Sample: 10},
		}}),
		attribution: newTrustRunner(models.QueryAiAttribution, Result[models.AiAttributionRow]{Rows: []models.AiAttributionRow{}}, Result[models.AiAttributionRow]{Rows: []models.AiAttributionRow{
			{ByRepo: 6, ByConnection: 2, Attributed: 8, OrgPrompts: 20, OrgAttributed: 16},
		}}),
		protection: newTrustRunner(models.QueryBranchProtection, Result[models.BranchProtectionRow]{Rows: []models.BranchProtectionRow{}}, Result[models.BranchProtectionRow]{Rows: []models.BranchProtectionRow{
			{DirectPushes: 3, MergedPrs: 10, MergedWithoutApproval: 4, MeanApprovers: fp(1.5)},
		}}),
	}
	registry, err := NewRegistry(f.checks, f.ci, f.attribution, f.protection)
	require.NoError(t, err)
	edits := append([]func(*Deps){func(d *Deps) { d.Registry = registry }}, edit...)
	f.healthFixture = newHealthFixture(t, edits...)
	return f
}

func (f *trustFixture) dataTrust(t *testing.T, caller Caller) models.DataTrustResponse {
	resp, err := f.svc.DataTrust(context.Background(), caller, "alpha")
	require.NoError(t, err)
	return resp
}

func TestDataTrustAssemblesTheParts(t *testing.T) {
	f := newTrustFixture(t)
	resp := f.dataTrust(t, Caller{Admin: true})
	require.Equal(t, "alpha", resp.Project)
	require.Equal(t, baseEnd, resp.Window.End)
	require.Equal(t, 28, resp.Window.Days)
	require.False(t, resp.Refreshing)

	require.Equal(t, string(LivenessActive), resp.Liveness.State)
	require.Equal(t, models.DataTrustVolumes{Commits: 10, Prs: 5, Ci: 5, Deploys: 2, Issues: 3, Prompts: 0}, resp.Liveness.Volumes)
	for _, part := range []models.DataTrustPartState{resp.Liveness.Part, resp.Checks.Part, resp.Attribution.Part, resp.Protection.Part} {
		require.Equal(t, models.DataTrustPartOk, part)
	}

	require.Equal(t, []models.DataTrustCheck{
		models.DataTrustGitCommitsFreshness, models.DataTrustPrDeploymentLink, models.DataTrustCiQueueTime, models.DataTrustSonarFreshness,
		models.DataTrustCiOnPrCommits, models.DataTrustReviewData,
	}, checkNames(resp.Checks.Rows))
	require.Equal(t, 6, resp.Checks.Total)
	// an expected-without-aws gap passes, a plain gap does not
	require.Equal(t, 4, resp.Checks.Passing)

	require.Equal(t, int64(8), resp.Attribution.Row.Attributed)
	require.InDelta(t, 0.75, *resp.Attribution.RepoShare, 1e-9)
	require.InDelta(t, 0.8, *resp.Attribution.OrgShare, 1e-9)
	require.Equal(t, int64(3), resp.Protection.Row.DirectPushes)
	require.InDelta(t, 0.4, *resp.Protection.ShareWithoutApproval, 1e-9)

	for _, runner := range []*trustRunner{f.checks, f.ci, f.attribution, f.protection} {
		require.Equal(t, 1, runner.callCount())
		require.Equal(t, [][]string{{"alpha"}}, runner.bound)
	}
}

func checkNames(rows []models.DataTrustCheckRow) []models.DataTrustCheck {
	names := []models.DataTrustCheck{}
	for _, row := range rows {
		names = append(names, row.Check)
	}
	return names
}

func TestDataTrustCiPartTimingOutKeepsTheOtherChecks(t *testing.T) {
	f := newTrustFixture(t)
	f.ci.err = errors.Timeout.New("secret ci statement")
	admin := f.dataTrust(t, Caller{Admin: true})
	require.Equal(t, models.DataTrustPartOk, admin.Checks.Part)
	require.Equal(t, 6, admin.Checks.Total)
	require.Equal(t, 3, admin.Checks.Passing)
	ciRow := admin.Checks.Rows[4]
	require.Equal(t, models.DataTrustCiOnPrCommits, ciRow.Check)
	require.Equal(t, models.DataTrustPartTimedOut, ciRow.Part)
	require.Contains(t, ciRow.Error, "secret ci statement")
	require.Equal(t, models.DataTrustReviewData, admin.Checks.Rows[5].Check)

	other := f.dataTrust(t, Caller{})
	require.Equal(t, models.DataTrustPartTimedOut, other.Checks.Rows[4].Part)
	require.Empty(t, other.Checks.Rows[4].Error)
}

func TestDataTrustSharesAreNullWithoutADenominator(t *testing.T) {
	f := newTrustFixture(t)
	f.attribution.resp = Result[models.AiAttributionRow]{Rows: []models.AiAttributionRow{{}}}
	f.protection.resp = Result[models.BranchProtectionRow]{Rows: []models.BranchProtectionRow{{}}}
	resp := f.dataTrust(t, Caller{Admin: true})
	require.Nil(t, resp.Attribution.RepoShare)
	require.Nil(t, resp.Attribution.OrgShare)
	require.Nil(t, resp.Protection.ShareWithoutApproval)
}

func TestDataTrustAPartThatTimesOutLeavesTheOthersOk(t *testing.T) {
	f := newTrustFixture(t)
	f.checks.err = errors.Timeout.New("statement took too long")
	resp := f.dataTrust(t, Caller{Admin: true})
	require.Equal(t, models.DataTrustPartTimedOut, resp.Checks.Part)
	require.Empty(t, resp.Checks.Rows)
	require.Zero(t, resp.Checks.Total)
	require.Equal(t, models.DataTrustPartOk, resp.Liveness.Part)
	require.Equal(t, models.DataTrustPartOk, resp.Attribution.Part)
	require.Equal(t, models.DataTrustPartOk, resp.Protection.Part)
	require.Equal(t, int64(8), resp.Attribution.Row.Attributed)
}

func TestDataTrustNoFreeSlotBeforeTheDeadlineTimesEveryPartOut(t *testing.T) {
	gate := NewHealthGate(1)
	f := newTrustFixture(t, func(d *Deps) { d.Gate = gate; d.HealthDeadline = 50 * time.Millisecond })
	require.NoError(t, gate.Acquire(context.Background()))
	t.Cleanup(gate.Release)
	resp := f.dataTrust(t, Caller{Admin: true})
	for _, part := range []models.DataTrustPartState{resp.Liveness.Part, resp.Checks.Part, resp.Attribution.Part, resp.Protection.Part} {
		require.Equal(t, models.DataTrustPartTimedOut, part)
	}
	require.Equal(t, string(LivenessUnknown), resp.Liveness.State)
	require.Zero(t, f.checks.callCount()+f.attribution.callCount()+f.protection.callCount())
}

func TestDataTrustDeadlineCountsTheReadsBeforeTheRun(t *testing.T) {
	gate := NewHealthGate(1)
	require.NoError(t, gate.Acquire(context.Background()))
	t.Cleanup(gate.Release)
	f := newTrustFixture(t, func(d *Deps) {
		d.Gate = gate
		d.HealthDeadline = 400 * time.Millisecond
		d.SlotReserve = noReserve
	})
	f.pipeline.advance = func() { f.clock.Advance(300 * time.Millisecond) }

	start := time.Now()
	f.dataTrust(t, Caller{Admin: true})
	require.Less(t, time.Since(start), 250*time.Millisecond)
}

func TestDataTrustDoesNotUseTheQueryGate(t *testing.T) {
	gate := NewHealthGate(1)
	f := newTrustFixture(t, func(d *Deps) { d.QueryGate = gate; d.QueryGateWait = 50 * time.Millisecond })
	require.NoError(t, gate.Acquire(context.Background()))
	t.Cleanup(gate.Release)
	resp := f.dataTrust(t, Caller{Admin: true})
	require.Equal(t, models.DataTrustPartOk, resp.Checks.Part)
	require.Equal(t, models.DataTrustPartOk, resp.Attribution.Part)
	require.Equal(t, models.DataTrustPartOk, resp.Protection.Part)
	require.Equal(t, 1, f.checks.callCount())
	require.Equal(t, 1, f.attribution.callCount())
	require.Equal(t, 1, f.protection.callCount())
}

func TestDataTrustShowsAnErrorMessageToAdminsOnly(t *testing.T) {
	f := newTrustFixture(t)
	f.checks.err = errors.Default.New("secret table name")
	f.calls.errs = map[models.QueryID]errors.Error{"fact.activity": errors.Default.New("secret activity table")}

	admin := f.dataTrust(t, Caller{Admin: true})
	require.Equal(t, models.DataTrustPartError, admin.Checks.Part)
	require.Contains(t, admin.Checks.Error, "secret table name")
	require.Equal(t, models.DataTrustPartError, admin.Liveness.Part)
	require.Contains(t, admin.Liveness.Error, "secret activity table")

	other := f.dataTrust(t, Caller{})
	require.Equal(t, models.DataTrustPartError, other.Checks.Part)
	require.Empty(t, other.Checks.Error)
	require.Equal(t, models.DataTrustPartError, other.Liveness.Part)
	require.Empty(t, other.Liveness.Error)
}

func TestDataTrustReadsTheActivityFromTheHealthRowCache(t *testing.T) {
	f := newTrustFixture(t)
	f.health(t, "")
	at := func() int {
		n := 0
		for _, call := range f.calls.callsOf("fact.activity") {
			if call.window.To.Equal(baseEnd) {
				n++
			}
		}
		return n
	}
	require.Equal(t, 1, at())
	resp := f.dataTrust(t, Caller{Admin: true})
	require.Equal(t, 1, at())
	require.Equal(t, models.DataTrustPartOk, resp.Liveness.Part)
	require.Equal(t, int64(10), resp.Liveness.Volumes.Commits)
}

func TestDataTrustWhileRefreshingSkipsTheCaches(t *testing.T) {
	f := newTrustFixture(t)
	f.dataTrust(t, Caller{Admin: true})
	f.dataTrust(t, Caller{Admin: true})
	require.Equal(t, 1, f.checks.callCount(), "a settled pipeline is served from the cache")

	f.pipeline.set(PipelineState{Running: true})
	first := f.dataTrust(t, Caller{Admin: true})
	require.True(t, first.Refreshing)
	require.Equal(t, 2, f.checks.callCount())
	f.dataTrust(t, Caller{Admin: true})
	require.Equal(t, 3, f.checks.callCount())
	require.Equal(t, 3, f.attribution.callCount())
	require.Equal(t, 3, f.protection.callCount())
	activity := 0
	for _, call := range f.calls.callsOf("fact.activity") {
		if call.window.To.Equal(baseEnd) {
			activity++
		}
	}
	require.Equal(t, 3, activity)
}

func TestDataTrustRequiresAnAllowedProject(t *testing.T) {
	f := newTrustFixture(t)
	_, err := f.svc.DataTrust(context.Background(), Caller{}, "other")
	require.Error(t, err)
	require.Equal(t, 404, err.GetType().GetHttpCode())
	require.Zero(t, f.calls.total()+f.checks.callCount()+f.attribution.callCount()+f.protection.callCount())
}

func TestRunQueryNoCacheKeepsTheFlightAndSkipsTheCache(t *testing.T) {
	runner := serverRunner("SELECT 1 AS n WHERE 1 IN @projects AND @now IS NOT NULL")
	svc, _ := newServiceWithRunner(t, []string{"Alpha"}, func() time.Time { return baseEnd }, runner, &fakeSettings{})
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		_, err := svc.runQuery(ctx, Caller{}, serverRequest("Alpha"), true, true)
		require.NoError(t, err)
	}
	require.Equal(t, 2, runner.calls)
	// the no-cache runs stored nothing, so the first cached call runs and the second is served
	for i := 0; i < 2; i++ {
		_, err := svc.RunQuery(ctx, Caller{}, serverRequest("Alpha"))
		require.NoError(t, err)
	}
	require.Equal(t, 3, runner.calls)
}
