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

var _ plugin.MigrationScript = (*addPullRequestCommitsShaIndex)(nil)

// addPullRequestCommitsShaIndex lets a query find a commit's pull requests, which the primary key can't because it starts with the pull request.
type addPullRequestCommitsShaIndex struct{}

type pullRequestCommit20261230 struct {
	CommitSha     string `gorm:"primaryKey;type:varchar(40);index:idx_pull_request_commits_commit_sha"`
	PullRequestId string `gorm:"primaryKey;type:varchar(255)"`
}

func (pullRequestCommit20261230) TableName() string { return "pull_request_commits" }

func (*addPullRequestCommitsShaIndex) Up(basicRes context.BasicRes) errors.Error {
	return migrationhelper.AutoMigrateTables(basicRes, &pullRequestCommit20261230{})
}

func (*addPullRequestCommitsShaIndex) Version() uint64 { return 20261230120000 }

func (*addPullRequestCommitsShaIndex) Name() string {
	return "add index on pull request commit sha"
}
