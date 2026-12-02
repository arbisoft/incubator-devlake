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
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/gitlab/models"
)

// mrFileRowsOf selects the file rows of one merge request in the file stats and diff files tables.
func mrFileRowsOf(connectionId uint64, mrId int) dal.Clause {
	return dal.Where("connection_id = ? AND merge_request_id = ?", connectionId, mrId)
}

func loadProjectPath(db dal.Dal, connectionId uint64, projectId int) (string, errors.Error) {
	var project models.GitlabProject
	if err := db.First(&project, dal.Where("connection_id = ? AND gitlab_id = ?", connectionId, projectId)); err != nil {
		return "", errors.Default.Wrap(err, "failed to read the project path")
	}
	return project.PathWithNamespace, nil
}

func loadMrFileStats(db dal.Dal, connectionId uint64, mrId int) ([]models.GitlabMrFileStat, errors.Error) {
	var stats []models.GitlabMrFileStat
	if err := db.All(&stats, mrFileRowsOf(connectionId, mrId)); err != nil {
		return nil, errors.Default.Wrap(err, "failed to load merge request file stats")
	}
	return stats, nil
}

func loadMrDiffFiles(db dal.Dal, connectionId uint64, mrId int) ([]models.GitlabMrDiffFile, errors.Error) {
	var files []models.GitlabMrDiffFile
	if err := db.All(&files, mrFileRowsOf(connectionId, mrId)); err != nil {
		return nil, errors.Default.Wrap(err, "failed to load merge request diff files")
	}
	return files, nil
}

func deleteMrFileStats(db dal.Dal, connectionId uint64, mrId int) errors.Error {
	if err := db.Delete(&models.GitlabMrFileStat{}, mrFileRowsOf(connectionId, mrId)); err != nil {
		return errors.Default.Wrap(err, "failed to delete existing merge request file stats")
	}
	return nil
}

func deleteMrDiffFiles(db dal.Dal, connectionId uint64, mrId int) errors.Error {
	if err := db.Delete(&models.GitlabMrDiffFile{}, mrFileRowsOf(connectionId, mrId)); err != nil {
		return errors.Default.Wrap(err, "failed to delete existing merge request diff files")
	}
	return nil
}
