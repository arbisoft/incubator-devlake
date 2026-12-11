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

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/server/api/integration/repositories"
	"github.com/apache/incubator-devlake/server/api/integration/utils"
)

// fakeIDs implements githubIDReader with canned ids, counts its calls, and fails the method named in failOn.
type fakeIDs struct {
	contributors map[repositories.Group]map[string][]string
	withCommits  []string
	reviewed     []string
	failOn       string
	calls        []string
	email        string
	from, to     time.Time
}

var _ githubIDReader = (*fakeIDs)(nil)

func (f *fakeIDs) record(method string) errors.Error {
	f.calls = append(f.calls, method)
	if f.failOn == method {
		return errRepo
	}
	return nil
}

func (f *fakeIDs) ContributorIDsByGroup(from, to time.Time, group repositories.Group) (map[string][]string, errors.Error) {
	f.from, f.to = from, to
	return f.contributors[group], f.record("ContributorIDsByGroup")
}

func (f *fakeIDs) PullRequestIDsWithCommits(email string, from, to time.Time) ([]string, errors.Error) {
	f.email = email
	return f.withCommits, f.record("PullRequestIDsWithCommits")
}

func (f *fakeIDs) PullRequestIDsReviewed(email string, from, to time.Time) ([]string, errors.Error) {
	return f.reviewed, f.record("PullRequestIDsReviewed")
}

func newServiceWithIDs(t *testing.T, repos *fakeRepos, ids githubIDReader) *StatsService {
	t.Helper()
	s, err := NewStatsService(repos, repos, repos, repos, WithClock(func() time.Time { return fixedNow }), WithGitHubIDs(ids))
	if err != nil {
		t.Fatalf("NewStatsService() error = %v", err)
	}
	return s
}

// idsRepos has one repository where the engineer committed, and one where they only opened a pull request.
func idsRepos() *fakeRepos {
	return &fakeRepos{
		commitGroups: map[repositories.Group][]repositories.CommitGroupRow{
			repositories.GroupByRepo: {{Name: "org/a", RepoCommits: 4, Contributors: 2, EngineerCommits: 1}},
			repositories.GroupByTeam: {{Name: "Akina", RepoCommits: 4, Contributors: 2, EngineerCommits: 1}},
		},
		prGroups: map[repositories.Group][]repositories.PullRequestGroupRow{
			repositories.GroupByRepo: {{Name: "org/b", RepoMerged: 1, EngineerOpened: 1}},
		},
	}
}

func TestGitHubWithIncludeIDsFillsEveryList(t *testing.T) {
	ids := &fakeIDs{
		contributors: map[repositories.Group]map[string][]string{
			repositories.GroupByRepo: {"org/a": {"c1", "c2"}},
			repositories.GroupByTeam: {"Akina": {"c1", "c2"}},
		},
		withCommits: []string{"p1", "p2"},
		reviewed:    []string{"p3"},
	}

	got, err := newServiceWithIDs(t, idsRepos(), ids).GitHub(" ABC@arbisoft.com ", utils.Period{TimeFrame: "30d", IncludeIDs: "true"})

	if err != nil {
		t.Fatalf("GitHub() error = %v", err)
	}
	wantRepo := map[string][]string{"org/a": {"c1", "c2"}, "org/b": {}}
	for _, e := range got.ByRepo {
		if e.ContributorIDs == nil || !reflect.DeepEqual(*e.ContributorIDs, wantRepo[e.Name]) {
			t.Errorf("byRepo %q contributorIds = %v, want %v", e.Name, e.ContributorIDs, wantRepo[e.Name])
		}
	}
	if len(got.ByRepo) != 2 {
		t.Errorf("byRepo has %d entries, want 2: %+v", len(got.ByRepo), got.ByRepo)
	}
	if len(got.ByTeam) != 1 || got.ByTeam[0].ContributorIDs == nil || !reflect.DeepEqual(*got.ByTeam[0].ContributorIDs, []string{"c1", "c2"}) {
		t.Errorf("byTeam = %+v, want one entry with contributorIds c1, c2", got.ByTeam)
	}
	if got.PullRequestsWithCommitsIDs == nil || !reflect.DeepEqual(*got.PullRequestsWithCommitsIDs, []string{"p1", "p2"}) {
		t.Errorf("pullRequestsWithCommitsIds = %v, want p1, p2", got.PullRequestsWithCommitsIDs)
	}
	if got.PullRequestsReviewedIDs == nil || !reflect.DeepEqual(*got.PullRequestsReviewedIDs, []string{"p3"}) {
		t.Errorf("pullRequestsReviewedIds = %v, want p3", got.PullRequestsReviewedIDs)
	}
	if ids.email != "abc@arbisoft.com" || !ids.from.Equal(got.From) || !ids.to.Equal(got.To) {
		t.Errorf("ids read for (%q, %v, %v), want the lowercased email and the response window %v to %v", ids.email, ids.from, ids.to, got.From, got.To)
	}
}

func TestGitHubReadsIDsInFourQueriesWhateverTheGroupCount(t *testing.T) {
	repos := &fakeRepos{commitGroups: map[repositories.Group][]repositories.CommitGroupRow{}}
	rows := make([]repositories.CommitGroupRow, 0, 50)
	for i := 0; i < 50; i++ {
		rows = append(rows, repositories.CommitGroupRow{Name: string(rune('a'+i%26)) + string(rune('a'+i/26)), EngineerCommits: 1, Contributors: 1})
	}
	repos.commitGroups[repositories.GroupByRepo] = rows
	ids := &fakeIDs{}

	if _, err := newServiceWithIDs(t, repos, ids).GitHub("abc@arbisoft.com", utils.Period{TimeFrame: "1w", IncludeIDs: "true"}); err != nil {
		t.Fatalf("GitHub() error = %v", err)
	}

	if len(ids.calls) != 4 {
		t.Errorf("id reads = %v, want 4, one per list kind and not one per group", ids.calls)
	}
}

func TestGitHubWithoutIncludeIDsReadsNoIDsAndLeavesTheFieldsOut(t *testing.T) {
	for _, value := range []string{"", "false"} {
		t.Run("include_ids="+value, func(t *testing.T) {
			ids := &fakeIDs{withCommits: []string{"p1"}}

			got, err := newServiceWithIDs(t, idsRepos(), ids).GitHub("abc@arbisoft.com", utils.Period{TimeFrame: "30d", IncludeIDs: value})

			if err != nil {
				t.Fatalf("GitHub() error = %v", err)
			}
			if len(ids.calls) != 0 {
				t.Errorf("id reads = %v, want none", ids.calls)
			}
			body, jsonErr := json.Marshal(got)
			if jsonErr != nil {
				t.Fatalf("json.Marshal() error = %v", jsonErr)
			}
			for _, field := range []string{"contributorIds", "pullRequestsWithCommitsIds", "pullRequestsReviewedIds"} {
				if strings.Contains(string(body), field) {
					t.Errorf("body = %s, want no %s", body, field)
				}
			}
		})
	}
}

func TestGitHubWithIncludeIDsKeepsEmptyListsInTheJSON(t *testing.T) {
	got, err := newServiceWithIDs(t, idsRepos(), &fakeIDs{}).GitHub("abc@arbisoft.com", utils.Period{TimeFrame: "30d", IncludeIDs: "true"})
	if err != nil {
		t.Fatalf("GitHub() error = %v", err)
	}

	body, jsonErr := json.Marshal(got)
	if jsonErr != nil {
		t.Fatalf("json.Marshal() error = %v", jsonErr)
	}

	for _, want := range []string{`"pullRequestsWithCommitsIds":[]`, `"pullRequestsReviewedIds":[]`, `"contributorIds":[]`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("body = %s, want %s", body, want)
		}
	}
	if strings.Contains(string(body), "null") {
		t.Errorf("body = %s, want no null", body)
	}
}

func TestGitHubRejectsAnIncludeIDsValueThatIsNotTrueOrFalse(t *testing.T) {
	for _, value := range []string{"yes", "TRUE", "True", "1", "0", " true", "no"} {
		t.Run(value, func(t *testing.T) {
			repos := idsRepos()

			_, err := newServiceWithIDs(t, repos, &fakeIDs{}).GitHub("abc@arbisoft.com", utils.Period{TimeFrame: "1w", IncludeIDs: value})

			if err == nil || err.GetType() != errors.BadInput || !strings.Contains(err.Error(), "include_ids") {
				t.Errorf("GitHub(include_ids=%q) error = %v, want BadInput naming include_ids", value, err)
			}
			if len(repos.calls) != 0 {
				t.Errorf("repository calls = %v, want none before the input is valid", repos.calls)
			}
		})
	}
}

func TestGitHubIDRepositoryErrorsAreReturnedUnchanged(t *testing.T) {
	for _, method := range []string{"ContributorIDsByGroup", "PullRequestIDsWithCommits", "PullRequestIDsReviewed"} {
		t.Run(method, func(t *testing.T) {
			ids := &fakeIDs{failOn: method}

			got, err := newServiceWithIDs(t, idsRepos(), ids).GitHub("abc@arbisoft.com", utils.Period{TimeFrame: "1w", IncludeIDs: "true"})

			if err != errRepo || got != nil {
				t.Errorf("GitHub() = (%v, %v), want (nil, %v)", got, err, errRepo)
			}
		})
	}
}

func TestGitHubIncludeIDsWithoutAnIDReaderIsAServerError(t *testing.T) {
	repos := idsRepos()

	_, err := newService(t, repos).GitHub("abc@arbisoft.com", utils.Period{TimeFrame: "1w", IncludeIDs: "true"})

	if err == nil || err.GetType() != errors.Default {
		t.Errorf("GitHub() error = %v, want a server error", err)
	}
	if len(repos.calls) != 0 {
		t.Errorf("repository calls = %v, want none", repos.calls)
	}
}

func TestIncludeIDsDoesNotAffectTheOtherFields(t *testing.T) {
	period := utils.Period{TimeFrame: "30d"}
	plain, err := newServiceWithIDs(t, idsRepos(), &fakeIDs{}).GitHub("abc@arbisoft.com", period)
	if err != nil {
		t.Fatalf("GitHub() error = %v", err)
	}
	period.IncludeIDs = "true"
	withIDs, err := newServiceWithIDs(t, idsRepos(), &fakeIDs{}).GitHub("abc@arbisoft.com", period)
	if err != nil {
		t.Fatalf("GitHub(include_ids) error = %v", err)
	}

	withIDs.PullRequestsWithCommitsIDs, withIDs.PullRequestsReviewedIDs = nil, nil
	for i := range withIDs.ByRepo {
		withIDs.ByRepo[i].ContributorIDs = nil
	}
	for i := range withIDs.ByTeam {
		withIDs.ByTeam[i].ContributorIDs = nil
	}
	if !reflect.DeepEqual(plain, withIDs) {
		t.Errorf("stats differ apart from the ids:\n plain   %+v\n withIDs %+v", plain, withIDs)
	}
}
