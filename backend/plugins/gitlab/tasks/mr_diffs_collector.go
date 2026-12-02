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
	"net/url"
	"reflect"
	"strconv"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	helper "github.com/apache/incubator-devlake/helpers/pluginhelper/api"
)

func init() {
	RegisterSubtaskMeta(&CollectApiMergeRequestDiffsMeta)
}

const RAW_MERGE_REQUEST_DIFFS_TABLE = "gitlab_api_merge_request_diffs"

var CollectApiMergeRequestDiffsMeta = plugin.SubTaskMeta{
	Name:             "Collect MR Diffs",
	EntryPoint:       CollectApiMergeRequestDiffs,
	EnabledByDefault: true,
	Description:      "Collect file diffs of merge requests that may contain renames from gitlab api, supports timeFilter but not diffSync.",
	DomainTypes:      []string{plugin.DOMAIN_TYPE_CODE_REVIEW},
	Dependencies:     []*plugin.SubTaskMeta{&ExtractApiMergeRequestDiffStatsMeta},
}

func CollectApiMergeRequestDiffs(taskCtx plugin.SubTaskContext) errors.Error {
	rawDataSubTaskArgs, data := CreateRawDataSubTaskArgs(taskCtx, RAW_MERGE_REQUEST_DIFFS_TABLE)
	collectorWithState, err := helper.NewStatefulApiCollector(*rawDataSubTaskArgs)
	if err != nil {
		return err
	}

	iterator, err := getMrDiffsIterator(taskCtx, collectorWithState)
	if err != nil {
		return err
	}

	err = collectorWithState.InitCollector(helper.ApiCollectorArgs{
		ApiClient:   data.ApiClient,
		PageSize:    100,
		Incremental: false,
		Input:       iterator,
		UrlTemplate: "projects/{{ .Params.ProjectId }}/merge_requests/{{ .Input.Iid }}/diffs",
		Query: func(reqData *helper.RequestData) (url.Values, errors.Error) {
			query := url.Values{}
			query.Set("page", strconv.Itoa(reqData.Pager.Page))
			query.Set("per_page", strconv.Itoa(reqData.Pager.Size))
			return query, nil
		},
		ResponseParser: GetRawMessageFromResponse,
		AfterResponse:  ignoreHTTPStatus404,
	})
	if err != nil {
		return err
	}

	return collectorWithState.Execute()
}

func getMrDiffsIterator(taskCtx plugin.SubTaskContext, apiCollector *helper.StatefulApiCollector) (*helper.DalCursorIterator, errors.Error) {
	db := taskCtx.GetDal()
	data := taskCtx.GetData().(*GitlabTaskData)
	clauses := []dal.Clause{
		dal.Select("gmr.gitlab_id, gmr.iid"),
		dal.From("_tool_gitlab_merge_requests gmr"),
		dal.Where("gmr.project_id = ? and gmr.connection_id = ?", data.Options.ProjectId, data.Options.ConnectionId),
		dal.Where(`EXISTS (SELECT 1 FROM _tool_gitlab_mr_file_stats s WHERE s.connection_id = gmr.connection_id AND s.merge_request_id = gmr.gitlab_id AND s.additions = 0 AND s.deletions > 0)`),
		dal.Where(`EXISTS (SELECT 1 FROM _tool_gitlab_mr_file_stats s WHERE s.connection_id = gmr.connection_id AND s.merge_request_id = gmr.gitlab_id AND s.deletions = 0 AND s.additions > 0)`),
	}
	if apiCollector.IsIncremental() && apiCollector.GetSince() != nil {
		clauses = append(clauses, dal.Where("gitlab_updated_at > ?", *apiCollector.GetSince()))
	}
	cursor, err := db.Cursor(clauses...)
	if err != nil {
		return nil, err
	}
	return helper.NewDalCursorIterator(db, cursor, reflect.TypeOf(GitlabInput{}))
}
