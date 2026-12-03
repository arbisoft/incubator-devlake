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

// Package scorecard works out each team's level once a day from the data DevLake receives, and keeps one
// team_levels row per project. A team and a DevLake project are the same thing.
package scorecard

import (
	"strings"
	"time"
)

// Category is one kind of data a team must receive to reach Level 1. The values are stored and sent to the UI.
type Category string

// The five categories of Level 1.
const (
	CategorySonar  Category = "sonar"  // code quality: a SonarQube analysis
	CategoryPM     Category = "pm"     // project management: an issue created or updated
	CategoryVCS    Category = "vcs"    // version control: a pull request or a commit
	CategoryAI     Category = "ai"     // AI usage linked to the project
	CategoryDevOps Category = "devops" // a pipeline or deployment finished
)

// Categories lists every category in display order.
var Categories = []Category{CategorySonar, CategoryPM, CategoryVCS, CategoryAI, CategoryDevOps}

// Levels. Level 2 and above are defined later; the level is stored as an int so they need no migration.
const (
	LevelZero = 0
	LevelOne  = 1
)

const (
	// LiveWindow is how recent a category's newest data must be for the category to be live.
	LiveWindow = 15 * 24 * time.Hour
	// DemoteAfter is how old a category's newest data must be, in strictly more than, to demote a team: the
	// live window plus 3 days of grace.
	DemoteAfter = 18 * 24 * time.Hour
)

// State is how fresh one category is.
type State string

// The states of a category.
const (
	// StateLive means the newest data is within LiveWindow.
	StateLive State = "live"
	// StateAtRisk means the newest data is older than LiveWindow but not older than DemoteAfter. A team keeps
	// its level in this state.
	StateAtRisk State = "atRisk"
	// StateStale means there is no data at all, or the newest data is older than DemoteAfter.
	StateStale State = "stale"
)

// LastSeen is the newest data date of each category. A category with no entry has never had data.
type LastSeen map[Category]time.Time

// State classifies one category of s at now. A category with no entry has never had data, which is stale.
func (s LastSeen) State(category Category, now time.Time) State {
	seen, ok := s[category]
	if !ok {
		return StateStale
	}
	age := now.Sub(seen)
	switch {
	case age <= LiveWindow:
		return StateLive
	case age <= DemoteAfter:
		return StateAtRisk
	default:
		return StateStale
	}
}

// Evaluation is the outcome of the level rules for one team.
type Evaluation struct {
	Level int
	// Missing lists the categories that are not live, in display order. At risk categories are included.
	Missing []Category
}

// Evaluate applies the Level 1 rules. previous is the level the team holds now, or LevelZero for a new team.
//
//   - Promotion: all five categories live gives Level 1 straight away.
//   - Demotion: a team at Level 1 or above drops to Level 0 only when a category is stale, which means it was
//     last seen more than DemoteAfter ago or never. An at risk category changes nothing.
//   - Otherwise the team keeps previous.
//
// Failed syncs are not an input: only the data decides the level.
func Evaluate(previous int, seen LastSeen, now time.Time) Evaluation {
	var missing []Category
	anyStale := false
	for _, category := range Categories {
		state := seen.State(category, now)
		if state != StateLive {
			missing = append(missing, category)
		}
		if state == StateStale {
			anyStale = true
		}
	}
	level := previous
	switch {
	case len(missing) == 0:
		level = higher(previous, LevelOne)
	case anyStale && previous >= LevelOne:
		level = LevelZero
	}
	return Evaluation{Level: level, Missing: missing}
}

func higher(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// JoinCategories formats categories as the comma-separated team_levels.missing_categories value.
func JoinCategories(categories []Category) string {
	keys := make([]string, 0, len(categories))
	for _, c := range categories {
		keys = append(keys, string(c))
	}
	return strings.Join(keys, ",")
}

// SplitCategories parses a team_levels.missing_categories value. It never returns nil.
func SplitCategories(value string) []Category {
	categories := []Category{}
	for _, key := range strings.Split(value, ",") {
		if key = strings.TrimSpace(key); key != "" {
			categories = append(categories, Category(key))
		}
	}
	return categories
}
