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

package scorecard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

var testNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func daysAgo(days float64) time.Time {
	return testNow.Add(-time.Duration(days * float64(24*time.Hour)))
}

// allSeen has every category last seen at the same age.
func allSeen(days float64) LastSeen {
	seen := LastSeen{}
	for _, c := range Categories {
		seen[c] = daysAgo(days)
	}
	return seen
}

// withSeen returns a copy of seen with one category set to an age in days, or removed when days is negative.
func withSeen(seen LastSeen, category Category, days float64) LastSeen {
	out := LastSeen{}
	for c, t := range seen {
		out[c] = t
	}
	if days < 0 {
		delete(out, category)
	} else {
		out[category] = daysAgo(days)
	}
	return out
}

func TestLastSeenState(t *testing.T) {
	cases := []struct {
		name string
		seen LastSeen
		want State
	}{
		{"seen now", LastSeen{CategoryAI: testNow}, StateLive},
		{"seen 14 days ago", LastSeen{CategoryAI: daysAgo(14)}, StateLive},
		{"seen exactly 15 days ago", LastSeen{CategoryAI: daysAgo(15)}, StateLive},
		{"seen just over 15 days ago", LastSeen{CategoryAI: daysAgo(15).Add(-time.Second)}, StateAtRisk},
		{"seen 17 days ago", LastSeen{CategoryAI: daysAgo(17)}, StateAtRisk},
		{"seen exactly 18 days ago", LastSeen{CategoryAI: daysAgo(18)}, StateAtRisk},
		{"seen just over 18 days ago", LastSeen{CategoryAI: daysAgo(18).Add(-time.Second)}, StateStale},
		{"seen 60 days ago", LastSeen{CategoryAI: daysAgo(60)}, StateStale},
		{"never seen", LastSeen{}, StateStale},
		{"nil map", nil, StateStale},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.seen.State(CategoryAI, testNow))
		})
	}
}

func TestEvaluate(t *testing.T) {
	cases := []struct {
		name        string
		previous    int
		seen        LastSeen
		wantLevel   int
		wantMissing []Category
	}{
		{"everything live is promoted at once", LevelZero, allSeen(1), LevelOne, nil},
		{"everything live on the 15 day edge is promoted", LevelZero, allSeen(15), LevelOne, nil},
		{"a new team with one category never seen stays at 0", LevelZero, withSeen(allSeen(1), CategorySonar, -1), LevelZero, []Category{CategorySonar}},
		{"a team at 0 with a category 16 days old is not promoted", LevelZero, withSeen(allSeen(1), CategoryAI, 16), LevelZero, []Category{CategoryAI}},
		{"promotion returns after a stale category gets data again", LevelZero, allSeen(0), LevelOne, nil},
		{"level 1 keeps its level while a category is at risk", LevelOne, withSeen(allSeen(1), CategoryPM, 16), LevelOne, []Category{CategoryPM}},
		{"level 1 keeps its level at exactly 18 days", LevelOne, withSeen(allSeen(1), CategoryVCS, 18), LevelOne, []Category{CategoryVCS}},
		{"level 1 is demoted once a category passes 18 days", LevelOne, withSeen(allSeen(1), CategoryDevOps, 19), LevelZero, []Category{CategoryDevOps}},
		{"a never seen category counts as stale and demotes", LevelOne, withSeen(allSeen(1), CategorySonar, -1), LevelZero, []Category{CategorySonar}},
		{"every category missing", LevelOne, LastSeen{}, LevelZero, Categories},
		{"two categories missing keep display order", LevelZero, withSeen(withSeen(allSeen(1), CategoryAI, 40), CategorySonar, 20), LevelZero, []Category{CategorySonar, CategoryAI}},
		{"a later level is kept while nothing is stale", 2, withSeen(allSeen(1), CategoryAI, 17), 2, []Category{CategoryAI}},
		{"a later level drops to 0 when a category is stale", 2, withSeen(allSeen(1), CategoryAI, 30), LevelZero, []Category{CategoryAI}},
		{"a later level stays when everything is live", 2, allSeen(3), 2, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Evaluate(tc.previous, tc.seen, testNow)

			assert.Equal(t, tc.wantLevel, got.Level, "level")
			assert.Equal(t, tc.wantMissing, got.Missing, "missing")
		})
	}
}

func TestEvaluateDemotesOnlyAfterThreeDaysInARow(t *testing.T) {
	// The category went stale 15 days ago. It is demoted on day 18, not before.
	last := daysAgo(15)
	for day := 0; day <= 5; day++ {
		now := testNow.Add(time.Duration(day) * 24 * time.Hour)
		seen := withSeen(allSeen(0), CategoryAI, -1)
		seen[CategoryAI] = last
		seen[CategorySonar], seen[CategoryPM], seen[CategoryVCS], seen[CategoryDevOps] = now, now, now, now

		got := Evaluate(LevelOne, seen, now)

		wantLevel := LevelOne
		if day > 3 {
			wantLevel = LevelZero
		}
		assert.Equal(t, wantLevel, got.Level, "day %d after the category passed 15 days", day)
	}
}

func TestEvaluateIgnoresSyncFailures(t *testing.T) {
	// Evaluate takes no sync input at all: a team with fresh data keeps its level however its syncs fare.
	got := Evaluate(LevelOne, allSeen(2), testNow)

	assert.Equal(t, LevelOne, got.Level)
	assert.Empty(t, got.Missing)
}

func TestJoinAndSplitCategories(t *testing.T) {
	assert.Equal(t, "sonar,ai", JoinCategories([]Category{CategorySonar, CategoryAI}))
	assert.Equal(t, "", JoinCategories(nil))
	assert.Equal(t, []Category{CategorySonar, CategoryAI}, SplitCategories("sonar, ai"))
	assert.Equal(t, []Category{}, SplitCategories(""))
}
