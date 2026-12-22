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

package services

import "time"

// StatsWindow identifies whose stats a response holds and the window they cover.
type StatsWindow struct {
	// Email is the requested email, lowercased.
	Email string `json:"email" example:"abc@arbisoft.com"`
	// TimeFrame is the tf query parameter as given. It is left out when the request used from and to.
	TimeFrame string `json:"timeFrame,omitempty" example:"1w"`
	// Since is "joining" when the window starts at the engineer's first activity. It is left out otherwise.
	Since string `json:"since,omitempty" example:"joining"`
	// From is the inclusive start of the window, RFC 3339 in UTC.
	From time.Time `json:"from" example:"2026-11-03T09:30:00Z"`
	// To is the exclusive end of the window, RFC 3339 in UTC.
	To time.Time `json:"to" example:"2026-11-10T09:30:00Z"`
}

// JiraStats summarizes Jira issues for the Jira accounts whose email matches. Jira hides most account emails, so
// an engineer whose account has none gets zero counts.
type JiraStats struct {
	StatsWindow
	// IssuesResolved counts issues assigned to the engineer, resolved in the window and still DONE.
	IssuesResolved int64 `json:"issuesResolved"`
	// StoryPointsResolved sums the story points of those resolved issues.
	StoryPointsResolved float64 `json:"storyPointsResolved"`
	// IssuesCreated counts issues the engineer created in the window.
	IssuesCreated int64 `json:"issuesCreated"`
	// IssuesInProgress counts issues assigned to the engineer that are in progress now, whatever the window.
	IssuesInProgress int64 `json:"issuesInProgress"`
	// IssuesTodo counts issues assigned to the engineer that are still to do now, whatever the window.
	IssuesTodo int64 `json:"issuesTodo"`
	// AvgResolutionHours averages created-to-resolved time of the issues resolved in the window. Zero without any.
	AvgResolutionHours float64 `json:"avgResolutionHours"`
	// ByType splits the resolved issues by ticket type. It is empty, never null, without data.
	ByType []JiraTypeStats `json:"byType"`
	// ByTeam splits the resolved issues by DevLake project, so an engineer on several teams appears in each.
	ByTeam []JiraTeamStats `json:"byTeam"`
	// BySize splits the resolved issues by story points: XS under 2, S under 5, M under 8, L under 13, XL from 13 and
	// UNSIZED without points. Sized bands come first, smallest first. It is empty, never null, without data.
	BySize []JiraSizeStats `json:"bySize"`
	// Monthly splits the resolved issues by UTC month, oldest first. Months with none are left out. It is empty,
	// never null, without data.
	Monthly []JiraMonthlyStats `json:"monthly"`
	// AvgCycleTimeHours averages, over the issues IssuesWithCycleTime counts, the time from the first in-progress status
	// (In Review, Ready for QA and Blocked don't count) to the start of the latest status, which is done. It is null
	// when there are none. Issues are placed in the window and months by resolution date, like the other ticket
	// figures, while the Jira High Level Summary panel uses the time the done status was entered.
	AvgCycleTimeHours *float64 `json:"avgCycleTimeHours"`
	// IssuesWithCycleTime counts the resolved issues that have a cycle time. Epics, subtasks, issues without status
	// history, issues whose latest status isn't done and issues with no in-progress status before it are left out.
	IssuesWithCycleTime int64 `json:"issuesWithCycleTime"`
	ReopenStats
}

// ReopenStats is how many of the issues currently assigned to the engineer were reopened against how many were
// resolved.
type ReopenStats struct {
	// ReopenedIssues counts issues moved out of done in the window.
	ReopenedIssues int64 `json:"reopenedIssues"`
	// ReopenDenominator counts issues resolved in the window and not cancelled, whatever their status now.
	ReopenDenominator int64 `json:"reopenDenominator"`
	// ReopenRate is ReopenedIssues as a percentage of ReopenDenominator with one decimal. It can pass 100, because a
	// reopened issue may have been resolved outside the window. It is null when nothing was resolved, or when no
	// resolved issue has status history, so it can be null while ReopenedIssues is above 0.
	ReopenRate *float64 `json:"reopenRate"`
}

// TeamReopenStats is ReopenStats for every issue on the team's boards, whoever it's assigned to.
type TeamReopenStats struct {
	// ReopenedIssues counts the team's issues moved out of done in the window.
	ReopenedIssues int64 `json:"teamReopenedIssues"`
	// ReopenDenominator counts the team's issues resolved in the window and not cancelled.
	ReopenDenominator int64 `json:"teamReopenDenominator"`
	// ReopenRate is the team's rate, with the same range and null cases as ReopenStats.ReopenRate.
	ReopenRate *float64 `json:"teamReopenRate"`
}

// JiraSizeStats is the resolved work of one story point band.
type JiraSizeStats struct {
	Size           string  `json:"size" example:"M"`
	IssuesResolved int64   `json:"issuesResolved"`
	StoryPoints    float64 `json:"storyPoints"`
}

// JiraMonthlyStats is the resolved work of one UTC month.
type JiraMonthlyStats struct {
	Month              string  `json:"month" example:"2026-11"`
	IssuesResolved     int64   `json:"issuesResolved"`
	StoryPoints        float64 `json:"storyPoints"`
	AvgResolutionHours float64 `json:"avgResolutionHours"`
	// AvgCycleTimeHours is null when no issue resolved in the month has a cycle time.
	AvgCycleTimeHours   *float64 `json:"avgCycleTimeHours"`
	IssuesWithCycleTime int64    `json:"issuesWithCycleTime"`
}

// JiraTypeStats is the resolved work of one ticket type.
type JiraTypeStats struct {
	IssueType      string  `json:"type" example:"BUG"`
	IssuesResolved int64   `json:"issuesResolved"`
	StoryPoints    float64 `json:"storyPoints"`
}

// JiraTeamStats is the resolved work in one DevLake project.
type JiraTeamStats struct {
	Team           string  `json:"team" example:"Akina"`
	IssuesResolved int64   `json:"issuesResolved"`
	StoryPoints    float64 `json:"storyPoints"`
	TeamReopenStats
}

// GitHubStats summarizes GitHub work. Commit counts use the commit author email, which is reliable. Pull request
// authorship and reviews need the GitHub account's email, which many accounts hide, so PullRequestsWithCommits
// counts pull requests that contain the engineer's commits as well.
type GitHubStats struct {
	StatsWindow
	// Commits counts commits authored in the window in GitHub repositories.
	Commits int64 `json:"commits"`
	// Additions sums the lines added by those commits.
	Additions int64 `json:"additions"`
	// Deletions sums the lines deleted by those commits.
	Deletions int64 `json:"deletions"`
	// PullRequestsOpened counts pull requests the engineer's account opened in the window.
	PullRequestsOpened int64 `json:"pullRequestsOpened"`
	// PullRequestsMerged counts pull requests the engineer's account authored that were merged in the window.
	PullRequestsMerged int64 `json:"pullRequestsMerged"`
	// PullRequestsWithCommits counts pull requests with a commit the engineer authored in the window.
	PullRequestsWithCommits int64 `json:"pullRequestsWithCommits"`
	// Reviews counts pull request reviews the engineer's account submitted in the window on pull requests someone
	// else authored.
	Reviews int64 `json:"reviews"`
	// ReviewComments counts the normal and inline comments the engineer's account wrote in the window on pull
	// requests someone else authored. Review submissions are left out, because Reviews counts them.
	ReviewComments int64 `json:"reviewComments"`
	// PullRequestsReviewed counts distinct pull requests someone else authored that the engineer's account reviewed
	// or commented on in the window. A pull request with both counts once.
	PullRequestsReviewed int64 `json:"pullRequestsReviewed"`
	// AvgPrMergeHours averages created-to-merged time of the engineer's pull requests merged in the window.
	AvgPrMergeHours float64 `json:"avgPrMergeHours"`
	// PullRequestsLinkedToIssue counts pull requests the engineer's account authored that were merged in the window
	// and name an issue. GitHub issue references come from the GitHub plugin and Jira keys from the linker plugin, so
	// without the linker, Jira links count as 0.
	PullRequestsLinkedToIssue int64 `json:"pullRequestsLinkedToIssue"`
	// PullRequestsAiAssisted counts pull requests the engineer's account authored that were merged in the window and
	// hold a commit, or the merge commit, with a Claude Co-Authored-By trailer.
	PullRequestsAiAssisted int64 `json:"pullRequestsAiAssisted"`
	// AvgReviewTurnaroundHours averages, over the pull requests someone else authored that the engineer reviewed or
	// commented on in the window, where the engineer's first review or comment came before it merged or closed, the
	// time from the pull request being opened to that first review or comment. It is null when there are none.
	AvgReviewTurnaroundHours *float64 `json:"avgReviewTurnaroundHours"`
	// ByRepo splits commits and pull requests by repository. It is empty, never null, without data.
	ByRepo []GitHubBreakdown `json:"byRepo"`
	// ByTeam splits them by DevLake project.
	ByTeam []GitHubBreakdown `json:"byTeam"`
	// Monthly splits the merged pull requests by UTC month, oldest first. Months with none are left out. It is
	// empty, never null, without data.
	Monthly []GitHubMonthlyStats `json:"monthly"`
}

// GitHubMonthlyStats counts the engineer's pull requests merged in one UTC month.
type GitHubMonthlyStats struct {
	Month              string `json:"month" example:"2026-11"`
	PullRequestsMerged int64  `json:"pullRequestsMerged"`
}

// GitHubBreakdown is the engineer's GitHub work in one repository or project, next to what everyone did there. It
// lists only the groups where the engineer committed, opened or merged something in the window. The shares are
// percentages with one decimal, 0 when the group has no such work.
type GitHubBreakdown struct {
	Name               string `json:"name" example:"arbisoft/devlake"`
	Commits            int64  `json:"commits"`
	PullRequestsOpened int64  `json:"pullRequestsOpened"`
	PullRequestsMerged int64  `json:"pullRequestsMerged"`
	// LinesChanged sums the engineer's additions and deletions.
	LinesChanged int64 `json:"linesChanged"`
	// RepoCommits, RepoLinesChanged and RepoPullRequestsMerged are everyone's totals in the window, including in a
	// group where the engineer did only one kind of work.
	RepoCommits            int64 `json:"repoCommits"`
	RepoLinesChanged       int64 `json:"repoLinesChanged"`
	RepoPullRequestsMerged int64 `json:"repoPullRequestsMerged"`
	// Contributors counts the distinct commit author emails in the group in the window.
	Contributors               int64   `json:"contributors"`
	CommitSharePct             float64 `json:"commitSharePct"`
	LinesSharePct              float64 `json:"linesSharePct"`
	PullRequestsMergedSharePct float64 `json:"pullRequestsMergedSharePct"`
}

// AIProviderUsage is one AI provider's activity for the engineer. AI data is daily, so the window covers the whole
// UTC days that start at or after From and before To. A range from 2026-11-01T00:00:00Z to 2026-12-01T00:00:00Z
// covers November only.
type AIProviderUsage struct {
	Provider     string `json:"provider" example:"cursor"`
	ActiveDays   int64  `json:"activeDays"`
	Sessions     int64  `json:"sessions"`
	Suggestions  int64  `json:"suggestions"`
	Acceptances  int64  `json:"acceptances"`
	LinesAdded   int64  `json:"linesAdded"`
	LinesRemoved int64  `json:"linesRemoved"`
	CommitsByAI  int64  `json:"commitsByAi"`
	PullRequests int64  `json:"pullRequests"`
}

// AIUsageStats lists AI activity per provider, plus tool decisions where the provider reports them (Claude).
type AIUsageStats struct {
	StatsWindow
	// Providers has one entry per provider with activity, sorted by name. It is empty, never null, without data.
	Providers []AIProviderUsage `json:"providers"`
	// ToolEditsAccepted counts accepted file edits and writes.
	ToolEditsAccepted int64 `json:"toolEditsAccepted"`
	// ToolEditsRejected counts rejected file edits and writes.
	ToolEditsRejected int64 `json:"toolEditsRejected"`
	// Monthly is the activity per provider and UTC month, oldest first. It is empty, never null, without data.
	Monthly []AIMonthlyUsage `json:"monthly"`
	// ActiveInLastMonth is true when the engineer has activity in the UTC month of the last day the window covers.
	ActiveInLastMonth bool `json:"activeInLastMonth"`
}

// AIMonthlyUsage is one provider's activity in one UTC month.
type AIMonthlyUsage struct {
	Provider   string `json:"provider" example:"claude"`
	Month      string `json:"month" example:"2026-11"`
	ActiveDays int64  `json:"activeDays"`
	Sessions   int64  `json:"sessions"`
	// Suggestions sums the suggestions the provider made in the month.
	Suggestions int64 `json:"suggestions"`
	// Acceptances sums the suggestions the engineer accepted in the month.
	Acceptances int64 `json:"acceptances"`
}

// AIModelCost is the token use and estimated cost of one model. Costs are decimal strings in US dollars.
type AIModelCost struct {
	Provider            string `json:"provider" example:"claude"`
	Model               string `json:"model" example:"claude-sonnet-5"`
	InputTokens         int64  `json:"inputTokens"`
	OutputTokens        int64  `json:"outputTokens"`
	CacheReadTokens     int64  `json:"cacheReadTokens"`
	CacheCreationTokens int64  `json:"cacheCreationTokens"`
	EstimatedCostUSD    string `json:"estimatedCostUsd" example:"12.12764220"`
}

// AICostStats lists AI cost per model. Claude comes from model usage records; other providers from daily activity.
type AICostStats struct {
	StatsWindow
	// Models has one entry per provider and model, sorted. It is empty, never null, without data.
	Models []AIModelCost `json:"models"`
	// TotalEstimatedCostUSD sums every model's estimated cost, as a decimal string in US dollars.
	TotalEstimatedCostUSD string `json:"totalEstimatedCostUsd" example:"12.12764220"`
	// Monthly is the token use and cost per UTC month, oldest first. It is empty, never null, without data.
	Monthly []AIMonthlyCost `json:"monthly"`
}

// AIMonthlyCost is the token use and estimated cost of one UTC month. The cost is a decimal string in US dollars.
type AIMonthlyCost struct {
	Month        string `json:"month" example:"2026-11"`
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
	CostUSD      string `json:"estimatedCostUsd" example:"12.12764220"`
}

// ProjectUserMapping is the result of POST /integration/map-project-user. Each flag says whether that call changed it,
// as the call saw it: calls for the same user that run at once may each report a creation that happened only once.
type ProjectUserMapping struct {
	// ProjectName is the project's stored name.
	ProjectName string `json:"projectName" example:"Payments"`
	// Email is the user's email, lowercased.
	Email string `json:"email" example:"lead@arbisoft.com"`
	// UserCreated is true when the users row was created.
	UserCreated bool `json:"userCreated"`
	// NameUpdated is true when the users row existed with another name, which was replaced.
	NameUpdated bool `json:"nameUpdated"`
	// NameIgnored is true when the given name was too long or had characters a name can't have, so it was not stored.
	// Access is granted all the same, and a stored name is kept.
	NameIgnored bool `json:"nameIgnored"`
	// AccessCreated is true when the user_project_mapping row was created.
	AccessCreated bool `json:"accessCreated"`
}

// InviteEmail identifies the project invite in the email history.
type InviteEmail struct {
	// ID is the email history id.
	ID uint64 `json:"id" example:"42"`
	// Status is QUEUED for a new email, which is sent in the background. For a duplicate it is the earlier email's
	// status: QUEUED, SENT or FAILED.
	Status string `json:"status" example:"QUEUED"`
	// Duplicate is true when an invite to this email for this project was queued recently, so none was queued now.
	Duplicate bool `json:"duplicate"`
}
