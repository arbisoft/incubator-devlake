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
	"strings"

	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
)

var _ plugin.MigrationScript = (*widenClaudeCodeOtelEventSessionNameIndex)(nil)

const widenedOtelEventSessionNameIndexColumns = "session_id,event_name,event_timestamp,prompt_id,organization_id,model," +
	"input_tokens,output_tokens,cache_read_tokens,cache_creation_tokens,cost_usd"

// widenClaudeCodeOtelEventSessionNameIndex swaps the index in one online statement, which MySQL skips when a build that outlived a killed server has finished.
type widenClaudeCodeOtelEventSessionNameIndex struct{}

func (*widenClaudeCodeOtelEventSessionNameIndex) Up(basicRes context.BasicRes) errors.Error {
	db := basicRes.GetDal()
	var columns []string
	if err := db.Pluck("COLUMN_NAME", &columns,
		dal.From("information_schema.STATISTICS"),
		dal.Where("TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND INDEX_NAME = ?", "_tool_claude_code_otel_events", otelEventSessionNameIndex),
		dal.Orderby("SEQ_IN_INDEX"),
	); err != nil {
		return errors.Default.Wrap(err, "read claude code otel event session name index columns")
	}
	if strings.Join(columns, ",") == widenedOtelEventSessionNameIndexColumns {
		return nil
	}
	dropIndex := ""
	if len(columns) > 0 {
		dropIndex = "DROP INDEX " + otelEventSessionNameIndex + ", "
	}
	basicRes.GetLogger().Info("widening index %s, which can take many minutes on a large table", otelEventSessionNameIndex)
	if err := db.Exec("ALTER TABLE _tool_claude_code_otel_events " + dropIndex + "ADD INDEX " + otelEventSessionNameIndex +
		" (" + widenedOtelEventSessionNameIndexColumns + "), ALGORITHM=INPLACE, LOCK=NONE"); err != nil {
		return errors.Default.Wrap(err, "widen claude code otel event session name index")
	}
	return nil
}

func (*widenClaudeCodeOtelEventSessionNameIndex) Version() uint64 { return 20261228120000 }

func (*widenClaudeCodeOtelEventSessionNameIndex) Name() string {
	return "widen session and event name index of claude code otel events with model, token and cost columns"
}
