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

var _ plugin.MigrationScript = (*addInsightsDataTrustIndexes)(nil)

const (
	// AiPromptsStartedCoverIndex serves the attributed prompts window without reading table rows.
	AiPromptsStartedCoverIndex = "idx_insights_ai_prompts_started_cover"
	// PullRequestsBaseMergedIndex serves per-repository pull request freshness and merged counts.
	PullRequestsBaseMergedIndex = "idx_insights_pull_requests_base_merged"
	// ProjectPrMetricsProjectMergedIndex serves per-project pull request deployment link counts.
	ProjectPrMetricsProjectMergedIndex = "idx_insights_ppm_project_merged"
)

type addInsightsDataTrustIndexes struct{}

func (*addInsightsDataTrustIndexes) Up(basicRes context.BasicRes) errors.Error {
	db := basicRes.GetDal()
	indexes := []struct{ table, name, columns string }{
		{"ai_prompts", AiPromptsStartedCoverIndex, "started_at, source_connection_id, repository_url, user_email"},
		{"pull_requests", PullRequestsBaseMergedIndex, "base_repo_id, merged_date, created_date, closed_date"},
		{"project_pr_metrics", ProjectPrMetricsProjectMergedIndex, "project_name, pr_merged_date"},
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

func (*addInsightsDataTrustIndexes) Version() uint64 { return 20261218110000 }

func (*addInsightsDataTrustIndexes) Name() string {
	return "add indexes for insights data trust check queries"
}
