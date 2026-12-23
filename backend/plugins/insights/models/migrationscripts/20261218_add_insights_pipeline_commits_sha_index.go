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

var _ plugin.MigrationScript = (*addInsightsPipelineCommitsShaIndex)(nil)

// PipelineCommitsShaIndex serves lookups of pipeline runs by commit sha.
const PipelineCommitsShaIndex = "idx_insights_cpc_commit_sha"

type addInsightsPipelineCommitsShaIndex struct{}

func (*addInsightsPipelineCommitsShaIndex) Up(basicRes context.BasicRes) errors.Error {
	db := basicRes.GetDal()
	existing, err := db.Count(dal.From("information_schema.statistics"),
		dal.Where("table_schema = DATABASE() AND table_name = ? AND index_name = ?", "cicd_pipeline_commits", PipelineCommitsShaIndex))
	if err != nil {
		return errors.Default.Wrap(err, "check insights index "+PipelineCommitsShaIndex)
	}
	if existing > 0 {
		return nil
	}
	if err := db.Exec("CREATE INDEX " + PipelineCommitsShaIndex + " ON cicd_pipeline_commits (commit_sha)"); err != nil {
		return errors.Default.Wrap(err, "add insights index "+PipelineCommitsShaIndex)
	}
	return nil
}

func (*addInsightsPipelineCommitsShaIndex) Version() uint64 { return 20261218100000 }

func (*addInsightsPipelineCommitsShaIndex) Name() string {
	return "add index on pipeline commit sha for insights CI lookups"
}
