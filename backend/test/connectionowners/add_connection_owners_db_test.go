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

package connectionowners

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/apache/incubator-devlake/core/config"
	"github.com/apache/incubator-devlake/core/models/migrationscripts"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/core/runner"
	"github.com/apache/incubator-devlake/impls/logruslog"
)

const addConnectionOwnersVersion = 20261215000000

// TestAddConnectionOwnersOnMySQL runs the migration on MySQL. It runs only when E2E_DB_URL is set in the environment;
// .env is not read, so a URL left there can't point it at a real database by accident. Creating tables commits in MySQL,
// so there is no transaction: the database must be empty, and the tables are dropped afterwards.
func TestAddConnectionOwnersOnMySQL(t *testing.T) {
	url := os.Getenv("E2E_DB_URL")
	if url == "" {
		t.Skip("E2E_DB_URL is not set in the environment")
	}
	cfg := config.GetConfig()
	cfg.Set("DB_URL", url)
	gormDB, err := runner.NewGormDb(cfg, logruslog.Global)
	require.NoError(t, err)

	tables := []string{"projects", "_devlake_blueprints", "_devlake_blueprint_connections", "_devlake_connection_owners"}
	for _, table := range tables {
		if gormDB.Migrator().HasTable(table) {
			t.Fatal("E2E_DB_URL must name an empty database")
		}
	}
	t.Cleanup(func() {
		for _, table := range tables {
			require.NoError(t, gormDB.Migrator().DropTable(table))
		}
	})
	for _, statement := range []string{
		"CREATE TABLE projects (name VARCHAR(255) COLLATE utf8mb4_general_ci PRIMARY KEY)",
		"CREATE TABLE _devlake_blueprints (id BIGINT UNSIGNED PRIMARY KEY, project_name VARCHAR(255) COLLATE utf8mb4_general_ci)",
		"CREATE TABLE _devlake_blueprint_connections (blueprint_id BIGINT UNSIGNED, plugin_name VARCHAR(255), connection_id BIGINT UNSIGNED)",
		"INSERT INTO projects (name) VALUES ('A'), ('B')",
		"INSERT INTO _devlake_blueprints (id, project_name) VALUES (1, 'A'), (2, 'B'), (3, NULL), (4, ''), (5, 'Gone'), (6, 'a')",
		`INSERT INTO _devlake_blueprint_connections (blueprint_id, plugin_name, connection_id) VALUES
			(1, 'github', 1),
			(1, 'github', 2), (2, 'github', 2),
			(1, 'github', 3), (3, 'github', 3),
			(1, 'github', 4), (4, 'github', 4),
			(1, 'github', 5), (5, 'github', 5),
			(5, 'github', 6),
			(6, 'github', 7),
			(3, 'github', 8),
			(1, 'claude_otel', 1)`,
	} {
		require.NoError(t, gormDB.Exec(statement).Error)
	}
	script := addConnectionOwnersScript(t)
	res := runner.CreateBasicRes(cfg, logruslog.Global, gormDB)

	for run := 1; run <= 2; run++ { // the second run must change nothing
		require.Nil(t, script.Up(res), "run %d", run)

		var owners []struct {
			PluginName   string
			ConnectionId uint64
			ProjectName  string
		}
		require.NoError(t, gormDB.Raw("SELECT plugin_name, connection_id, project_name FROM _devlake_connection_owners ORDER BY plugin_name, connection_id").Scan(&owners).Error)
		require.Len(t, owners, 2, "run %d: %+v", run, owners)
		for i, id := range []uint64{1, 7} {
			require.Equal(t, "github", owners[i].PluginName, "run %d", run)
			require.Equal(t, id, owners[i].ConnectionId, "run %d", run)
			require.Equal(t, "A", owners[i].ProjectName, "run %d", run)
		}
	}
}

func addConnectionOwnersScript(t *testing.T) plugin.MigrationScript {
	t.Helper()
	for _, script := range migrationscripts.All() {
		if script.Version() == addConnectionOwnersVersion {
			return script
		}
	}
	t.Fatalf("no migration script %d", addConnectionOwnersVersion)
	return nil
}
