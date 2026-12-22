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
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/config"
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/models/domainlayer"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ai"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/core/runner"
	"github.com/apache/incubator-devlake/impls/dalgorm"
	"github.com/apache/incubator-devlake/impls/logruslog"
)

// These tests run the repositories' SQL on MySQL. They run only when E2E_DB_URL is set in the environment; .env is
// not read, so a URL left there can't point them at a real database by accident. They create the tables they read
// when missing, never change existing ones, and write every row inside a transaction that is always rolled back.

const (
	dbTestUser  = "repo-test-user@example.invalid"
	dbTestOther = "repo-test-other@example.invalid"
)

// githubCommit is the table of the GitHub plugin's commits, which server/ must not import.
type githubCommit struct {
	Sha            string `gorm:"primaryKey;type:varchar(40)"`
	AuthorId       int
	AuthorName     string `gorm:"type:varchar(255)"`
	AuthorEmail    string `gorm:"type:varchar(255)"`
	AuthoredDate   time.Time
	CommitterId    int
	CommitterName  string `gorm:"type:varchar(255)"`
	CommitterEmail string `gorm:"type:varchar(255)"`
	CommittedDate  time.Time
	Message        string
	Url            string `gorm:"type:varchar(255)"`
	Additions      int
	Deletions      int
	common.NoPKModel
}

func (githubCommit) TableName() string { return "_tool_github_commits" }

// issueStatusHistory is the table of the issue trace plugin's status history, which server/ must not import.
type issueStatusHistory struct {
	common.NoPKModel
	IssueId           string     `gorm:"primaryKey;type:varchar(255)"`
	Status            string     `gorm:"type:varchar(100)"`
	OriginalStatus    string     `gorm:"primaryKey;type:varchar(255)"`
	StartDate         time.Time  `gorm:"primaryKey"`
	EndDate           *time.Time `gorm:"type:timestamp"`
	IsCurrentStatus   bool       `gorm:"type:boolean"`
	IsFirstStatus     bool       `gorm:"type:boolean"`
	StatusTimeMinutes int32      `gorm:"type:integer"`
}

func (issueStatusHistory) TableName() string { return "issue_status_history" }

// testDB connects to the E2E database, or skips the test.
func testDB(t *testing.T) dal.Dal {
	t.Helper()
	url := os.Getenv("E2E_DB_URL")
	if url == "" {
		t.Skip("E2E_DB_URL is not set in the environment")
	}
	cfg := config.GetConfig()
	cfg.Set("DB_URL", url)
	gormDB, err := runner.NewGormDb(cfg, logruslog.Global)
	if err != nil {
		t.Fatalf("connect to E2E_DB_URL: %v", err)
	}
	return dalgorm.NewDalgorm(gormDB)
}

// testTx returns a transaction on the E2E database that is rolled back when the test ends, or skips the test.
func testTx(t *testing.T) dal.Transaction {
	t.Helper()
	db := testDB(t)
	for _, table := range []interface{}{
		&crossdomain.Account{}, &crossdomain.ProjectMapping{}, &crossdomain.PullRequestIssue{}, &githubCommit{}, &issueStatusHistory{}, &ticket.IssueChangelogs{}, &code.PullRequest{}, &code.PullRequestComment{},
		&code.PullRequestCommit{}, &code.Commit{}, &code.CommitParent{}, &code.RepoCommit{}, &code.Repo{}, &ticket.Issue{}, &ticket.BoardIssue{},
		&ai.AiActivity{}, &ai.AiModelUsage{}, &ai.AiToolDecision{},
	} {
		if !db.HasTable(table) {
			if err := db.AutoMigrate(table); err != nil {
				t.Fatalf("create table for %T: %v", table, err)
			}
		}
	}
	tx := db.Begin()
	t.Cleanup(func() {
		if err := tx.Rollback(); err != nil {
			t.Errorf("roll back: %v", err)
		}
	})
	return tx
}

// insert writes rows into tx, failing the test on the first error.
func insert(t *testing.T, tx dal.Transaction, rows ...interface{}) {
	t.Helper()
	for _, row := range rows {
		if err := tx.Create(row); err != nil {
			t.Fatalf("insert %T: %v", row, err)
		}
	}
}

func entity(id string) domainlayer.DomainEntity { return domainlayer.DomainEntity{Id: id} }

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestEveryRepositoryQueryRunsOnMySQL(t *testing.T) {
	tx := testTx(t)
	for _, tc := range repoCalls(t, SourceJira, SourceGitHub) {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(tx); err != nil {
				t.Errorf("error = %v, want the query to run", err)
			}
		})
	}
}

func TestGitHubReviewsOnMySQL(t *testing.T) {
	tx := testTx(t)
	const p = "github:IntegrationRepoTest:"
	in, out := day("2026-11-05"), day("2026-10-01")
	insert(t, tx,
		&crossdomain.Account{DomainEntity: entity(p + "user"), Email: "Repo-Test-User@example.invalid"},
		&crossdomain.Account{DomainEntity: entity(p + "other"), Email: dbTestOther},
		&crossdomain.Account{DomainEntity: entity(p + "no-email")},
	)
	pr := func(n, author string) *code.PullRequest {
		return &code.PullRequest{DomainEntity: entity(p + "pr" + n), AuthorId: author, CreatedDate: in}
	}
	insert(t, tx,
		pr("1", p+"other"), pr("2", p+"other"), pr("3", p+"other"), pr("4", p+"user"),
		pr("5", p+"no-email"), pr("6", p+"missing-account"), pr("7", p+"other"), pr("8", p+"other"),
	)
	comment := func(id, prNo, account, kind string, at time.Time) *code.PullRequestComment {
		return &code.PullRequestComment{DomainEntity: entity(id), PullRequestId: p + "pr" + prNo, AccountId: p + account, Type: kind, CreatedDate: at}
	}
	insert(t, tx,
		comment(p+"c1", "1", "user", "REVIEW", in), // review only
		comment(p+"c2", "2", "user", "NORMAL", in), // comment only
		comment(p+"c3", "2", "user", "NORMAL", in), // a second comment on the same pull request
		comment(p+"c4", "3", "user", "REVIEW", in), // review and comment
		comment(p+"c5", "3", "user", "DIFF", in),
		comment(p+"c6", "4", "user", "NORMAL", in), // the engineer's own pull request
		comment(p+"c7", "4", "user", "REVIEW", in),
		comment(p+"c8", "5", "user", "DIFF", in),           // the author has no email
		comment(p+"c9", "6", "user", "NORMAL", in),         // the author has no account
		comment(p+"c10", "7", "user", "NORMAL", out),       // outside the window
		comment(p+"c11", "8", "other", "NORMAL", in),       // someone else's comment
		comment("gitlab:x:c12", "2", "user", "NORMAL", in), // not GitHub
	)
	r := codeRepo(t, rowsReader(tx), SourceGitHub)

	got, err := r.Reviews(dbTestUser, day("2026-11-01"), day("2026-11-10"))

	if err != nil {
		t.Fatalf("Reviews() error = %v", err)
	}
	want := ReviewCounts{Reviews: 2, ReviewComments: 5, PullRequestsReviewed: 5}
	if got != want {
		t.Errorf("Reviews() = %+v, want %+v", got, want)
	}

	// The same rows read as another source count only that source's comment.
	gitlab, err := codeRepo(t, rowsReader(tx), "gitlab").Reviews(dbTestUser, day("2026-11-01"), day("2026-11-10"))
	if err != nil {
		t.Fatalf("gitlab Reviews() error = %v", err)
	}
	if want := (ReviewCounts{ReviewComments: 1, PullRequestsReviewed: 1}); gitlab != want {
		t.Errorf("gitlab Reviews() = %+v, want %+v", gitlab, want)
	}
}

func TestGitHubBreakdownOnMySQL(t *testing.T) {
	tx := testTx(t)
	const p = "github:IntegrationRepoTest:"
	in, out := day("2026-11-05"), day("2026-10-01")
	insert(t, tx,
		&code.Repo{DomainEntity: entity(p + "repo"), Name: "org/repo-test"},
		&crossdomain.Account{DomainEntity: entity(p + "user"), Email: dbTestUser},
		&code.Commit{Sha: "repotest-1", AuthorEmail: dbTestUser, AuthoredDate: in, CommittedDate: in, Additions: 10, Deletions: 2},
		&code.Commit{Sha: "repotest-2", AuthorEmail: "REPO-TEST-USER@example.invalid", AuthoredDate: in, CommittedDate: in, Additions: 3},
		&code.Commit{Sha: "repotest-3", AuthorEmail: dbTestOther, AuthoredDate: in, CommittedDate: in, Additions: 5},
		&code.RepoCommit{RepoId: p + "repo", CommitSha: "repotest-1"},
		&code.RepoCommit{RepoId: p + "repo", CommitSha: "repotest-2"},
		&code.RepoCommit{RepoId: p + "repo", CommitSha: "repotest-3"},
		&code.PullRequest{DomainEntity: entity(p + "pr1"), BaseRepoId: p + "repo", AuthorId: p + "user", CreatedDate: in, MergedDate: &in},
		&code.PullRequest{DomainEntity: entity(p + "pr2"), BaseRepoId: p + "repo", AuthorId: p + "nobody", CreatedDate: in, MergedDate: &in},
		&code.PullRequest{DomainEntity: entity(p + "pr-old"), BaseRepoId: p + "repo", AuthorId: p + "user", CreatedDate: out, MergedDate: &out},
		// In repo-other the engineer only merged a pull request; someone else committed.
		&code.Repo{DomainEntity: entity(p + "repo-other"), Name: "org/repo-other"},
		&code.Commit{Sha: "repotest-4", AuthorEmail: dbTestOther, AuthoredDate: in, CommittedDate: in, Additions: 7},
		&code.RepoCommit{RepoId: p + "repo-other", CommitSha: "repotest-4"},
		&code.PullRequest{DomainEntity: entity(p + "pr3"), BaseRepoId: p + "repo-other", AuthorId: p + "user", CreatedDate: out, MergedDate: &in},
	)
	r := codeRepo(t, rowsReader(tx), SourceGitHub)
	from, to := day("2026-11-01"), day("2026-11-10")

	commits, err := r.CommitsByGroup(dbTestUser, from, to, GroupByRepo)
	if err != nil {
		t.Fatalf("CommitsByGroup() error = %v", err)
	}
	prs, err := r.PullRequestsByGroup(dbTestUser, from, to, GroupByRepo)
	if err != nil {
		t.Fatalf("PullRequestsByGroup() error = %v", err)
	}

	wantCommits := []CommitGroupRow{
		{Name: "org/repo-other", RepoCommits: 1, RepoLines: 7, Contributors: 1},
		{Name: "org/repo-test", RepoCommits: 3, RepoLines: 20, Contributors: 2, EngineerCommits: 2, EngineerLines: 15},
	}
	if !reflect.DeepEqual(commits, wantCommits) {
		t.Errorf("CommitsByGroup() = %+v, want %+v", commits, wantCommits)
	}
	// pr-old was opened and merged before the window, so it is in neither count.
	wantPRs := []PullRequestGroupRow{
		{Name: "org/repo-other", RepoMerged: 1, EngineerMerged: 1},
		{Name: "org/repo-test", RepoMerged: 2, EngineerOpened: 1, EngineerMerged: 1},
	}
	if !reflect.DeepEqual(prs, wantPRs) {
		t.Errorf("PullRequestsByGroup() = %+v, want %+v", prs, wantPRs)
	}
}

func TestAIMonthlyOnMySQL(t *testing.T) {
	tx := testTx(t)
	activity := func(id, provider, email, date string, sessions, suggestions, acceptances int) *ai.AiActivity {
		return &ai.AiActivity{DomainEntity: entity("IntegrationRepoTest:" + id), Provider: provider, UserEmail: email, Date: day(date),
			Type: "CODE_EDIT", NumSessions: sessions, SuggestionsCount: suggestions, AcceptanceCount: acceptances}
	}
	insert(t, tx,
		activity("1", "copilot", dbTestUser, "2026-10-20", 2, 100, 30),
		activity("2", "copilot", dbTestUser, "2026-10-21", 3, 50, 20),
		activity("3", "copilot", dbTestUser, "2026-11-02", 1, 40, 10),
		activity("4", "cursor", dbTestUser, "2026-11-03", 4, 7, 2),
		activity("5", "cursor", "Repo-Test-User@example.invalid", "2026-11-03", 1, 3, 1),
		activity("6", "cursor", dbTestOther, "2026-11-03", 9, 99, 99),
		activity("7", "cursor", dbTestUser, "2026-09-30", 9, 99, 99), // before the first day
		activity("8", "cursor", dbTestUser, "2026-11-10", 9, 99, 99), // on toDay, which the range leaves out
		activity("9", "cursor", dbTestUser, "2026-11-04", 0, 0, 0),   // an idle day
		activity("10", "cursor", dbTestUser, "2026-10-05", 0, 0, 0),  // an idle month
	)
	reaction := activity("11", "codex", dbTestUser, "2026-11-03", 0, 3, 1)
	reaction.Type = "CODE_REVIEW_RESPONSE"
	insert(t, tx, reaction)
	r := mustRepo(t, NewAI, rowsReader(tx))

	monthly, err := r.Monthly(dbTestUser, "2026-10-01", "2026-11-10")
	if err != nil {
		t.Fatalf("Monthly() error = %v", err)
	}
	providers, err := r.Providers(dbTestUser, "2026-10-01", "2026-11-10")
	if err != nil {
		t.Fatalf("Providers() error = %v", err)
	}

	wantMonthly := []AIMonthlyRow{
		{Provider: "copilot", Month: "2026-10", ActiveDays: 2, Sessions: 5, Suggestions: 150, Acceptances: 50},
		{Provider: "copilot", Month: "2026-11", ActiveDays: 1, Sessions: 1, Suggestions: 40, Acceptances: 10},
		{Provider: "cursor", Month: "2026-11", ActiveDays: 1, Sessions: 5, Suggestions: 10, Acceptances: 3},
	}
	if len(monthly) != len(wantMonthly) {
		t.Fatalf("Monthly() = %+v, want %+v", monthly, wantMonthly)
	}
	for i := range wantMonthly {
		if monthly[i] != wantMonthly[i] {
			t.Errorf("Monthly()[%d] = %+v, want %+v", i, monthly[i], wantMonthly[i])
		}
	}
	// Each provider's months add up to its total over the same days.
	sums := map[string]AIMonthlyRow{}
	for _, m := range monthly {
		s := sums[m.Provider]
		s.Sessions, s.Suggestions, s.Acceptances = s.Sessions+m.Sessions, s.Suggestions+m.Suggestions, s.Acceptances+m.Acceptances
		sums[m.Provider] = s
	}
	for _, p := range providers {
		s := sums[p.Provider]
		if s.Sessions != p.Sessions || s.Suggestions != p.Suggestions || s.Acceptances != p.Acceptances {
			t.Errorf("%s months sum to %+v, want the provider total %+v", p.Provider, s, p)
		}
	}
}

func TestAIModelCostsLeavesOutEmptyModelsOnMySQL(t *testing.T) {
	tx := testTx(t)
	row := func(id, provider, model string, tokens int64, cost float64) *ai.AiActivity {
		return &ai.AiActivity{DomainEntity: entity("IntegrationRepoTest:" + id), Provider: provider, UserEmail: dbTestUser,
			Date: day("2026-11-03"), Type: "CODE_EDIT", Model: model, InputTokens: tokens, EstimatedCostUsd: cost}
	}
	insert(t, tx,
		row("c1", "cursor", "claude-4-sonnet", 0, 0), // a daily row naming the most used model
		row("c2", "cursor", "gpt-5", 1000, 0.25),
		row("c3", "codex", "", 0, 0),
	)
	got, err := mustRepo(t, NewAI, rowsReader(tx)).ModelCosts(dbTestUser, "2026-11-01", "2026-11-10")
	if err != nil {
		t.Fatalf("ModelCosts() error = %v", err)
	}
	want := []AIModelCostRow{{Provider: "cursor", Model: "gpt-5", InputTokens: 1000, EstimatedCostUSD: "0.25000000"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ModelCosts() = %+v, want %+v", got, want)
	}
}

func TestResolvedIssuesMustBeDoneOnMySQL(t *testing.T) {
	tx := testTx(t)
	const p = "jira:IntegrationRepoTest:"
	created, resolved := day("2026-11-01"), day("2026-11-05")
	points := 3.0
	issue := func(id, status string) *ticket.Issue {
		return &ticket.Issue{DomainEntity: entity(p + id), AssigneeId: p + "user", Status: status, CreatedDate: &created,
			ResolutionDate: &resolved, StoryPoint: &points, Type: "BUG"}
	}
	insert(t, tx,
		&crossdomain.Account{DomainEntity: entity(p + "user"), Email: dbTestUser},
		issue("done", "DONE"),
		issue("reopened", "IN_PROGRESS"), // reopened, but it kept its resolution date
	)
	r := mustRepo(t, func(db rowsReader) (*Issues, errors.Error) { return NewIssues(db, SourceJira) }, rowsReader(tx))
	from, to := day("2026-11-01"), day("2026-11-10")

	assigned, err := r.Assigned(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("Assigned() error = %v", err)
	}
	if assigned.IssuesResolved != 1 || assigned.StoryPointsResolved != 3 || assigned.IssuesInProgress != 1 {
		t.Errorf("Assigned() = %+v, want 1 resolved with 3 points and 1 in progress", assigned)
	}
	byType, err := r.ResolvedByType(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("ResolvedByType() error = %v", err)
	}
	if want := []IssueTypeRow{{IssueType: "BUG", IssuesResolved: 1, StoryPoints: 3}}; !reflect.DeepEqual(byType, want) {
		t.Errorf("ResolvedByType() = %+v, want %+v", byType, want)
	}
}

func TestIDLikeMatchesAnUnderscoreLiterallyOnMySQL(t *testing.T) {
	tx := testTx(t)
	in := day("2026-11-05")
	insert(t, tx,
		&code.Commit{Sha: "liketest-1", AuthorEmail: dbTestUser, AuthoredDate: in, CommittedDate: in},
		&code.RepoCommit{RepoId: "git_hub:IntegrationRepoTest:repo", CommitSha: "liketest-1"},
		&code.Commit{Sha: "liketest-2", AuthorEmail: dbTestUser, AuthoredDate: in, CommittedDate: in},
		&code.RepoCommit{RepoId: "gitxhub:IntegrationRepoTest:repo", CommitSha: "liketest-2"},
	)
	got, err := codeRepo(t, rowsReader(tx), "git_hub").Commits(dbTestUser, day("2026-11-01"), day("2026-11-10"))
	if err != nil {
		t.Fatalf("Commits() error = %v", err)
	}
	if got.Commits != 1 {
		t.Errorf("Commits() = %d, want 1: git_hub must not match gitxhub", got.Commits)
	}
}

func TestCodeCountsARepoUnderTwoConnectionsOnceOnMySQL(t *testing.T) {
	tx := testTx(t)
	in := day("2026-11-05")
	const url = "https://github.com/org/dup-test/pull/7"
	rows := []interface{}{
		&code.Commit{Sha: "duptest-1", AuthorEmail: dbTestUser, AuthoredDate: in, CommittedDate: in, Additions: 4},
		&code.Commit{Sha: "duptest-merge", AuthorEmail: dbTestUser, AuthoredDate: in, CommittedDate: in, Additions: 900},
		&code.CommitParent{CommitSha: "duptest-merge", ParentCommitSha: "duptest-1"},
		&code.CommitParent{CommitSha: "duptest-merge", ParentCommitSha: "duptest-other"},
	}
	// Connections 1 and 2 collect the same repository, so every pull request and comment is stored twice.
	for _, conn := range []string{"1", "2"} {
		p := "github:IntegrationRepoTest:" + conn + ":"
		rows = append(rows,
			&code.Repo{DomainEntity: entity(p + "repo"), Name: "org/dup-test"},
			&code.RepoCommit{RepoId: p + "repo", CommitSha: "duptest-1"},
			&code.RepoCommit{RepoId: p + "repo", CommitSha: "duptest-merge"},
			&crossdomain.Account{DomainEntity: entity(p + "user"), Email: dbTestUser},
			&code.PullRequest{DomainEntity: entity(p + "mine"), Url: url, BaseRepoId: p + "repo", AuthorId: p + "user", CreatedDate: in, MergedDate: &in},
			&code.PullRequestCommit{PullRequestId: p + "mine", CommitSha: "duptest-1", CommitAuthorEmail: dbTestUser, CommitAuthoredDate: in},
			&code.PullRequest{DomainEntity: entity(p + "theirs"), Url: url + "8", BaseRepoId: p + "repo", AuthorId: p + "nobody", CreatedDate: in},
			// Two inline comments sent together in one review share a time, but they are two comments.
			&code.PullRequestComment{DomainEntity: entity("github:GithubPrComment:" + conn + ":501"), PullRequestId: p + "theirs", AccountId: p + "user", CreatedDate: in, Type: "DIFF"},
			&code.PullRequestComment{DomainEntity: entity("github:GithubPrComment:" + conn + ":502"), PullRequestId: p + "theirs", AccountId: p + "user", CreatedDate: in, Type: "DIFF"},
			&code.PullRequestComment{DomainEntity: entity("github:GithubPrReview:" + conn + ":601"), PullRequestId: p + "theirs", AccountId: p + "user", CreatedDate: in, Type: "REVIEW"},
		)
	}
	insert(t, tx, rows...)
	r := codeRepo(t, rowsReader(tx), SourceGitHub)
	from, to := day("2026-11-01"), day("2026-11-10")

	commits, err := r.Commits(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("Commits() error = %v", err)
	}
	if want := (CommitCounts{Commits: 1, Additions: 4}); commits != want {
		t.Errorf("Commits() = %+v, want %+v without the merge commit", commits, want)
	}
	authored, err := r.Authored(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("Authored() error = %v", err)
	}
	if authored.PullRequestsOpened != 1 || authored.PullRequestsMerged != 1 {
		t.Errorf("Authored() = %+v, want 1 opened and 1 merged", authored)
	}
	withCommits, err := r.PullRequestsWithCommits(dbTestUser, from, to)
	if err != nil || withCommits != 1 {
		t.Errorf("PullRequestsWithCommits() = (%d, %v), want 1", withCommits, err)
	}
	reviews, err := r.Reviews(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("Reviews() error = %v", err)
	}
	if want := (ReviewCounts{Reviews: 1, ReviewComments: 2, PullRequestsReviewed: 1}); reviews != want {
		t.Errorf("Reviews() = %+v, want %+v", reviews, want)
	}
	byRepo, err := r.CommitsByGroup(dbTestUser, from, to, GroupByRepo)
	if err != nil {
		t.Fatalf("CommitsByGroup() error = %v", err)
	}
	if want := []CommitGroupRow{{Name: "org/dup-test", RepoCommits: 1, RepoLines: 4, Contributors: 1, EngineerCommits: 1, EngineerLines: 4}}; !reflect.DeepEqual(byRepo, want) {
		t.Errorf("CommitsByGroup() = %+v, want %+v", byRepo, want)
	}
	prs, err := r.PullRequestsByGroup(dbTestUser, from, to, GroupByRepo)
	if err != nil {
		t.Fatalf("PullRequestsByGroup() error = %v", err)
	}
	if want := []PullRequestGroupRow{{Name: "org/dup-test", RepoMerged: 1, EngineerOpened: 1, EngineerMerged: 1}}; !reflect.DeepEqual(prs, want) {
		t.Errorf("PullRequestsByGroup() = %+v, want %+v", prs, want)
	}
}

func TestMonthlyArraysOnMySQL(t *testing.T) {
	tx := testTx(t)
	const jira, github = "jira:IntegrationRepoTest:", "github:IntegrationRepoTest:"
	at := func(s string) *time.Time {
		v, err := time.Parse("2006-01-02 15:04:05", s)
		if err != nil {
			t.Fatal(err)
		}
		return &v
	}
	points := func(v float64) *float64 { return &v }
	issue := func(id, status, created, resolved string, sp *float64) *ticket.Issue {
		i := &ticket.Issue{DomainEntity: entity(jira + id), AssigneeId: jira + "user", Status: status, StoryPoint: sp, ResolutionDate: at(resolved)}
		if created != "" {
			i.CreatedDate = at(created)
		}
		return i
	}
	pr := func(id, conn, author, url, merged string) *code.PullRequest {
		p := github + conn + ":"
		return &code.PullRequest{DomainEntity: entity(p + id), Url: url, AuthorId: p + author, CreatedDate: *at("2026-10-01 00:00:00"), MergedDate: at(merged)}
	}
	// The window starts and ends mid-month.
	from, to := *at("2026-11-10 12:00:00"), *at("2027-01-20 06:00:00")
	insert(t, tx,
		&crossdomain.Account{DomainEntity: entity(jira + "user"), Email: dbTestUser},
		&crossdomain.Account{DomainEntity: entity(github + "1:user"), Email: dbTestUser},
		&crossdomain.Account{DomainEntity: entity(github + "2:user"), Email: dbTestUser},
		&crossdomain.Account{DomainEntity: entity(github + "1:other"), Email: dbTestOther},
		issue("last-second", "DONE", "2026-11-28 23:59:59", "2026-11-30 23:59:59", points(2)),
		issue("mid-nov", "DONE", "2026-11-14 00:00:00", "2026-11-15 00:00:00", nil),
		issue("first-second", "DONE", "2026-11-30 18:00:00", "2026-12-01 00:00:00", points(3.5)),
		issue("no-created", "DONE", "", "2027-01-19 00:00:00", points(1)),
		issue("before", "DONE", "2026-11-01 00:00:00", "2026-11-10 11:59:59", points(8)),
		issue("at-end", "DONE", "2026-11-01 00:00:00", "2027-01-20 06:00:00", points(8)),
		issue("reopened", "IN_PROGRESS", "2026-11-01 00:00:00", "2026-12-05 00:00:00", points(8)),
		&ticket.Issue{DomainEntity: entity(jira + "theirs"), AssigneeId: jira + "nobody", Status: "DONE", ResolutionDate: at("2026-12-05 00:00:00")},
		pr("last-second", "1", "user", "https://github.com/org/m/pull/1", "2026-11-30 23:59:59"),
		pr("first-second", "1", "user", "https://github.com/org/m/pull/2", "2026-12-01 00:00:00"),
		pr("two-connections", "1", "user", "https://github.com/org/m/pull/3", "2026-12-20 00:00:00"),
		pr("two-connections", "2", "user", "https://github.com/org/m/pull/3", "2026-12-20 00:00:00"),
		pr("jan", "1", "user", "https://github.com/org/m/pull/4", "2027-01-19 00:00:00"),
		pr("before", "1", "user", "https://github.com/org/m/pull/5", "2026-11-10 11:59:59"),
		pr("at-end", "1", "user", "https://github.com/org/m/pull/6", "2027-01-20 06:00:00"),
		pr("theirs", "1", "other", "https://github.com/org/m/pull/7", "2026-12-05 00:00:00"),
	)

	issues := issuesRepo(t, rowsReader(tx), SourceJira)
	byMonth, err := issues.ResolvedByMonth(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("ResolvedByMonth() error = %v", err)
	}
	wantIssues := []IssueMonthRow{
		{Month: "2026-11", IssuesResolved: 2, StoryPoints: 2, AvgResolutionHours: 36},
		{Month: "2026-12", IssuesResolved: 1, StoryPoints: 3.5, AvgResolutionHours: 6},
		{Month: "2027-01", IssuesResolved: 1, StoryPoints: 1},
	}
	if !reflect.DeepEqual(byMonth, wantIssues) {
		t.Errorf("ResolvedByMonth() = %+v, want %+v", byMonth, wantIssues)
	}
	assigned, err := issues.Assigned(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("Assigned() error = %v", err)
	}
	var resolved int64
	var sp float64
	for _, m := range byMonth {
		resolved, sp = resolved+m.IssuesResolved, sp+m.StoryPoints
	}
	if resolved != assigned.IssuesResolved || sp != assigned.StoryPointsResolved {
		t.Errorf("months sum to %d issues and %v points, want Assigned's %d and %v", resolved, sp, assigned.IssuesResolved, assigned.StoryPointsResolved)
	}

	prs := codeRepo(t, rowsReader(tx), SourceGitHub)
	merged, err := prs.MergedByMonth(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("MergedByMonth() error = %v", err)
	}
	wantMerged := []PullRequestMonthRow{{Month: "2026-11", PullRequestsMerged: 1}, {Month: "2026-12", PullRequestsMerged: 2}, {Month: "2027-01", PullRequestsMerged: 1}}
	if !reflect.DeepEqual(merged, wantMerged) {
		t.Errorf("MergedByMonth() = %+v, want %+v", merged, wantMerged)
	}
	authored, err := prs.Authored(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("Authored() error = %v", err)
	}
	var total int64
	for _, m := range merged {
		total += m.PullRequestsMerged
	}
	if total != authored.PullRequestsMerged {
		t.Errorf("months sum to %d, want Authored's %d", total, authored.PullRequestsMerged)
	}
}

func TestMergedPullRequestCountsOnMySQL(t *testing.T) {
	tx := testTx(t)
	in, out := day("2026-11-05"), day("2026-10-01")
	const trailer = "fix\n\nCo-Authored-By: Claude <noreply@anthropic.com>"
	pr := func(conn, id, author, mergeSha string, merged time.Time) *code.PullRequest {
		p := "github:IntegrationRepoTest:" + conn + ":"
		return &code.PullRequest{DomainEntity: entity(p + id), Url: "https://github.com/org/counts/pull/" + id, AuthorId: p + author,
			CreatedDate: out, MergedDate: &merged, MergeCommitSha: mergeSha}
	}
	link := func(conn, id, key string) *crossdomain.PullRequestIssue {
		p := "github:IntegrationRepoTest:" + conn + ":" + id
		return &crossdomain.PullRequestIssue{PullRequestId: p, IssueId: "jira:IntegrationRepoTest:" + key + id, IssueKey: key}
	}
	commit := func(conn, id, sha string) *code.PullRequestCommit {
		return &code.PullRequestCommit{PullRequestId: "github:IntegrationRepoTest:" + conn + ":" + id, CommitSha: sha, CommitAuthoredDate: in}
	}
	insert(t, tx,
		&crossdomain.Account{DomainEntity: entity("github:IntegrationRepoTest:1:user"), Email: dbTestUser},
		&crossdomain.Account{DomainEntity: entity("github:IntegrationRepoTest:2:user"), Email: dbTestUser},
		&crossdomain.Account{DomainEntity: entity("github:IntegrationRepoTest:1:other"), Email: dbTestOther},
		pr("1", "linked", "user", "", in), link("1", "linked", "ABC-1"),
		pr("1", "blank-key", "user", "", in), link("1", "blank-key", ""),
		pr("1", "linked-old", "user", "", out), link("1", "linked-old", "ABC-2"),
		pr("1", "linked-theirs", "other", "", in), link("1", "linked-theirs", "ABC-3"),
		// A pull request stored under two connections counts once.
		pr("1", "dual", "user", "", in), link("1", "dual", "ABC-4"), commit("1", "dual", "countstest-dual"),
		pr("2", "dual", "user", "", in), link("2", "dual", "ABC-4"), commit("2", "dual", "countstest-dual"),
		pr("1", "ai-commit", "user", "", in), commit("1", "ai-commit", "countstest-ai"),
		pr("1", "ai-squash", "user", "countstest-squash", in),
		pr("1", "plain-text", "user", "", in), commit("1", "plain-text", "countstest-text"),
		pr("1", "plain-merge", "user", "countstest-merge", in),
		pr("1", "ai-old", "user", "", out), commit("1", "ai-old", "countstest-ai"),
		pr("1", "ai-theirs", "other", "", in), commit("1", "ai-theirs", "countstest-ai"),
		&code.Commit{Sha: "countstest-dual", Message: trailer, AuthoredDate: in, CommittedDate: in},
		&code.Commit{Sha: "countstest-ai", Message: trailer, AuthoredDate: in, CommittedDate: in},
		&code.Commit{Sha: "countstest-text", Message: "mention noreply@anthropic.com only", AuthoredDate: in, CommittedDate: in},
		&code.Commit{Sha: "countstest-merge", Message: "Merge pull request #1", AuthoredDate: in, CommittedDate: in},
		&githubCommit{Sha: "countstest-squash", Message: trailer, AuthoredDate: in, CommittedDate: in},
	)
	r := codeRepo(t, rowsReader(tx), SourceGitHub)
	from, to := day("2026-11-01"), day("2026-11-10")

	linked, err := r.LinkedToIssue(dbTestUser, from, to)
	if err != nil || linked != 2 {
		t.Errorf("LinkedToIssue() = (%d, %v), want 2: linked and dual", linked, err)
	}
	assisted, err := r.AIAssisted(dbTestUser, from, to)
	if err != nil || assisted != 3 {
		t.Errorf("AIAssisted() = (%d, %v), want 3: ai-commit, ai-squash and dual", assisted, err)
	}
}

func TestReviewTurnaroundOnMySQL(t *testing.T) {
	tx := testTx(t)
	const p = "github:IntegrationRepoTest:"
	hour := func(s string) time.Time {
		v, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	pr := func(id, author, created string) *code.PullRequest {
		return &code.PullRequest{DomainEntity: entity(p + id), Url: "https://github.com/org/turnaround/pull/" + id, AuthorId: p + author, CreatedDate: hour(created)}
	}
	n := 0
	comment := func(prID, at string) *code.PullRequestComment {
		n++
		return &code.PullRequestComment{DomainEntity: entity(fmt.Sprintf("github:GithubPrComment:1:%d", n)), PullRequestId: p + prID, AccountId: p + "user", Type: "NORMAL", CreatedDate: hour(at)}
	}
	late, merged := pr("late", "other", "2026-11-11 00:00"), hour("2026-11-11 12:00")
	late.MergedDate = &merged
	insert(t, tx,
		&crossdomain.Account{DomainEntity: entity(p + "user"), Email: dbTestUser},
		&crossdomain.Account{DomainEntity: entity(p + "other"), Email: dbTestOther},
		// First review a day after opening, before the window; a later one inside it.
		pr("early", "other", "2026-11-01 00:00"), comment("early", "2026-11-02 00:00"), comment("early", "2026-11-12 00:00"),
		pr("fast", "other", "2026-11-11 00:00"), comment("fast", "2026-11-11 06:00"),
		pr("outside", "other", "2026-11-01 00:00"), comment("outside", "2026-11-05 00:00"),
		pr("own", "user", "2026-11-11 00:00"), comment("own", "2026-11-11 01:00"),
		// First comment after the merge: left out.
		late, comment("late", "2026-11-12 00:00"),
		// A comment dated before the pull request opened counts as 0h.
		pr("negative", "other", "2026-11-11 00:00"), comment("negative", "2026-11-10 23:00"),
	)
	r := codeRepo(t, rowsReader(tx), SourceGitHub)

	got, err := r.ReviewTurnaround(dbTestUser, day("2026-11-10"), day("2026-11-20"))
	if err != nil {
		t.Fatalf("ReviewTurnaround() error = %v", err)
	}
	if got == nil || *got != 10 {
		t.Errorf("ReviewTurnaround() = %v, want 10: (24h + 6h + 0h) / 3", got)
	}
	none, err := r.ReviewTurnaround(dbTestOther, day("2026-11-10"), day("2026-11-20"))
	if err != nil || none != nil {
		t.Errorf("ReviewTurnaround() with no reviews = (%v, %v), want nil", none, err)
	}
}

func TestResolvedBySizeOnMySQL(t *testing.T) {
	tx := testTx(t)
	const p = "jira:IntegrationRepoTest:"
	resolved := day("2026-11-05")
	size := func(id string, points *float64) *ticket.Issue {
		return &ticket.Issue{DomainEntity: entity(p + id), AssigneeId: p + "user", Status: "DONE", ResolutionDate: &resolved, StoryPoint: points}
	}
	pts := func(v float64) *float64 { return &v }
	insert(t, tx,
		&crossdomain.Account{DomainEntity: entity(p + "user"), Email: dbTestUser},
		size("1.9", pts(1.9)), size("2", pts(2)), size("4.5", pts(4.5)), size("5", pts(5)), size("8", pts(8)), size("13", pts(13)),
		size("0", pts(0)), size("nil", nil), size("xl2", pts(21)),
	)
	r := issuesRepo(t, rowsReader(tx), SourceJira)
	from, to := day("2026-11-01"), day("2026-11-10")

	got, err := r.ResolvedBySize(dbTestUser, from, to)

	if err != nil {
		t.Fatalf("ResolvedBySize() error = %v", err)
	}
	want := []IssueSizeRow{
		{Size: "XS", IssuesResolved: 1, StoryPoints: 1.9}, {Size: "S", IssuesResolved: 2, StoryPoints: 6.5}, {Size: "M", IssuesResolved: 1, StoryPoints: 5},
		{Size: "L", IssuesResolved: 1, StoryPoints: 8}, {Size: "XL", IssuesResolved: 2, StoryPoints: 34}, {Size: "UNSIZED", IssuesResolved: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ResolvedBySize() = %+v, want %+v", got, want)
	}
	assigned, err := r.Assigned(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("Assigned() error = %v", err)
	}
	var count int64
	for _, row := range got {
		count += row.IssuesResolved
	}
	if count != assigned.IssuesResolved {
		t.Errorf("bands sum to %d issues, want Assigned's %d", count, assigned.IssuesResolved)
	}
}

func TestReopensOnMySQL(t *testing.T) {
	tx := testTx(t)
	const p = "jira:IntegrationRepoTest:"
	in, out := day("2026-11-05"), day("2026-10-05")
	issue := func(id, assignee, original string, resolved *time.Time) *ticket.Issue {
		status := "DONE"
		if id == "unresolved" || id == "reopened-cancelled" {
			status = "IN_PROGRESS"
		}
		return &ticket.Issue{DomainEntity: entity(p + id), AssigneeId: p + assignee, Status: status, OriginalStatus: original, ResolutionDate: resolved}
	}
	n := 0
	// change is a status change; from and to are the standard statuses, ofrom and oto the original ones.
	change := func(id, from, to, ofrom, oto string, at time.Time) *ticket.IssueChangelogs {
		n++
		return &ticket.IssueChangelogs{DomainEntity: entity(fmt.Sprintf("%schange%d", p, n)), IssueId: p + id, FieldName: "status",
			FromValue: from, ToValue: to, OriginalFromValue: ofrom, OriginalToValue: oto, CreatedDate: at}
	}
	board := func(id, issueID string) *ticket.BoardIssue {
		return &ticket.BoardIssue{BoardId: p + id, IssueId: p + issueID}
	}
	project := func(name, boardID string) *crossdomain.ProjectMapping {
		return &crossdomain.ProjectMapping{ProjectName: name, Table: "boards", RowId: p + boardID}
	}
	insert(t, tx,
		&crossdomain.Account{DomainEntity: entity(p + "user"), Email: dbTestUser},
		&crossdomain.Account{DomainEntity: entity(p + "other"), Email: dbTestOther},
		issue("standard", "user", "Shipped", &in), change("standard", "DONE", "IN_PROGRESS", "Shipped", "Doing", in),
		issue("names", "user", "Done", &in), change("names", "", "", "Done", "In Progress", in),
		issue("done-to-done", "user", "Closed", &in), change("done-to-done", "DONE", "DONE", "Done", "Closed", in),
		issue("cancelled", "user", "Done", &in), change("cancelled", "", "", "Done", "Cancelled", in),
		issue("twice", "user", "Done", &in), change("twice", "DONE", "TODO", "Done", "To Do", in), change("twice", "DONE", "TODO", "Done", "To Do", in),
		issue("outside", "user", "Done", &in), change("outside", "DONE", "TODO", "Done", "To Do", out),
		issue("no-changes", "user", "Done", &in),
		issue("dropped", "user", "Cancelled", &in), change("dropped", "TODO", "DONE", "To Do", "Cancelled", in),
		issue("unresolved", "user", "In Progress", &in), change("unresolved", "DONE", "IN_PROGRESS", "Done", "In Progress", in),
		issue("no-date", "user", "Done", nil),
		issue("reopened-cancelled", "user", "In Progress", &in), change("reopened-cancelled", "DONE", "IN_PROGRESS", "Cancelled", "In Progress", in),
		issue("theirs", "other", "Done", &in),
		&ticket.Issue{DomainEntity: entity("github:IntegrationRepoTest:issue"), AssigneeId: p + "user", Status: "DONE", ResolutionDate: &in},
		// A board shared by two projects counts in both; an issue on two boards of one project counts once there.
		board("board", "standard"), board("board", "names"), board("board", "done-to-done"), board("board", "cancelled"), board("board", "twice"),
		board("board", "outside"), board("board", "no-changes"), board("board", "dropped"), board("board", "unresolved"), board("board", "no-date"), board("board", "reopened-cancelled"),
		board("board2", "standard"), board("quiet", "theirs"), &ticket.BoardIssue{BoardId: "github:IntegrationRepoTest:board", IssueId: "github:IntegrationRepoTest:issue"},
		project("Akina", "board"), project("Beta", "board"), project("Akina", "board2"), project("Quiet", "quiet"), &crossdomain.ProjectMapping{ProjectName: "Hub", Table: "boards", RowId: "github:IntegrationRepoTest:board"},
	)
	r := issuesRepo(t, rowsReader(tx), SourceJira)
	from, to := day("2026-11-01"), day("2026-11-10")

	mine, err := r.Reopens(dbTestUser, from, to)
	if err != nil {
		t.Fatalf("Reopens() error = %v", err)
	}
	if want := (ReopenRow{ReopenedIssues: 4, ReopenDenominator: 9, HasHistory: true}); mine != want {
		t.Errorf("Reopens() = %+v, want %+v", mine, want)
	}
	// Reopened: standard, names, twice and unresolved. Open again or not, they stay resolved; leaving Cancelled is no reopen.
	// An engineer whose resolved issue has no status history has no rate.
	theirs, err := r.Reopens(dbTestOther, from, to)
	if err != nil {
		t.Fatalf("Reopens() error = %v", err)
	}
	if want := (ReopenRow{ReopenDenominator: 1}); theirs != want {
		t.Errorf("Reopens() for the engineer with no history = %+v, want %+v", theirs, want)
	}
	teams, err := r.TeamReopens([]string{"Akina", "Beta", "Quiet", "Hub", "Missing"}, from, to)
	if err != nil {
		t.Fatalf("TeamReopens() error = %v", err)
	}
	byTeam := map[string]ReopenRow{}
	for _, row := range teams {
		byTeam[row.Team] = row
	}
	want := map[string]ReopenRow{
		"Akina": {Team: "Akina", ReopenedIssues: 4, ReopenDenominator: 9, HasHistory: true},
		"Beta":  {Team: "Beta", ReopenedIssues: 4, ReopenDenominator: 9, HasHistory: true},
		"Quiet": {Team: "Quiet", ReopenDenominator: 1},
	}
	if !reflect.DeepEqual(byTeam, want) {
		t.Errorf("TeamReopens() = %+v, want %+v", byTeam, want)
	}
	none, err := r.TeamReopens(nil, from, to)
	if err != nil || len(none) != 0 {
		t.Errorf("TeamReopens(nil) = (%+v, %v), want no rows", none, err)
	}
}

func TestCycleTimeByMonthOnMySQL(t *testing.T) {
	tx := testTx(t)
	const p = "jira:IntegrationRepoTest:"
	at := func(s string) time.Time {
		v, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	issue := func(id, resolved string) *ticket.Issue {
		r := at(resolved)
		return &ticket.Issue{DomainEntity: entity(p + id), AssigneeId: p + "user", Status: "DONE", ResolutionDate: &r}
	}
	// step is one row of an issue's status history: its standard status, its original status and when it started.
	step := func(id, status, original, start string) *issueStatusHistory {
		return &issueStatusHistory{IssueId: p + id, Status: status, OriginalStatus: original, StartDate: at(start)}
	}
	epic, subtask := issue("epic", "2026-11-04 00:00"), issue("subtask", "2026-11-04 00:00")
	epic.OriginalType, subtask.IsSubtask = "Epic", true
	insert(t, tx,
		&crossdomain.Account{DomainEntity: entity(p + "user"), Email: dbTestUser},
		// Work starts at In Progress, not at In Review or Blocked before it: 2 days.
		issue("review-first", "2026-11-04 00:00"),
		step("review-first", "TODO", "To Do", "2026-11-01 00:00"), step("review-first", "IN_PROGRESS", "In Review", "2026-11-01 06:00"),
		step("review-first", "IN_PROGRESS", "Blocked", "2026-11-01 12:00"), step("review-first", "IN_PROGRESS", "In Progress", "2026-11-02 00:00"),
		step("review-first", "DONE", "Done", "2026-11-04 00:00"),
		// A custom name for an in-progress status counts: 1 day.
		issue("custom", "2026-11-04 00:00"),
		step("custom", "TODO", "To Do", "2026-11-01 00:00"), step("custom", "IN_PROGRESS", "Doing", "2026-11-03 00:00"), step("custom", "DONE", "Done", "2026-11-04 00:00"),
		epic, step("epic", "IN_PROGRESS", "In Progress", "2026-11-01 00:00"), step("epic", "DONE", "Done", "2026-11-04 00:00"),
		subtask, step("subtask", "IN_PROGRESS", "In Progress", "2026-11-01 00:00"), step("subtask", "DONE", "Done", "2026-11-04 00:00"),
		issue("straight-to-done", "2026-11-04 00:00"),
		step("straight-to-done", "TODO", "To Do", "2026-11-01 00:00"), step("straight-to-done", "DONE", "Done", "2026-11-04 00:00"),
		// Its last status isn't done, whatever the issue says.
		issue("ends-in-review", "2026-11-04 00:00"),
		step("ends-in-review", "IN_PROGRESS", "In Progress", "2026-11-01 00:00"), step("ends-in-review", "IN_PROGRESS", "In Review", "2026-11-04 00:00"),
		// The month comes from the resolution date: this one started in November and counts in December.
		issue("across", "2026-12-01 12:00"),
		step("across", "IN_PROGRESS", "In Progress", "2026-11-30 12:00"), step("across", "DONE", "Done", "2026-12-01 12:00"),
		// A done row and another row share the latest start: the done one is the latest, 2 days.
		issue("tied", "2026-11-04 00:00"),
		step("tied", "IN_PROGRESS", "In Progress", "2026-11-02 00:00"), step("tied", "DONE", "Done", "2026-11-04 00:00"),
		step("tied", "IN_PROGRESS", "Blocked", "2026-11-04 00:00"),
		issue("december", "2026-12-03 06:00"),
		step("december", "IN_PROGRESS", "In Progress", "2026-12-01 00:00"), step("december", "DONE", "Done", "2026-12-03 06:00"),
	)

	got, err := issuesRepo(t, rowsReader(tx), SourceJira).CycleTimeByMonth(dbTestUser, day("2026-11-01"), day("2027-01-01"))

	if err != nil {
		t.Fatalf("CycleTimeByMonth() error = %v", err)
	}
	want := []CycleTimeRow{{Month: "2026-11", Issues: 3, Minutes: 2*1440 + 1440 + 2*1440}, {Month: "2026-12", Issues: 2, Minutes: 1440 + 2*1440 + 360}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CycleTimeByMonth() = %+v, want %+v", got, want)
	}
}
