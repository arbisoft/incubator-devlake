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
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/plugins/gitlab/models"
)

func init() {
	RegisterSubtaskMeta(&ComputeMergeRequestSizesMeta)
}

var ComputeMergeRequestSizesMeta = plugin.SubTaskMeta{
	Name:             "Compute MR Sizes",
	EntryPoint:       ComputeMergeRequestSizes,
	EnabledByDefault: true,
	Description:      "Compute merge request additions and deletions from collected diff stats and diffs",
	DomainTypes:      []string{plugin.DOMAIN_TYPE_CODE_REVIEW},
	Dependencies:     []*plugin.SubTaskMeta{&ExtractApiMergeRequestDiffsMeta},
}

// computeMrSize returns the merge request's line counts as GitLab's merge request page shows them, or nil when unknown.
func computeMrSize(stats []models.GitlabMrFileStat, stored []models.GitlabMrDiffFile) (*int, *int) {
	if len(stats) == 0 {
		return nil, nil
	}
	hasDeletionOnly, hasAdditionOnly := false, false
	for _, s := range stats {
		if s.Additions == 0 && s.Deletions > 0 {
			hasDeletionOnly = true
		}
		if s.Deletions == 0 && s.Additions > 0 {
			hasAdditionOnly = true
		}
	}
	additions, deletions := 0, 0
	if !(hasDeletionOnly && hasAdditionOnly) {
		for _, s := range stats {
			additions += s.Additions
			deletions += s.Deletions
		}
		return &additions, &deletions
	}
	if len(stored) == 0 {
		return nil, nil
	}
	statByPath := make(map[string]models.GitlabMrFileStat, len(stats))
	for _, s := range stats {
		statByPath[s.Path] = s
	}
	covered := make(map[string]bool, len(stored)*2)
	for _, f := range stored {
		covered[f.NewPath] = true
		if f.RenamedFile {
			covered[f.OldPath] = true
			if f.Additions == 0 && f.Deletions == 0 && (f.Collapsed || f.TooLarge) {
				return nil, nil
			}
			additions += f.Additions
			deletions += f.Deletions
			continue
		}
		if s, ok := statByPath[f.NewPath]; ok {
			additions += s.Additions
			deletions += s.Deletions
		} else {
			additions += f.Additions
			deletions += f.Deletions
		}
	}
	for _, s := range stats {
		if !covered[s.Path] {
			additions += s.Additions
			deletions += s.Deletions
		}
	}
	return &additions, &deletions
}

func sameIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func ComputeMergeRequestSizes(subtaskCtx plugin.SubTaskContext) errors.Error {
	subtaskCommonArgs, data := CreateSubtaskCommonArgs(subtaskCtx, RAW_MERGE_REQUEST_TABLE)
	db := subtaskCtx.GetDal()
	stateManager, err := api.NewSubtaskStateManager(subtaskCommonArgs)
	if err != nil {
		return err
	}
	clauses := []dal.Clause{
		dal.From(&models.GitlabMergeRequest{}),
		dal.Where("project_id=? and connection_id = ?", data.Options.ProjectId, data.Options.ConnectionId),
	}
	if stateManager.IsIncremental() {
		if since := stateManager.GetSince(); since != nil {
			clauses = append(clauses, dal.Where("updated_at >= ? ", since))
		}
	}
	cursor, err := db.Cursor(clauses...)
	if err != nil {
		return err
	}
	defer cursor.Close()
	for cursor.Next() {
		mr := &models.GitlabMergeRequest{}
		if err := db.Fetch(cursor, mr); err != nil {
			return errors.Default.Wrap(err, "failed to fetch merge request")
		}
		var stats []models.GitlabMrFileStat
		if err := db.All(&stats, dal.Where("connection_id = ? AND merge_request_id = ?", data.Options.ConnectionId, mr.GitlabId)); err != nil {
			return errors.Default.Wrap(err, "failed to load merge request file stats")
		}
		var stored []models.GitlabMrDiffFile
		if err := db.All(&stored, dal.Where("connection_id = ? AND merge_request_id = ?", data.Options.ConnectionId, mr.GitlabId)); err != nil {
			return errors.Default.Wrap(err, "failed to load merge request diff files")
		}
		additions, deletions := computeMrSize(stats, stored)
		if sameIntPtr(mr.Additions, additions) && sameIntPtr(mr.Deletions, deletions) {
			continue
		}
		err := db.UpdateColumns(
			&models.GitlabMergeRequest{},
			[]dal.DalSet{{ColumnName: "additions", Value: additions}, {ColumnName: "deletions", Value: deletions}},
			dal.Where("connection_id = ? AND gitlab_id = ?", mr.ConnectionId, mr.GitlabId),
		)
		if err != nil {
			return errors.Default.Wrap(err, "failed to update merge request line counts")
		}
	}
	return stateManager.Close()
}

// mrFileRowId derives a stable row id from the file's identity, since these rows are batch-saved without an auto-increment key.
func mrFileRowId(connectionId uint64, mrId int, path string) uint64 {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s", connectionId, mrId, path)))
	return binary.BigEndian.Uint64(sum[:8])
}
