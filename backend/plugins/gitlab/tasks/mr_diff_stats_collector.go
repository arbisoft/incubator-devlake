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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/core/plugin"
	helper "github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/plugins/gitlab/models"
)

func init() {
	RegisterSubtaskMeta(&CollectApiMergeRequestDiffStatsMeta)
}

const RAW_MERGE_REQUEST_DIFF_STATS_TABLE = "gitlab_api_merge_request_diff_stats"

const mrDiffStatsBatchSize = 50

var CollectApiMergeRequestDiffStatsMeta = plugin.SubTaskMeta{
	Name:             "Collect MR Diff Stats",
	EntryPoint:       CollectApiMergeRequestDiffStats,
	EnabledByDefault: true,
	Description:      "Collect per-file line counts of merge requests from the gitlab GraphQL api, supports timeFilter but not diffSync.",
	DomainTypes:      []string{plugin.DOMAIN_TYPE_CODE_REVIEW},
	Dependencies:     []*plugin.SubTaskMeta{&ExtractApiMergeRequestDetailsMeta},
}

type mrDiffStatsGraphqlResponse struct {
	Data struct {
		Project *struct {
			MergeRequests struct {
				Nodes []json.RawMessage `json:"nodes"`
			} `json:"mergeRequests"`
		} `json:"project"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func CollectApiMergeRequestDiffStats(taskCtx plugin.SubTaskContext) errors.Error {
	rawDataSubTaskArgs, data := CreateRawDataSubTaskArgs(taskCtx, RAW_MERGE_REQUEST_DIFF_STATS_TABLE)
	logger := taskCtx.GetLogger()
	collectorWithState, err := helper.NewStatefulApiCollector(*rawDataSubTaskArgs)
	if err != nil {
		return err
	}

	db := taskCtx.GetDal()
	var project models.GitlabProject
	err = db.First(&project, dal.Where("connection_id = ? AND gitlab_id = ?", data.Options.ConnectionId, data.Options.ProjectId))
	if err != nil {
		return errors.Default.Wrap(err, "failed to read the project path")
	}

	var since *time.Time
	if collectorWithState.IsIncremental() {
		since = collectorWithState.GetSince()
	}
	iterator, err := NewMrDiffStatsInput(db, data.Options.ConnectionId, data.Options.ProjectId, since)
	if err != nil {
		return err
	}

	err = collectorWithState.InitCollector(helper.ApiCollectorArgs{
		ApiClient:   data.ApiClient,
		Incremental: false,
		Input:       iterator,
		Method:      http.MethodPost,
		UrlTemplate: "../graphql",
		RequestBody: func(reqData *helper.RequestData) map[string]interface{} {
			inputs, _ := reqData.Input.([]interface{})
			return map[string]interface{}{"query": buildMrDiffStatsQuery(project.PathWithNamespace, inputs)}
		},
		ResponseParser: func(res *http.Response) ([]json.RawMessage, errors.Error) {
			return parseMrDiffStatsResponse(res, logger)
		},
		AfterResponse: func(res *http.Response) errors.Error {
			switch res.StatusCode {
			case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
				logger.Warn(nil, "gitlab graphql returned status %d, skipping merge request diff stats", res.StatusCode)
				return helper.ErrIgnoreAndContinue
			}
			return nil
		},
	})
	if err != nil {
		return err
	}

	return collectorWithState.Execute()
}

// NewMrDiffStatsInput returns the project's merge request iids in batches, only those updated after since when it is set.
func NewMrDiffStatsInput(db dal.Dal, connectionId uint64, projectId int, since *time.Time) (*helper.DalCursorIterator, errors.Error) {
	clauses := []dal.Clause{
		dal.Select("gmr.iid"),
		dal.From("_tool_gitlab_merge_requests gmr"),
		dal.Where("gmr.project_id = ? and gmr.connection_id = ?", projectId, connectionId),
	}
	if since != nil {
		clauses = append(clauses, dal.Where("gitlab_updated_at > ?", *since))
	}
	cursor, err := db.Cursor(clauses...)
	if err != nil {
		return nil, err
	}
	return helper.NewBatchedDalCursorIterator(db, cursor, reflect.TypeOf(0), mrDiffStatsBatchSize)
}

// quoteGraphqlString returns s as a quoted GraphQL string literal.
func quoteGraphqlString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func buildMrDiffStatsQuery(projectPath string, inputs []interface{}) string {
	iids := make([]string, 0, len(inputs))
	for _, in := range inputs {
		if iid, ok := in.(*int); ok {
			iids = append(iids, quoteGraphqlString(strconv.Itoa(*iid)))
		}
	}
	return fmt.Sprintf(
		"{ project(fullPath: %s) { mergeRequests(iids: [%s], first: %d) { nodes { id iid diffStats { path additions deletions } } } } }",
		quoteGraphqlString(projectPath), strings.Join(iids, ", "), mrDiffStatsBatchSize,
	)
}

func parseMrDiffStatsResponse(res *http.Response, logger log.Logger) ([]json.RawMessage, errors.Error) {
	if res == nil {
		return nil, errors.Default.New("res is nil")
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, errors.Default.Wrap(err, "error reading graphql response")
	}
	var reply mrDiffStatsGraphqlResponse
	if err := json.Unmarshal(body, &reply); err != nil {
		logger.Warn(nil, "gitlab graphql returned a body that is not JSON (status %d), skipping merge request diff stats", res.StatusCode)
		return nil, nil
	}
	if len(reply.Errors) > 0 {
		logger.Warn(nil, "gitlab graphql returned errors, first: %s", reply.Errors[0].Message)
	}
	if reply.Data.Project == nil {
		return nil, nil
	}
	return reply.Data.Project.MergeRequests.Nodes, nil
}
