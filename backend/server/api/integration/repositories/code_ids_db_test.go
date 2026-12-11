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
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
)

func TestGitHubIDsOnMySQL(t *testing.T) {
	tx := testTx(t)
	const p = "github:IntegrationIDsTest:"
	hasher := NewIDHasher("test-key")
	id := hasher.Hash

	// Authors A, B and C commit in 2023, A and B in 2024, A and D in 2025. E only merges, and F has no email.
	type commit struct {
		sha, email string
		at         time.Time
	}
	commits := []commit{
		{"idstest-1", "a@example.invalid", day("2023-03-01")}, {"idstest-2", "B@example.invalid", day("2023-03-02")},
		{"idstest-3", "c@example.invalid", day("2023-03-03")}, {"idstest-4", "a@example.invalid", day("2024-03-01")},
		{"idstest-5", "b@example.invalid", day("2024-03-02")}, {"idstest-6", "A@example.invalid", day("2025-03-01")},
		{"idstest-7", "d@example.invalid", day("2025-03-02")}, {"idstest-8", "e@example.invalid", day("2025-03-03")},
	}
	rows := []interface{}{
		&code.Repo{DomainEntity: entity(p + "repo-1"), Name: "org/ids-one"},
		&code.Repo{DomainEntity: entity(p + "repo-2"), Name: "org/ids-two"},
		&code.Repo{DomainEntity: entity(p + "repo-quiet"), Name: "org/ids-quiet"},
		&crossdomain.ProjectMapping{ProjectName: "ids-team", Table: "repos", RowId: p + "repo-1"},
		&crossdomain.ProjectMapping{ProjectName: "ids-team", Table: "repos", RowId: p + "repo-2"},
		&code.CommitParent{CommitSha: "idstest-8", ParentCommitSha: "idstest-7"},
		&code.CommitParent{CommitSha: "idstest-8", ParentCommitSha: "idstest-other"},
	}
	for i, c := range commits {
		repo := p + "repo-1"
		if i%2 == 1 {
			repo = p + "repo-2" // A, B and C's commits spread over two repositories of one team
		}
		rows = append(rows,
			&code.Commit{Sha: c.sha, AuthorEmail: c.email, AuthoredDate: c.at, CommittedDate: c.at, Additions: 1},
			&code.RepoCommit{RepoId: repo, CommitSha: c.sha},
		)
	}
	insert(t, tx, rows...)
	r, err := NewCode(rowsReader(tx), SourceGitHub, WithIDHasher(hasher))
	if err != nil {
		t.Fatalf("NewCode() error = %v", err)
	}
	slices := [][2]time.Time{
		{day("2023-01-01"), day("2024-01-01")}, {day("2024-01-01"), day("2025-01-01")}, {day("2025-01-01"), day("2026-01-01")},
	}

	for _, group := range []struct {
		group Group
		names []string
	}{{GroupByRepo, []string{"org/ids-one", "org/ids-two"}}, {GroupByTeam, []string{"ids-team"}}} {
		union := map[string]bool{}
		for _, s := range slices {
			ids, err := r.ContributorIDsByGroup(s[0], s[1], group.group)
			if err != nil {
				t.Fatalf("ContributorIDsByGroup(%v) error = %v", s, err)
			}
			counts, err := r.CommitsByGroup("nobody@example.invalid", s[0], s[1], group.group)
			if err != nil {
				t.Fatalf("CommitsByGroup(%v) error = %v", s, err)
			}
			for _, row := range counts {
				if got := int64(len(ids[row.Name])); got != row.Contributors {
					t.Errorf("group %d %q %v: %d ids, want %d, the Contributors count", group.group, row.Name, s, got, row.Contributors)
				}
				if !sort.StringsAreSorted(ids[row.Name]) {
					t.Errorf("group %d %q ids = %v, want sorted", group.group, row.Name, ids[row.Name])
				}
			}
			if group.group == GroupByTeam {
				for _, v := range ids["ids-team"] {
					union[v] = true
				}
			}
		}
		if group.group == GroupByTeam && len(union) != 4 {
			t.Errorf("union of the three slices' team ids has %d ids, want 4 (A, B, C, D; E only merged)", len(union))
		}
	}

	team2023, err := r.ContributorIDsByGroup(slices[0][0], slices[0][1], GroupByTeam)
	if err != nil {
		t.Fatalf("ContributorIDsByGroup() error = %v", err)
	}
	want := []string{id("a@example.invalid"), id("b@example.invalid"), id("c@example.invalid")}
	sort.Strings(want)
	if !reflect.DeepEqual(team2023["ids-team"], want) {
		t.Errorf("2023 team ids = %v, want the hashes of the lowercased emails of A, B and C: %v", team2023["ids-team"], want)
	}
	if _, ok := team2023["org/ids-quiet"]; ok {
		t.Error("a group with no commits has an entry, want it absent")
	}
}

func TestGitHubPullRequestIDsOnMySQL(t *testing.T) {
	tx := testTx(t)
	const p = "github:IntegrationIDsTest:"
	const url = "https://github.com/org/ids-test/pull/1"
	hasher := NewIDHasher("test-key")
	dec, jan := day("2024-12-20"), day("2025-01-05")
	insert(t, tx,
		&crossdomain.Account{DomainEntity: entity(p + "user"), Email: dbTestUser},
		&crossdomain.Account{DomainEntity: entity(p + "other"), Email: dbTestOther},
		// pr1 has commits and reviews in December and January. pr2 has no url. pr3 is the engineer's own.
		&code.PullRequest{DomainEntity: entity(p + "pr1"), Url: url, AuthorId: p + "other", CreatedDate: dec},
		&code.PullRequest{DomainEntity: entity(p + "pr2"), AuthorId: p + "other", CreatedDate: dec},
		&code.PullRequest{DomainEntity: entity(p + "pr3"), Url: url + "3", AuthorId: p + "user", CreatedDate: dec},
		// The same pull request collected under a second connection must have the same id.
		&code.PullRequest{DomainEntity: entity("github:IntegrationIDsTest:2:pr1"), Url: url, AuthorId: p + "other", CreatedDate: dec},
		&code.PullRequestCommit{PullRequestId: p + "pr1", CommitSha: "idspr-1", CommitAuthorEmail: dbTestUser, CommitAuthoredDate: dec},
		&code.PullRequestCommit{PullRequestId: p + "pr1", CommitSha: "idspr-2", CommitAuthorEmail: dbTestUser, CommitAuthoredDate: jan},
		&code.PullRequestCommit{PullRequestId: p + "pr2", CommitSha: "idspr-3", CommitAuthorEmail: dbTestUser, CommitAuthoredDate: jan},
		&code.PullRequestCommit{PullRequestId: "github:IntegrationIDsTest:2:pr1", CommitSha: "idspr-1", CommitAuthorEmail: dbTestUser, CommitAuthoredDate: dec},
		&code.PullRequestComment{DomainEntity: entity(p + "c1"), PullRequestId: p + "pr1", AccountId: p + "user", Type: "REVIEW", CreatedDate: dec},
		&code.PullRequestComment{DomainEntity: entity(p + "c2"), PullRequestId: p + "pr1", AccountId: p + "user", Type: "NORMAL", CreatedDate: jan},
		&code.PullRequestComment{DomainEntity: entity(p + "c3"), PullRequestId: p + "pr2", AccountId: p + "user", Type: "DIFF", CreatedDate: dec},
		&code.PullRequestComment{DomainEntity: entity(p + "c4"), PullRequestId: p + "pr3", AccountId: p + "user", Type: "NORMAL", CreatedDate: dec}, // own pull request
	)
	r, err := NewCode(rowsReader(tx), SourceGitHub, WithIDHasher(hasher))
	if err != nil {
		t.Fatalf("NewCode() error = %v", err)
	}
	decWindow := [2]time.Time{day("2024-12-01"), day("2025-01-01")}
	janWindow := [2]time.Time{day("2025-01-01"), day("2025-02-01")}
	pr1, pr2 := hasher.Hash(url), hasher.Hash(p+"pr2")

	for _, tc := range []struct {
		name                string
		window              [2]time.Time
		wantCommits, wantRv []string
	}{
		{"december", decWindow, []string{pr1}, []string{pr1, pr2}},
		{"january", janWindow, []string{pr1, pr2}, []string{pr1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withCommits, err := r.PullRequestIDsWithCommits(dbTestUser, tc.window[0], tc.window[1])
			if err != nil {
				t.Fatalf("PullRequestIDsWithCommits() error = %v", err)
			}
			reviewed, err := r.PullRequestIDsReviewed(dbTestUser, tc.window[0], tc.window[1])
			if err != nil {
				t.Fatalf("PullRequestIDsReviewed() error = %v", err)
			}
			counts, err := r.PullRequestsWithCommits(dbTestUser, tc.window[0], tc.window[1])
			if err != nil {
				t.Fatalf("PullRequestsWithCommits() error = %v", err)
			}
			reviews, err := r.Reviews(dbTestUser, tc.window[0], tc.window[1])
			if err != nil {
				t.Fatalf("Reviews() error = %v", err)
			}
			sort.Strings(tc.wantCommits)
			sort.Strings(tc.wantRv)
			if !reflect.DeepEqual(withCommits, tc.wantCommits) || int64(len(withCommits)) != counts {
				t.Errorf("PullRequestIDsWithCommits() = %v (count %d), want %v", withCommits, counts, tc.wantCommits)
			}
			if !reflect.DeepEqual(reviewed, tc.wantRv) || int64(len(reviewed)) != reviews.PullRequestsReviewed {
				t.Errorf("PullRequestIDsReviewed() = %v (count %d), want %v", reviewed, reviews.PullRequestsReviewed, tc.wantRv)
			}
		})
	}
}
