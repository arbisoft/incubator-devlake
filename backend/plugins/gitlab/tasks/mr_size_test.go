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

package tasks

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/plugins/gitlab/models"
	"github.com/stretchr/testify/require"
)

func TestComputeMrSize(t *testing.T) {
	stat := func(path string, a, d int) models.GitlabMrFileStat {
		return models.GitlabMrFileStat{Path: path, Additions: a, Deletions: d}
	}
	tests := []struct {
		name          string
		stats         []models.GitlabMrFileStat
		stored        []models.GitlabMrDiffFile
		wantAdditions *int
		wantDeletions *int
	}{
		{
			name: "no stats",
		},
		{
			name:          "plain sum without rename candidate",
			stats:         []models.GitlabMrFileStat{stat("a.js", 10, 2), stat("b.js", 3, 4)},
			wantAdditions: intPtr(13),
			wantDeletions: intPtr(6),
		},
		{
			name:          "collapsed lockfile that is not renamed",
			stats:         []models.GitlabMrFileStat{stat("yarn.lock", 1000, 900), stat("a.js", 5, 2)},
			wantAdditions: intPtr(1005),
			wantDeletions: intPtr(902),
		},
		{
			name:  "rename",
			stats: []models.GitlabMrFileStat{stat("old.js", 0, 48), stat("new.js", 48, 0), stat("b.js", 3, 1)},
			stored: []models.GitlabMrDiffFile{
				{OldPath: "old.js", NewPath: "new.js", RenamedFile: true, Additions: 18, Deletions: 18},
				{OldPath: "b.js", NewPath: "b.js", Additions: 3, Deletions: 1},
			},
			wantAdditions: intPtr(21),
			wantDeletions: intPtr(19),
		},
		{
			name:  "candidate without stored files",
			stats: []models.GitlabMrFileStat{stat("old.js", 0, 48), stat("new.js", 48, 0)},
		},
		{
			name:  "renamed and collapsed with no counted lines",
			stats: []models.GitlabMrFileStat{stat("old.js", 0, 48), stat("new.js", 48, 0)},
			stored: []models.GitlabMrDiffFile{
				{OldPath: "old.js", NewPath: "new.js", RenamedFile: true, Collapsed: true},
			},
		},
		{
			name:  "file that was not stored is included",
			stats: []models.GitlabMrFileStat{stat("old.js", 0, 48), stat("new.js", 48, 0), stat("big.sql", 500, 0)},
			stored: []models.GitlabMrDiffFile{
				{OldPath: "old.js", NewPath: "new.js", RenamedFile: true, Additions: 18, Deletions: 18},
			},
			wantAdditions: intPtr(518),
			wantDeletions: intPtr(18),
		},
		{
			name:  "stored file without a stat uses its counted lines",
			stats: []models.GitlabMrFileStat{stat("old.js", 0, 48), stat("new.js", 48, 0)},
			stored: []models.GitlabMrDiffFile{
				{OldPath: "old.js", NewPath: "new.js", RenamedFile: true, Additions: 18, Deletions: 18},
				{OldPath: "c.js", NewPath: "c.js", Additions: 7, Deletions: 2},
			},
			wantAdditions: intPtr(25),
			wantDeletions: intPtr(20),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			additions, deletions := computeMrSize(tt.stats, tt.stored)
			require.Equal(t, tt.wantAdditions, additions)
			require.Equal(t, tt.wantDeletions, deletions)
		})
	}
}

func intPtr(v int) *int { return &v }

func TestMrFileRowId(t *testing.T) {
	require.Equal(t, mrFileRowId(1, 10, "src/a.js"), mrFileRowId(1, 10, "src/a.js"))
	require.NotEqual(t, mrFileRowId(1, 10, "src/a.js"), mrFileRowId(1, 10, "src/b.js"))
	require.NotEqual(t, mrFileRowId(1, 10, "src/a.js"), mrFileRowId(1, 11, "src/a.js"))
	require.NotEqual(t, mrFileRowId(1, 10, "src/a.js"), mrFileRowId(2, 10, "src/a.js"))
}

func TestBuildMrDiffStatsQuery(t *testing.T) {
	query := buildMrDiffStatsQuery(`group/pro"ject`, []interface{}{&GitlabInput{Iid: 3}, &GitlabInput{Iid: 4}})
	require.Contains(t, query, `fullPath: "group/pro\"ject"`)
	require.Contains(t, query, `iids: ["3", "4"]`)
}

type noopLogger struct{ log.Logger }

func (noopLogger) Warn(error, string, ...interface{}) {}

func TestParseMrDiffStatsResponseNonJson(t *testing.T) {
	res := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("<html>proxy</html>"))}
	nodes, err := parseMrDiffStatsResponse(res, noopLogger{})
	require.NoError(t, err)
	require.Empty(t, nodes)
}

func TestCountDiffLines(t *testing.T) {
	tests := []struct {
		name      string
		diff      string
		additions int
		deletions int
	}{
		{"plain", "@@ -1,2 +1,2 @@\n-old\n+new\n context\n", 1, 1},
		{"sql comment and front matter", "@@ -1,3 +1,1 @@\n--- a sql comment\n----\n keep\n", 0, 2},
		{"increment", "@@ -1 +1 @@\n+++i;\n", 1, 0},
		{"no newline marker", "@@ -1 +1 @@\n-a\n+b\n\\ No newline at end of file\n", 1, 1},
		{"empty", "", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			additions, deletions := countDiffLines(tt.diff)
			require.Equal(t, tt.additions, additions)
			require.Equal(t, tt.deletions, deletions)
		})
	}
}
