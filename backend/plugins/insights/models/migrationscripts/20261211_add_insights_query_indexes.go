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
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
)

var _ plugin.MigrationScript = (*addInsightsQueryIndexes)(nil)

const (
	// PullRequestCommentsReviewIndex serves review lookups by pull request, type and date.
	PullRequestCommentsReviewIndex = "idx_insights_prc_pr_type_created"
	// DeploymentCommitsScopeFinishedIndex serves per-scope queries over finished deployment commits.
	DeploymentCommitsScopeFinishedIndex = "idx_insights_cdc_scope_finished"
	// IssuesStatusIndex serves queries that filter issues by status.
	IssuesStatusIndex = "idx_insights_issues_status_original"
)

type addInsightsQueryIndexes struct{}

func (*addInsightsQueryIndexes) Up(basicRes context.BasicRes) errors.Error {
	db := basicRes.GetDal()
	indexes := []struct{ table, name, columns string }{
		{"pull_request_comments", PullRequestCommentsReviewIndex, "pull_request_id, type, created_date, account_id"},
		{"cicd_deployment_commits", DeploymentCommitsScopeFinishedIndex, "cicd_scope_id, finished_date"},
		{"issues", IssuesStatusIndex, "status, original_status"},
	}
	for _, index := range indexes {
		existing, err := db.Count(dal.From("information_schema.statistics"),
			dal.Where("table_schema = DATABASE() AND table_name = ? AND index_name = ?", index.table, index.name))
		if err != nil {
			return errors.Default.Wrap(err, "check insights index "+index.name)
		}
		if existing > 0 {
			continue
		}
		if err := db.Exec("CREATE INDEX " + index.name + " ON " + index.table + " (" + index.columns + ")"); err != nil {
			return errors.Default.Wrap(err, "add insights index "+index.name)
		}
	}
	return nil
}

func (*addInsightsQueryIndexes) Version() uint64 { return 20261211110000 }

func (*addInsightsQueryIndexes) Name() string {
	return "add indexes for insights review, deployment and issue status queries"
}
