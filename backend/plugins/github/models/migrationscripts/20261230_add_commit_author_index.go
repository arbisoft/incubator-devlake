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
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/migrationhelper"
)

var _ plugin.MigrationScript = (*addCommitAuthorIndex)(nil)

// addCommitAuthorIndex lets a query find the GitHub accounts behind a commit email without reading every commit.
type addCommitAuthorIndex struct{}

type githubCommit20261230 struct {
	Sha         string `gorm:"primaryKey;type:varchar(40)"`
	AuthorId    int    `gorm:"index:idx_github_commits_author_email_id,priority:2"`
	AuthorEmail string `gorm:"type:varchar(255);index:idx_github_commits_author_email_id,priority:1"`
}

func (githubCommit20261230) TableName() string { return "_tool_github_commits" }

func (*addCommitAuthorIndex) Up(basicRes context.BasicRes) errors.Error {
	return migrationhelper.AutoMigrateTables(basicRes, &githubCommit20261230{})
}

func (*addCommitAuthorIndex) Version() uint64 { return 20261230120000 }

func (*addCommitAuthorIndex) Name() string {
	return "add index on github commit author email and id"
}
