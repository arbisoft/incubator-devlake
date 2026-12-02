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
	"strconv"
	"strings"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/plugins/gitlab/models"
)

func init() {
	RegisterSubtaskMeta(&ExtractApiMergeRequestDiffStatsMeta)
}

var ExtractApiMergeRequestDiffStatsMeta = plugin.SubTaskMeta{
	Name:             "Extract MR Diff Stats",
	EntryPoint:       ExtractApiMergeRequestDiffStats,
	EnabledByDefault: true,
	Description:      "Extract raw merge request diff stats into tool layer table GitlabMrFileStat",
	DomainTypes:      []string{plugin.DOMAIN_TYPE_CODE_REVIEW},
	Dependencies:     []*plugin.SubTaskMeta{&CollectApiMergeRequestDiffStatsMeta},
}

type mrDiffStatsNode struct {
	Id        string `json:"id"`
	Iid       string `json:"iid"`
	DiffStats []struct {
		Path      string `json:"path"`
		Additions int    `json:"additions"`
		Deletions int    `json:"deletions"`
	} `json:"diffStats"`
}

func ExtractApiMergeRequestDiffStats(subtaskCtx plugin.SubTaskContext) errors.Error {
	subtaskCommonArgs, data := CreateSubtaskCommonArgs(subtaskCtx, RAW_MERGE_REQUEST_DIFF_STATS_TABLE)
	db := subtaskCtx.GetDal()
	extractor, err := api.NewStatefulApiExtractor(&api.StatefulApiExtractorArgs[mrDiffStatsNode]{
		SubtaskCommonArgs: subtaskCommonArgs,
		Extract: func(node *mrDiffStatsNode, row *api.RawData) ([]interface{}, errors.Error) {
			mrId, convErr := strconv.Atoi(node.Id[strings.LastIndex(node.Id, "/")+1:])
			if convErr != nil {
				return nil, errors.Default.Wrap(convErr, "failed to parse the merge request id")
			}
			err := db.Delete(
				&models.GitlabMrFileStat{},
				dal.Where("connection_id = ? AND merge_request_id = ?", data.Options.ConnectionId, mrId),
			)
			if err != nil {
				return nil, errors.Default.Wrap(err, "failed to delete existing merge request file stats")
			}
			results := make([]interface{}, 0, len(node.DiffStats))
			for _, stat := range node.DiffStats {
				results = append(results, &models.GitlabMrFileStat{
					Id:             mrFileRowId(data.Options.ConnectionId, mrId, stat.Path),
					ConnectionId:   data.Options.ConnectionId,
					MergeRequestId: mrId,
					Path:           stat.Path,
					Additions:      stat.Additions,
					Deletions:      stat.Deletions,
				})
			}
			return results, nil
		},
	})
	if err != nil {
		return err
	}
	return extractor.Execute()
}
