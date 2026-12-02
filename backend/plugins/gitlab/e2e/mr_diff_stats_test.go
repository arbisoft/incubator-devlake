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
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/helpers/e2ehelper"
	"github.com/apache/incubator-devlake/plugins/gitlab/impl"
	"github.com/apache/incubator-devlake/plugins/gitlab/models"
	"github.com/apache/incubator-devlake/plugins/gitlab/tasks"
)

func TestGitlabMrDiffStatsDataFlow(t *testing.T) {
	var gitlab impl.Gitlab
	dataflowTester := e2ehelper.NewDataFlowTester(t, "gitlab", gitlab)

	taskData := &tasks.GitlabTaskData{
		Options: &tasks.GitlabOptions{
			ConnectionId: 1,
			ProjectId:    12345678,
			ScopeConfig:  new(models.GitlabScopeConfig),
		},
	}

	dataflowTester.FlushTabler(&models.GitlabMergeRequest{})
	dataflowTester.ImportCsvIntoTabler("./raw_tables/_tool_gitlab_merge_requests_for_mr_diff_stats_test.csv", &models.GitlabMergeRequest{})
	dataflowTester.ImportCsvIntoRawTable("./raw_tables/_raw_gitlab_api_merge_request_diff_stats.csv", "_raw_gitlab_api_merge_request_diff_stats")
	dataflowTester.ImportCsvIntoRawTable("./raw_tables/_raw_gitlab_api_merge_request_diffs.csv", "_raw_gitlab_api_merge_request_diffs")
	dataflowTester.FlushTabler(&models.GitlabMrFileStat{})
	dataflowTester.FlushTabler(&models.GitlabMrDiffFile{})
	// a stale row of the rename merge request must be replaced by the extraction
	dataflowTester.ImportCsvIntoTabler("./raw_tables/_tool_gitlab_mr_diff_files_stale.csv", &models.GitlabMrDiffFile{})

	dataflowTester.Subtask(tasks.ExtractApiMergeRequestDiffStatsMeta, taskData)
	dataflowTester.VerifyTableWithOptions(&models.GitlabMrFileStat{}, e2ehelper.TableOptions{
		CSVRelPath:   "./snapshot_tables/_tool_gitlab_mr_file_stats.csv",
		IgnoreTypes:  []interface{}{common.NoPKModel{}},
		IgnoreFields: []string{"id"},
	})

	dataflowTester.Subtask(tasks.ExtractApiMergeRequestDiffsMeta, taskData)
	dataflowTester.VerifyTableWithOptions(&models.GitlabMrDiffFile{}, e2ehelper.TableOptions{
		CSVRelPath:   "./snapshot_tables/_tool_gitlab_mr_diff_files.csv",
		IgnoreTypes:  []interface{}{common.NoPKModel{}},
		IgnoreFields: []string{"id"},
	})

	dataflowTester.Subtask(tasks.ComputeMergeRequestSizesMeta, taskData)
	dataflowTester.VerifyTableWithOptions(&models.GitlabMergeRequest{}, e2ehelper.TableOptions{
		CSVRelPath:   "./snapshot_tables/_tool_gitlab_merge_requests_sizes.csv",
		TargetFields: []string{"additions", "deletions"},
	})
}

func TestGitlabMrDiffStatsInput(t *testing.T) {
	var gitlab impl.Gitlab
	dataflowTester := e2ehelper.NewDataFlowTester(t, "gitlab", gitlab)
	dataflowTester.FlushTabler(&models.GitlabMergeRequest{})
	dataflowTester.ImportCsvIntoTabler("./raw_tables/_tool_gitlab_merge_requests_for_mr_diff_stats_test.csv", &models.GitlabMergeRequest{})

	iterator, err := tasks.NewMrDiffStatsInput(dataflowTester.Dal, 1, 12345678, nil)
	require.NoError(t, err)
	defer iterator.Close()
	var iids []int
	for iterator.HasNext() {
		batch, err := iterator.Fetch()
		require.NoError(t, err)
		for _, in := range batch.([]interface{}) {
			iids = append(iids, *in.(*int))
		}
	}
	require.ElementsMatch(t, []int{1, 3, 4, 5}, iids)
}
