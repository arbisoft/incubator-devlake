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

package models

import "time"

type DataTrustCheck string

const (
	DataTrustGitCommitsFreshness    DataTrustCheck = "git_commits_freshness"
	DataTrustPullRequestsFreshness  DataTrustCheck = "pull_requests_freshness"
	DataTrustIssueChangelogsPresent DataTrustCheck = "issue_changelogs_present"
	DataTrustPrDeploymentLink       DataTrustCheck = "pr_deployment_link"
	DataTrustClaudeIdentityJoin     DataTrustCheck = "claude_identity_join"
	DataTrustCiQueueTime            DataTrustCheck = "ci_queue_time"
	DataTrustOtelRepoAttribution    DataTrustCheck = "otel_repo_attribution"
	DataTrustClaudeEventsLanded     DataTrustCheck = "claude_events_landed"
	DataTrustRepoScopeCoverage      DataTrustCheck = "repo_scope_coverage"
	DataTrustSonarFreshness         DataTrustCheck = "sonar_freshness"
	DataTrustProductionDeployments  DataTrustCheck = "production_deployments"
	DataTrustCiOnPrCommits          DataTrustCheck = "ci_on_pr_commits"
	DataTrustReviewData             DataTrustCheck = "review_data"
)

type DataTrustStatus string

const (
	DataTrustStatusOk      DataTrustStatus = "ok"
	DataTrustStatusPartial DataTrustStatus = "partial"
	DataTrustStatusStale   DataTrustStatus = "stale"
	DataTrustStatusMissing DataTrustStatus = "missing"
	DataTrustStatusDead    DataTrustStatus = "dead"
)

type DataTrustNote string

const (
	DataTrustNoteNone               DataTrustNote = ""
	DataTrustNoteExpectedWithoutAws DataTrustNote = "expected_without_aws"
)

type DataTrustCheckRow struct {
	Check    DataTrustCheck  `json:"check" gorm:"column:check_name"`
	Status   DataTrustStatus `json:"status" gorm:"column:status"`
	Value    *float64        `json:"value" gorm:"column:value"`
	Sample   int64           `json:"sample" gorm:"column:sample"`
	LastSeen *time.Time      `json:"lastSeen" gorm:"column:last_seen"`
	Note     DataTrustNote   `json:"note" gorm:"column:note"`
	// Part and Error are set only when the row's own query failed.
	Part  DataTrustPartState `json:"partState,omitempty" gorm:"-"`
	Error string             `json:"error,omitempty" gorm:"-"`
}

// DataTrustPartState is how one part of the response came out.
type DataTrustPartState string

const (
	DataTrustPartOk       DataTrustPartState = "ok"
	DataTrustPartTimedOut DataTrustPartState = "timed_out"
	DataTrustPartError    DataTrustPartState = "error"
)

type DataTrustWindow struct {
	End  time.Time `json:"end"`
	Days int       `json:"days"`
}

type DataTrustVolumes struct {
	Commits int64 `json:"commits"`
	Prs     int64 `json:"prs"`
	Ci      int64 `json:"ci"`
	Deploys int64 `json:"deploys"`
	Issues  int64 `json:"issues"`
	Prompts int64 `json:"prompts"`
}

type DataTrustLiveness struct {
	State   string             `json:"state"`
	Volumes DataTrustVolumes   `json:"volumes"`
	Part    DataTrustPartState `json:"partState"`
	Error   string             `json:"error,omitempty"`
}

type DataTrustChecks struct {
	Passing int                 `json:"passing"`
	Total   int                 `json:"total"`
	Rows    []DataTrustCheckRow `json:"rows"`
	Part    DataTrustPartState  `json:"partState"`
	Error   string              `json:"error,omitempty"`
}

type DataTrustAttribution struct {
	Row       AiAttributionRow   `json:"row"`
	RepoShare *float64           `json:"repoShare"` // the project's attributed prompts matched by repo URL
	OrgShare  *float64           `json:"orgShare"`
	Part      DataTrustPartState `json:"partState"`
	Error     string             `json:"error,omitempty"`
}

type DataTrustProtection struct {
	Row                  BranchProtectionRow `json:"row"`
	ShareWithoutApproval *float64            `json:"shareWithoutApproval"`
	Part                 DataTrustPartState  `json:"partState"`
	Error                string              `json:"error,omitempty"`
}

type DataTrustResponse struct {
	Project     string               `json:"project"`
	ComputedAt  time.Time            `json:"computedAt"`
	TookMs      int64                `json:"tookMs"`
	Refreshing  bool                 `json:"refreshing"`
	Window      DataTrustWindow      `json:"window"`
	Liveness    DataTrustLiveness    `json:"liveness"`
	Checks      DataTrustChecks      `json:"checks"`
	Attribution DataTrustAttribution `json:"attribution"`
	Protection  DataTrustProtection  `json:"protection"`
}
