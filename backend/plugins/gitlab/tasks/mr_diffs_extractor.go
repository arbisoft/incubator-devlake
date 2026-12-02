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
	"strings"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/plugins/gitlab/models"
)

func init() {
	RegisterSubtaskMeta(&ExtractApiMergeRequestDiffsMeta)
}

var ExtractApiMergeRequestDiffsMeta = plugin.SubTaskMeta{
	Name:             "Extract MR Diffs",
	EntryPoint:       ExtractApiMergeRequestDiffs,
	EnabledByDefault: true,
	Description:      "Extract raw merge request file diffs into tool layer table GitlabMrDiffFile",
	DomainTypes:      []string{plugin.DOMAIN_TYPE_CODE_REVIEW},
	Dependencies:     []*plugin.SubTaskMeta{&CollectApiMergeRequestDiffsMeta},
}

type mrDiffFileRes struct {
	OldPath     string `json:"old_path"`
	NewPath     string `json:"new_path"`
	RenamedFile bool   `json:"renamed_file"`
	Collapsed   bool   `json:"collapsed"`
	TooLarge    bool   `json:"too_large"`
	Diff        string `json:"diff"`
}

// countDiffLines counts the added and deleted lines of a unified diff body.
func countDiffLines(diff string) (additions int, deletions int) {
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			additions++
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			deletions++
		}
	}
	return additions, deletions
}

func ExtractApiMergeRequestDiffs(subtaskCtx plugin.SubTaskContext) errors.Error {
	subtaskCommonArgs, data := CreateSubtaskCommonArgs(subtaskCtx, RAW_MERGE_REQUEST_DIFFS_TABLE)
	db := subtaskCtx.GetDal()
	seen := map[int]bool{}
	extractor, err := api.NewStatefulApiExtractor(&api.StatefulApiExtractorArgs[mrDiffFileRes]{
		SubtaskCommonArgs: subtaskCommonArgs,
		Extract: func(file *mrDiffFileRes, row *api.RawData) ([]interface{}, errors.Error) {
			var input GitlabInput
			if err := json.Unmarshal(row.Input, &input); err != nil {
				return nil, errors.Default.Wrap(err, "failed to decode the raw row input")
			}
			if !seen[input.GitlabId] {
				err := db.Delete(
					&models.GitlabMrDiffFile{},
					dal.Where("connection_id = ? AND merge_request_id = ?", data.Options.ConnectionId, input.GitlabId),
				)
				if err != nil {
					return nil, errors.Default.Wrap(err, "failed to delete existing merge request diff files")
				}
				seen[input.GitlabId] = true
			}
			additions, deletions := countDiffLines(file.Diff)
			return []interface{}{&models.GitlabMrDiffFile{
				Id:             mrFileRowId(data.Options.ConnectionId, input.GitlabId, file.NewPath),
				ConnectionId:   data.Options.ConnectionId,
				MergeRequestId: input.GitlabId,
				OldPath:        file.OldPath,
				NewPath:        file.NewPath,
				RenamedFile:    file.RenamedFile,
				Collapsed:      file.Collapsed,
				TooLarge:       file.TooLarge,
				Additions:      additions,
				Deletions:      deletions,
			}}, nil
		},
	})
	if err != nil {
		return err
	}
	return extractor.Execute()
}
