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

package migrationscripts

import (
	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/migrationscripts/archived"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/migrationhelper"
)

var _ plugin.MigrationScript = (*addMrDiffStatsTables)(nil)

type gitlabMrFileStat20261203 struct {
	Id             uint64 `gorm:"primaryKey;autoIncrement:false"`
	ConnectionId   uint64 `gorm:"index:idx_gitlab_mr_file_stats_mr,priority:1"`
	MergeRequestId int    `gorm:"index:idx_gitlab_mr_file_stats_mr,priority:2"`
	Path           string `gorm:"type:text"`
	Additions      int
	Deletions      int
	archived.NoPKModel
}

func (gitlabMrFileStat20261203) TableName() string {
	return "_tool_gitlab_mr_file_stats"
}

type gitlabMrDiffFile20261203 struct {
	Id             uint64 `gorm:"primaryKey;autoIncrement:false"`
	ConnectionId   uint64 `gorm:"index:idx_gitlab_mr_diff_files_mr,priority:1"`
	MergeRequestId int    `gorm:"index:idx_gitlab_mr_diff_files_mr,priority:2"`
	OldPath        string `gorm:"type:text"`
	NewPath        string `gorm:"type:text"`
	RenamedFile    bool
	Collapsed      bool
	TooLarge       bool
	Additions      int
	Deletions      int
	archived.NoPKModel
}

func (gitlabMrDiffFile20261203) TableName() string {
	return "_tool_gitlab_mr_diff_files"
}

type addMrDiffStatsTables struct{}

func (script *addMrDiffStatsTables) Up(basicRes context.BasicRes) errors.Error {
	return migrationhelper.AutoMigrateTables(
		basicRes,
		&gitlabMrFileStat20261203{},
		&gitlabMrDiffFile20261203{},
	)
}

func (*addMrDiffStatsTables) Version() uint64 { return 20261203000001 }

func (*addMrDiffStatsTables) Name() string {
	return "add _tool_gitlab_mr_file_stats and _tool_gitlab_mr_diff_files tables"
}
