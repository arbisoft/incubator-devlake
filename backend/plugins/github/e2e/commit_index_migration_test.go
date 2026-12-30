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

package e2e

import (
	"strings"
	"testing"

	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/e2ehelper"
	contextimpl "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/plugins/github/impl"
	"github.com/apache/incubator-devlake/plugins/github/models"
	"github.com/apache/incubator-devlake/plugins/github/models/migrationscripts"
	"github.com/stretchr/testify/require"
)

func TestCommitAuthorIndexMigration(t *testing.T) {
	const index = "idx_github_commits_author_email_id"
	tester := e2ehelper.NewDataFlowTester(t, "github", impl.Github{})
	basicRes := contextimpl.NewDefaultBasicRes(tester.Cfg, tester.Log, tester.Dal)
	var script plugin.MigrationScript
	for _, candidate := range migrationscripts.All() {
		if candidate.Version() == 20261230120000 {
			script = candidate
		}
	}
	require.NotNil(t, script, "plugin migration 20261230120000 is not registered")

	createTable := func() string {
		var name, ddl string
		require.NoError(t, tester.Db.Raw("SHOW CREATE TABLE _tool_github_commits").Row().Scan(&name, &ddl))
		return ddl
	}
	tester.FlushTabler(&models.GithubCommit{})
	want := createTable()
	require.Contains(t, want, "KEY `"+index+"` (`author_email`,`author_id`)")
	require.NoError(t, tester.Dal.Exec("DROP INDEX "+index+" ON _tool_github_commits"))
	require.NotContains(t, createTable(), index)

	require.NoError(t, script.Up(basicRes))
	require.NoError(t, script.Up(basicRes), "a rerun must succeed")
	require.ElementsMatch(t, ddlLines(want), ddlLines(createTable()))
}

// ddlLines drops the commas, because MySQL lists the keys in the order they were made.
func ddlLines(ddl string) []string {
	lines := strings.Split(ddl, "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], ",")
	}
	return lines
}
