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
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/impls/logruslog"
)

// fakeAll answers All by the type of dst, and records the FROM clause of each call.
type fakeAll struct {
	answer func(dst interface{}, from string) errors.Error
	froms  []string
}

func (f *fakeAll) All(dst interface{}, clauses ...dal.Clause) errors.Error {
	from := ""
	for _, c := range clauses {
		if c.Type != dal.FromClause {
			continue
		}
		switch data := c.Data.(type) {
		case string:
			from = data
		}
	}
	f.froms = append(f.froms, from)
	return f.answer(dst, from)
}

// december is a morning of the given day of December 2026.
func december(d int) time.Time { return time.Date(2026, time.December, d, 8, 0, 0, 0, time.UTC) }

func connectionName(names map[failedTask]string) func(failedTask) string {
	return func(t failedTask) string { return names[t] }
}

func TestFailingSyncs(t *testing.T) {
	sonar := failedTask{Plugin: "sonarqube", ConnectionID: 1}
	jira := failedTask{Plugin: "jira", ConnectionID: 2}
	names := connectionName(map[failedTask]string{sonar: "Arbisoft Sonar", jira: "Jira Cloud"})
	runs := []pipelineRun{ // newest first
		{ID: 5, At: december(20)}, {ID: 4, At: december(19)}, {ID: 3, At: december(18)}, {ID: 2, At: december(17)}, {ID: 1, At: december(16)},
	}
	cases := []struct {
		name     string
		runs     []pipelineRun
		failures map[uint64][]failedTask
		want     string
	}{
		{"no runs", nil, nil, ""},
		{"newest run healthy", runs, map[uint64][]failedTask{4: {sonar}}, ""},
		{"first failure today", runs, map[uint64][]failedTask{5: {sonar}}, `SonarQube (connection "Arbisoft Sonar") failing since 2026-12-20`},
		{
			"failing since the earliest run of an unbroken streak", runs,
			map[uint64][]failedTask{5: {sonar}, 4: {sonar}, 3: {sonar}, 1: {sonar}},
			`SonarQube (connection "Arbisoft Sonar") failing since 2026-12-18`,
		},
		{
			"each failing sync has its own start, sorted", runs,
			map[uint64][]failedTask{5: {sonar, jira}, 4: {jira}, 3: {jira}, 2: {sonar}},
			`Jira (connection "Jira Cloud") failing since 2026-12-18; SonarQube (connection "Arbisoft Sonar") failing since 2026-12-20`,
		},
		{"a repeated failed task is listed once", runs, map[uint64][]failedTask{5: {sonar, sonar}}, `SonarQube (connection "Arbisoft Sonar") failing since 2026-12-20`},
		{"unknown connection shows its id", runs, map[uint64][]failedTask{5: {{Plugin: "github", ConnectionID: 9}}}, `GitHub (connection #9) failing since 2026-12-20`},
		{"no connection and an unlabelled plugin", runs, map[uint64][]failedTask{5: {{Plugin: "dora"}}}, `dora failing since 2026-12-20`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, failingSyncs(tc.runs, tc.failures, names))
		})
	}
}

func TestConnectionIDOf(t *testing.T) {
	cases := []struct {
		name    string
		options map[string]interface{}
		want    uint64
	}{
		{"json number", map[string]interface{}{"connectionId": float64(3)}, 3},
		{"uint64", map[string]interface{}{"connectionId": uint64(4)}, 4},
		{"int", map[string]interface{}{"connectionId": 5}, 5},
		{"int64", map[string]interface{}{"connectionId": int64(6)}, 6},
		{"negative", map[string]interface{}{"connectionId": -1}, 0},
		{"a string is not a connection id", map[string]interface{}{"connectionId": "7"}, 0},
		{"missing", map[string]interface{}{}, 0},
		{"nil options", nil, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, connectionIDOf(tc.options))
		})
	}
}

func TestNewSyncReaderRejectsNil(t *testing.T) {
	tables := func(string) (string, bool) { return "", false }
	_, err := NewSyncReader(nil, tables, logruslog.Global)
	assert.NotNil(t, err)
	_, err = NewSyncReader(&fakeAll{}, nil, logruslog.Global)
	assert.NotNil(t, err)
	_, err = NewSyncReader(&fakeAll{}, tables, nil)
	assert.NotNil(t, err)
}

func TestSyncReaderFailingSyncs(t *testing.T) {
	now := december(20)
	finished := now.Add(-time.Hour)
	tables := func(name string) (string, bool) {
		if name == "sonarqube" {
			return "_tool_sonarqube_connections", true
		}
		return "", false
	}
	answer := func(dst interface{}, from string) errors.Error {
		switch rows := dst.(type) {
		case *[]blueprintRow:
			*rows = []blueprintRow{{ID: 10, ProjectName: "alpha"}, {ID: 11, ProjectName: "beta"}}
		case *[]pipelineRow: // newest first
			*rows = []pipelineRow{
				{ID: 3, BlueprintID: 10, BeganAt: timePtr(december(20)), FinishedAt: &finished},
				{ID: 2, BlueprintID: 11, FinishedAt: timePtr(december(19))},
				{ID: 1, BlueprintID: 10, BeganAt: timePtr(december(19)), FinishedAt: &finished},
			}
		case *[]models.Task:
			*rows = []models.Task{
				{PipelineId: 3, Plugin: "sonarqube", Options: map[string]interface{}{"connectionId": float64(1)}},
				{PipelineId: 1, Plugin: "sonarqube", Options: map[string]interface{}{"connectionId": float64(1)}},
			}
		case *[]struct{ Name string }:
			*rows = []struct{ Name string }{{Name: "Arbisoft Sonar"}}
		}
		return nil
	}
	reader, err := NewSyncReader(&fakeAll{answer: answer}, tables, logruslog.Global)
	require.Nil(t, err)

	got, err := reader.FailingSyncs(now)

	require.Nil(t, err)
	assert.Equal(t, map[string]string{"alpha": `SonarQube (connection "Arbisoft Sonar") failing since 2026-12-19`}, got,
		"beta's newest run is healthy, so it is left out")
}

func TestSyncReaderKeepsGoingWhenAConnectionNameIsUnreadable(t *testing.T) {
	now := december(20)
	answer := func(dst interface{}, from string) errors.Error {
		switch rows := dst.(type) {
		case *[]blueprintRow:
			*rows = []blueprintRow{{ID: 10, ProjectName: "alpha"}}
		case *[]pipelineRow:
			*rows = []pipelineRow{{ID: 3, BlueprintID: 10, BeganAt: timePtr(december(20)), FinishedAt: timePtr(now)}}
		case *[]models.Task:
			*rows = []models.Task{{PipelineId: 3, Plugin: "jira", Options: map[string]interface{}{"connectionId": float64(2)}}}
		case *[]struct{ Name string }:
			return errors.Default.New("unknown column")
		}
		return nil
	}
	tables := func(string) (string, bool) { return "_tool_jira_connections", true }
	reader, err := NewSyncReader(&fakeAll{answer: answer}, tables, logruslog.Global)
	require.Nil(t, err)

	got, err := reader.FailingSyncs(now)

	require.Nil(t, err)
	assert.Equal(t, map[string]string{"alpha": "Jira (connection #2) failing since 2026-12-20"}, got)
}

func TestSyncReaderWithoutBlueprintsOrPipelines(t *testing.T) {
	cases := []struct {
		name   string
		answer func(dst interface{}, from string) errors.Error
	}{
		{"no blueprints", func(dst interface{}, from string) errors.Error { return nil }},
		{"no recent pipelines", func(dst interface{}, from string) errors.Error {
			if rows, ok := dst.(*[]blueprintRow); ok {
				*rows = []blueprintRow{{ID: 10, ProjectName: "alpha"}}
			}
			return nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader, err := NewSyncReader(&fakeAll{answer: tc.answer}, func(string) (string, bool) { return "", false }, logruslog.Global)
			require.Nil(t, err)

			got, err := reader.FailingSyncs(december(20))

			require.Nil(t, err)
			assert.Empty(t, got)
		})
	}
}

func TestSyncReaderReturnsReadErrors(t *testing.T) {
	failing := func(dst interface{}, from string) errors.Error { return errors.Default.New("db down") }
	reader, err := NewSyncReader(&fakeAll{answer: failing}, func(string) (string, bool) { return "", false }, logruslog.Global)
	require.Nil(t, err)

	_, err = reader.FailingSyncs(december(20))

	assert.NotNil(t, err)
	assert.False(t, strings.Contains(err.Error(), "SELECT"), "no SQL in the error")
}
