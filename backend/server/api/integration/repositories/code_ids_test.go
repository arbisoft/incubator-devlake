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
	"strings"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/apache/incubator-devlake/core/errors"
	dalmocks "github.com/apache/incubator-devlake/mocks/core/dal"
)

// upperHasher is a fake hasher whose ids are easy to read and to order.
type upperHasher struct{}

func (upperHasher) Hash(value string) string { return "id-" + strings.ToUpper(value) }

// dbReturning returns a mock db whose All fills the destination with rows, whatever the clauses.
func dbReturning(t *testing.T, rows []groupIDRow) *dalmocks.Dal {
	t.Helper()
	db := dalmocks.NewDal(t)
	for clauses := 1; clauses <= 6; clauses++ {
		args := make([]interface{}, clauses+1)
		for i := range args {
			args[i] = mock.Anything
		}
		db.On("All", args...).Run(func(call mock.Arguments) {
			*(call.Get(0).(*[]groupIDRow)) = rows
		}).Return(nil).Maybe()
	}
	return db
}

func hashingCodeRepo(t *testing.T, db rowsReader) *Code {
	t.Helper()
	r, err := NewCode(db, SourceGitHub, WithIDHasher(upperHasher{}))
	if err != nil {
		t.Fatalf("NewCode() error = %v", err)
	}
	return r
}

func TestContributorIDsByGroupHashesSortsAndGroupsTheRows(t *testing.T) {
	db := dbReturning(t, []groupIDRow{
		{Name: "org/b", RawID: "z@x.test"},
		{Name: "org/a", RawID: "b@x.test"},
		{Name: "org/a", RawID: "a@x.test"},
		{Name: "org/a", RawID: "b@x.test"}, // a repeat the database should not send; the ids stay unique anyway
	})

	got, err := hashingCodeRepo(t, db).ContributorIDsByGroup(repoFrom, repoTo, GroupByRepo)

	if err != nil {
		t.Fatalf("ContributorIDsByGroup() error = %v", err)
	}
	want := map[string][]string{
		"org/a": {"id-A@X.TEST", "id-B@X.TEST"},
		"org/b": {"id-Z@X.TEST"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ContributorIDsByGroup() = %v, want %v", got, want)
	}
}

func TestPullRequestIDsAreSortedUniqueAndNeverNil(t *testing.T) {
	const email = "abc@arbisoft.com"
	tests := []struct {
		name string
		rows []groupIDRow
		want []string
	}{
		{"none", nil, []string{}},
		{"sorted and unique", []groupIDRow{{RawID: "https://x/pull/2"}, {RawID: "https://x/pull/1"}, {RawID: "https://x/pull/2"}},
			[]string{"id-HTTPS://X/PULL/1", "id-HTTPS://X/PULL/2"}},
		{"a pull request with no url is identified by its id", []groupIDRow{{RawID: "github:PullRequest:1:7"}}, []string{"id-GITHUB:PULLREQUEST:1:7"}},
	}
	reads := map[string]func(r *Code) ([]string, errors.Error){
		"PullRequestIDsWithCommits": func(r *Code) ([]string, errors.Error) { return r.PullRequestIDsWithCommits(email, repoFrom, repoTo) },
		"PullRequestIDsReviewed":    func(r *Code) ([]string, errors.Error) { return r.PullRequestIDsReviewed(email, repoFrom, repoTo) },
	}
	for method, read := range reads {
		for _, tc := range tests {
			t.Run(method+"/"+tc.name, func(t *testing.T) {
				got, err := read(hashingCodeRepo(t, dbReturning(t, tc.rows)))

				if err != nil {
					t.Fatalf("%s() error = %v", method, err)
				}
				if got == nil || !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s() = %#v, want %#v", method, got, tc.want)
				}
				if !sort.StringsAreSorted(got) {
					t.Errorf("%s() = %v, want sorted ids", method, got)
				}
			})
		}
	}
}

func TestIDMethodsNeedAnIDHasher(t *testing.T) {
	const email = "abc@arbisoft.com"
	db := dalmocks.NewDal(t) // no expectations: no query may run
	r := codeRepo(t, db, SourceGitHub)
	calls := map[string]func() errors.Error{
		"ContributorIDsByGroup":     func() errors.Error { _, err := r.ContributorIDsByGroup(repoFrom, repoTo, GroupByRepo); return err },
		"PullRequestIDsWithCommits": func() errors.Error { _, err := r.PullRequestIDsWithCommits(email, repoFrom, repoTo); return err },
		"PullRequestIDsReviewed":    func() errors.Error { _, err := r.PullRequestIDsReviewed(email, repoFrom, repoTo); return err },
	}
	for name, run := range calls {
		t.Run(name, func(t *testing.T) {
			if err := run(); err == nil || !strings.Contains(err.Error(), "id hasher") {
				t.Errorf("%s() error = %v, want an error about the id hasher", name, err)
			}
		})
	}
}

func TestContributorIDsByGroupRejectsAnUnknownGroup(t *testing.T) {
	db := dalmocks.NewDal(t) // no expectations: any query fails the test

	if _, err := hashingCodeRepo(t, db).ContributorIDsByGroup(repoFrom, repoTo, Group(99)); err == nil {
		t.Error("ContributorIDsByGroup(99) = nil error, want error")
	}
}

func TestIDMethodsSayWhatWasReadWhenTheQueryFails(t *testing.T) {
	const email = "abc@arbisoft.com"
	tests := []struct {
		name    string
		run     func(r *Code) errors.Error
		wantMsg string
	}{
		{"ContributorIDsByGroup", func(r *Code) errors.Error {
			_, err := r.ContributorIDsByGroup(repoFrom, repoTo, GroupByTeam)
			return err
		}, "read github contributors by group"},
		{"PullRequestIDsWithCommits", func(r *Code) errors.Error {
			_, err := r.PullRequestIDsWithCommits(email, repoFrom, repoTo)
			return err
		}, "read github ids of the pull requests with the engineer's commits"},
		{"PullRequestIDsReviewed", func(r *Code) errors.Error {
			_, err := r.PullRequestIDsReviewed(email, repoFrom, repoTo)
			return err
		}, "read github ids of the reviewed pull requests"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := dalmocks.NewDal(t)
			anyAll(db, errors.Default.New("connection refused"))

			err := tc.run(hashingCodeRepo(t, db))

			if err == nil || !strings.Contains(err.Error(), tc.wantMsg) || !strings.Contains(err.Error(), "connection refused") {
				t.Errorf("error = %v, want %q wrapping the cause", err, tc.wantMsg)
			}
		})
	}
}
