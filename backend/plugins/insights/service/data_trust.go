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
	"sync"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
)

const (
	dataTrustWindowDays = 28
	deadlinePassed      = "the request deadline passed"
)

// trustOutcome is how one part of the Data Trust response came out.
type trustOutcome struct {
	state   models.DataTrustPartState
	message string
}

var trustOK = trustOutcome{state: models.DataTrustPartOk}

func outcomeOfError(err errors.Error) trustOutcome {
	failed := failedResult(err)
	return trustOutcome{state: models.DataTrustPartState(failed.State), message: failed.Err}
}

func (o trustOutcome) visibleTo(caller Caller) string {
	if caller.Admin {
		return o.message
	}
	return ""
}

// trustRows runs one registered query for the project, holding a health slot while it runs.
func trustRows[Row any](ctx context.Context, s *Insights, caller Caller, id models.QueryID, project string, noCache bool) ([]Row, trustOutcome) {
	if err := s.healthRunner.gate.Acquire(ctx); err != nil {
		return nil, trustOutcome{state: models.DataTrustPartTimedOut, message: noSlotMessage}
	}
	defer s.healthRunner.gate.Release()
	resp, err := s.runQuery(ctx, caller, models.QueryRequest{Query: id, Projects: []string{project}}, noCache, false)
	if err != nil {
		if ctx.Err() != nil {
			return nil, trustOutcome{state: models.DataTrustPartTimedOut, message: deadlinePassed}
		}
		return nil, outcomeOfError(err)
	}
	result, ok := resp.(Result[Row])
	if !ok {
		return nil, trustOutcome{state: models.DataTrustPartError, message: "unexpected result type for " + string(id)}
	}
	return result.Rows, trustOK
}

// DataTrust reports whether the project's data can be trusted: activity, thirteen checks, AI attribution and branch protection.
func (s *Insights) DataTrust(ctx context.Context, caller Caller, project string) (models.DataTrustResponse, errors.Error) {
	begin := s.now()
	if err := s.requireProject(ctx, caller, project); err != nil {
		return models.DataTrustResponse{}, err
	}
	stored, err := s.settings.Get(project)
	if err != nil {
		return models.DataTrustResponse{}, err
	}
	start := s.now()
	state, _ := s.readPipelineState(ctx, project)
	now := s.now().UTC().Truncate(endGranularity)
	// the deadline counts from the request, so the reads before the run share it
	deadline, cancel := context.WithTimeout(ctx, s.deadline-s.now().Sub(begin))
	defer cancel()

	var (
		wg                              sync.WaitGroup
		liveSection                     models.DataTrustLiveness
		checks, attribution, protection trustOutcome
		checkRows                       []models.DataTrustCheckRow
		attributionRows                 []models.AiAttributionRow
		protectionRows                  []models.BranchProtectionRow
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		liveSection = s.trustLiveness(deadline, project, runHash(stored.Settings, state), now, state.Running)
	}()
	go func() {
		defer wg.Done()
		checkRows, checks = trustRows[models.DataTrustCheckRow](deadline, s, caller, models.QueryDataTrustChecks, project, state.Running)
		if checks.state != models.DataTrustPartOk {
			return
		}
		// the CI check runs after the others in this goroutine so Data Trust never holds two health slots at once
		ciRows, ci := trustRows[models.DataTrustCheckRow](deadline, s, caller, models.QueryDataTrustCiOnPrCommits, project, state.Running)
		checkRows = withCiRow(checkRows, ciRows, ci, caller)
	}()
	go func() {
		defer wg.Done()
		attributionRows, attribution = trustRows[models.AiAttributionRow](deadline, s, caller, models.QueryAiAttribution, project, state.Running)
	}()
	go func() {
		defer wg.Done()
		protectionRows, protection = trustRows[models.BranchProtectionRow](deadline, s, caller, models.QueryBranchProtection, project, state.Running)
	}()
	wg.Wait()

	resp := models.DataTrustResponse{
		Project:     project,
		ComputedAt:  s.now().UTC(),
		Refreshing:  state.Running,
		Window:      models.DataTrustWindow{End: now, Days: dataTrustWindowDays},
		Liveness:    liveSection,
		Checks:      trustChecksOf(checkRows, checks, caller),
		Attribution: trustAttributionOf(attributionRows, attribution, caller),
		Protection:  trustProtectionOf(protectionRows, protection, caller),
	}
	if !caller.Admin {
		resp.Liveness.Error = ""
	}
	resp.TookMs = s.now().Sub(start).Milliseconds()
	s.logger.Info("insights data trust project=%s took=%dms refreshing=%t", project, resp.TookMs, resp.Refreshing)
	return resp, nil
}

// trustLiveness reads the activity fact through the health runner, so a health request that already ran it shares the row.
func (s *Insights) trustLiveness(ctx context.Context, project, hash string, now time.Time, noCache bool) models.DataTrustLiveness {
	out := models.DataTrustLiveness{State: string(LivenessUnknown)}
	fact, ok := s.healthRunner.fact(models.FactActivity)
	if !ok {
		out.Part, out.Error = models.DataTrustPartError, "the activity fact is not registered"
		return out
	}
	results, _ := s.healthRunner.Run(project, hash, []metricTask{{Metric: fact, End: now}}, runOptions{Deadline: ctx, NoCache: noCache})
	result := results[keyOf(fact.ID(), now)]
	if result.State != MetricStateOK {
		out.Part, out.Error = models.DataTrustPartError, result.Err
		if result.State == MetricStateTimedOut {
			out.Part = models.DataTrustPartTimedOut
		}
		return out
	}
	activity := factsAt(results, now).Activity
	out.Part = models.DataTrustPartOk
	out.State = string(liveness(activity, thresholdsOf(s.EffectiveScoringSettings())))
	out.Volumes = models.DataTrustVolumes{
		Commits: int64(activity.Commits), Prs: int64(activity.Prs), Ci: int64(activity.Ci),
		Deploys: int64(activity.Deploys), Issues: int64(activity.Issues), Prompts: int64(activity.Prompts),
	}
	return out
}

// withCiRow puts the CI check, or the failure of its query, just before the review check.
func withCiRow(rows, ciRows []models.DataTrustCheckRow, outcome trustOutcome, caller Caller) []models.DataTrustCheckRow {
	extra := ciRows
	if outcome.state != models.DataTrustPartOk {
		extra = []models.DataTrustCheckRow{{Check: models.DataTrustCiOnPrCommits, Part: outcome.state, Error: outcome.visibleTo(caller)}}
	}
	at := len(rows)
	for i, row := range rows {
		if row.Check == models.DataTrustReviewData {
			at = i
			break
		}
	}
	merged := append([]models.DataTrustCheckRow{}, rows[:at]...)
	merged = append(merged, extra...)
	return append(merged, rows[at:]...)
}

func trustChecksOf(rows []models.DataTrustCheckRow, outcome trustOutcome, caller Caller) models.DataTrustChecks {
	out := models.DataTrustChecks{Rows: []models.DataTrustCheckRow{}, Part: outcome.state, Error: outcome.visibleTo(caller)}
	for _, row := range rows {
		out.Rows = append(out.Rows, row)
		if row.Part != "" && row.Part != models.DataTrustPartOk {
			continue
		}
		if row.Status == models.DataTrustStatusOk || (row.Status == models.DataTrustStatusMissing && row.Note == models.DataTrustNoteExpectedWithoutAws) {
			out.Passing++
		}
	}
	out.Total = len(out.Rows)
	return out
}

func share(part, whole int64) *float64 {
	if whole == 0 {
		return nil
	}
	v := float64(part) / float64(whole)
	return &v
}

func trustAttributionOf(rows []models.AiAttributionRow, outcome trustOutcome, caller Caller) models.DataTrustAttribution {
	out := models.DataTrustAttribution{Part: outcome.state, Error: outcome.visibleTo(caller)}
	if len(rows) > 0 {
		out.Row = rows[0]
		out.RepoShare = share(out.Row.ByRepo, out.Row.Attributed)
		out.OrgShare = share(out.Row.OrgAttributed, out.Row.OrgPrompts)
	}
	return out
}

func trustProtectionOf(rows []models.BranchProtectionRow, outcome trustOutcome, caller Caller) models.DataTrustProtection {
	out := models.DataTrustProtection{Part: outcome.state, Error: outcome.visibleTo(caller)}
	if len(rows) > 0 {
		out.Row = rows[0]
		out.ShareWithoutApproval = share(out.Row.MergedWithoutApproval, out.Row.MergedPrs)
	}
	return out
}
