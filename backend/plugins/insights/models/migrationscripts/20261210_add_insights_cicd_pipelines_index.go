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

var _ plugin.MigrationScript = (*addInsightsCicdPipelinesIndex)(nil)

// CicdPipelinesScopeFinishedIndex serves per-scope queries over finished pipelines.
const CicdPipelinesScopeFinishedIndex = "idx_insights_cicd_pipelines_scope_finished"

type addInsightsCicdPipelinesIndex struct{}

func (*addInsightsCicdPipelinesIndex) Up(basicRes context.BasicRes) errors.Error {
	db := basicRes.GetDal()
	existing, err := db.Count(dal.From("information_schema.statistics"),
		dal.Where("table_schema = DATABASE() AND table_name = ? AND index_name = ?", "cicd_pipelines", CicdPipelinesScopeFinishedIndex))
	if err != nil {
		return errors.Default.Wrap(err, "check insights cicd pipelines index")
	}
	if existing > 0 {
		return nil
	}
	// a prefix length because migrated databases store cicd_scope_id as longtext
	if err := db.Exec("CREATE INDEX " + CicdPipelinesScopeFinishedIndex + " ON cicd_pipelines (cicd_scope_id(255), finished_date)"); err != nil {
		return errors.Default.Wrap(err, "add insights cicd pipelines index")
	}
	return nil
}

func (*addInsightsCicdPipelinesIndex) Version() uint64 { return 20261210110000 }

func (*addInsightsCicdPipelinesIndex) Name() string {
	return "add scope and finished date index to cicd pipelines"
}
