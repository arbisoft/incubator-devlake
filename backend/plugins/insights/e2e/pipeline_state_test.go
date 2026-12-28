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

package e2e

import (
	"context"
	"testing"
	"time"

	coremodels "github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

func (w *world) seedPipelines(project string, blueprintID uint64, rows ...pipelineSeed) {
	require.NoError(w.t, w.tester.Dal.Exec(
		"INSERT INTO _devlake_blueprints (id, name, project_name, mode, created_at, updated_at) VALUES (?, ?, ?, 'NORMAL', NOW(), NOW())",
		blueprintID, project+"-blueprint", project))
	for _, row := range rows {
		require.NoError(w.t, w.tester.Dal.Exec(
			"INSERT INTO _devlake_pipelines (name, blueprint_id, status, finished_at, created_at, updated_at) VALUES ('p', ?, ?, ?, NOW(), NOW())",
			blueprintID, row.status, row.finishedAt))
	}
}

// createPipelineTables makes the two pipeline tables and empties them.
func (w *world) createPipelineTables() {
	for _, ddl := range []string{
		"CREATE TABLE IF NOT EXISTS _devlake_blueprints (id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, name VARCHAR(255), project_name VARCHAR(255), mode VARCHAR(20), created_at DATETIME(3), updated_at DATETIME(3))",
		"CREATE TABLE IF NOT EXISTS _devlake_pipelines (id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY, name VARCHAR(255), blueprint_id BIGINT UNSIGNED, status VARCHAR(255), finished_at DATETIME(3), created_at DATETIME(3), updated_at DATETIME(3))",
	} {
		require.NoError(w.t, w.tester.Dal.Exec(ddl))
	}
	require.NoError(w.t, w.tester.Dal.Exec("DELETE FROM _devlake_pipelines"))
	require.NoError(w.t, w.tester.Dal.Exec("DELETE FROM _devlake_blueprints"))
}

type pipelineSeed struct {
	status     string
	finishedAt *time.Time
}

func TestPipelineState(t *testing.T) {
	w := newWorld(t)
	w.tester.FlushTabler(&crossdomain.ProjectMapping{})
	w.createPipelineTables()
	at := func(h int) *time.Time { v := time.Date(2026, 12, 9, h, 0, 0, 0, time.UTC); return &v }

	w.seedPipelines("alpha", 1,
		pipelineSeed{coremodels.TASK_COMPLETED, at(8)},
		pipelineSeed{coremodels.TASK_FAILED, at(10)},
		pipelineSeed{coremodels.TASK_CANCELLED, at(9)},
		pipelineSeed{coremodels.TASK_RUNNING, at(12)}, // a running rerun keeps its old finish time
		pipelineSeed{coremodels.TASK_RERUN, nil},
		pipelineSeed{coremodels.TASK_CREATED, nil},
	)
	w.seedPipelines("beta", 2,
		pipelineSeed{coremodels.TASK_COMPLETED, at(20)},
		pipelineSeed{coremodels.TASK_RUNNING, nil},
	)
	w.seedPipelines("gamma", 3, pipelineSeed{coremodels.TASK_CREATED, nil})
	w.seedPipelines("delta", 4)

	reader := service.NewPipelineStateReader(w.reader())
	cases := []struct {
		project    string
		running    bool
		finishedAt *time.Time
		lastStatus string
	}{
		{"alpha", true, at(10), coremodels.TASK_FAILED},
		{"beta", true, at(20), coremodels.TASK_COMPLETED},
		{"gamma", false, nil, ""},
		{"delta", false, nil, ""},
		{"unknown", false, nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.project, func(t *testing.T) {
			got, err := reader.Get(context.Background(), tc.project)
			require.NoError(t, err)
			require.Equal(t, tc.running, got.Running)
			require.Equal(t, tc.lastStatus, got.LastStatus)
			if tc.finishedAt == nil {
				require.Nil(t, got.LastFinishedAt)
				return
			}
			require.NotNil(t, got.LastFinishedAt)
			require.True(t, tc.finishedAt.Equal(*got.LastFinishedAt), "%v vs %v", tc.finishedAt, got.LastFinishedAt)
		})
	}
}

// seedSharedScope resets the pipeline tables and maps one repo to both alpha and beta.
func (w *world) seedSharedScope() {
	w.tester.FlushTabler(&crossdomain.ProjectMapping{})
	w.createPipelineTables()
	for _, project := range []string{"alpha", "beta"} {
		require.NoError(w.t, w.tester.Dal.Create(&crossdomain.ProjectMapping{ProjectName: project, Table: "repos", RowId: "repo-1"}))
	}
}

func TestPipelineStateSeesAPipelineOfAProjectSharingAScope(t *testing.T) {
	w := newWorld(t)
	w.seedSharedScope()
	w.seedPipelines("alpha", 1)
	w.seedPipelines("beta", 2, pipelineSeed{coremodels.TASK_RUNNING, nil})
	w.seedPipelines("gamma", 3)

	reader := service.NewPipelineStateReader(w.reader())
	for project, running := range map[string]bool{"alpha": true, "beta": true, "gamma": false} {
		got, err := reader.Get(context.Background(), project)
		require.NoError(t, err)
		require.Equal(t, running, got.Running, project)
	}
}

func TestPipelineStateDataFinishedAtCoversAProjectSharingAScope(t *testing.T) {
	w := newWorld(t)
	w.seedSharedScope()
	at := func(h int) *time.Time { v := time.Date(2026, 12, 9, h, 0, 0, 0, time.UTC); return &v }
	w.seedPipelines("alpha", 1, pipelineSeed{coremodels.TASK_COMPLETED, at(8)})
	w.seedPipelines("beta", 2, pipelineSeed{coremodels.TASK_COMPLETED, at(12)})
	w.seedPipelines("gamma", 3, pipelineSeed{coremodels.TASK_COMPLETED, at(9)})

	reader := service.NewPipelineStateReader(w.reader())
	for project, want := range map[string]struct{ last, data *time.Time }{"alpha": {at(8), at(12)}, "gamma": {at(9), at(9)}} {
		got, err := reader.Get(context.Background(), project)
		require.NoError(t, err)
		require.NotNil(t, got.LastFinishedAt, project)
		require.True(t, want.last.Equal(*got.LastFinishedAt), "%s last: %v vs %v", project, want.last, got.LastFinishedAt)
		require.NotNil(t, got.DataFinishedAt, project)
		require.True(t, want.data.Equal(*got.DataFinishedAt), "%s data: %v vs %v", project, want.data, got.DataFinishedAt)
	}
}

func TestPipelineStateIgnoresAQueuedRerun(t *testing.T) {
	w := newWorld(t)
	w.seedSharedScope()
	w.seedPipelines("alpha", 1, pipelineSeed{coremodels.TASK_RERUN, nil})

	got, err := service.NewPipelineStateReader(w.reader()).Get(context.Background(), "alpha")
	require.NoError(t, err)
	require.False(t, got.Running)
}
