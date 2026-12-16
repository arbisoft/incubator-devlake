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
	"github.com/apache/incubator-devlake/core/models/migrationscripts/archived"
	"github.com/apache/incubator-devlake/core/plugin"
)

var _ plugin.MigrationScript = (*addConnectionOwners)(nil)

// fillConnectionOwners gives a connection to the one project whose blueprints use it. The HAVING clause leaves out a
// connection used by two or more projects and one used only by blueprints with no project. A blueprint with no project,
// or with one that no longer exists, counts as a project of its own, so it blocks the owner too. claude_otel has its own
// list of projects per connection.
const fillConnectionOwners = `
INSERT INTO _devlake_connection_owners (plugin_name, connection_id, project_name, created_at, updated_at)
SELECT bc.plugin_name, bc.connection_id, MIN(p.name), NOW(), NOW()
FROM _devlake_blueprint_connections bc
JOIN _devlake_blueprints b ON b.id = bc.blueprint_id
LEFT JOIN projects p ON p.name = b.project_name
WHERE bc.plugin_name <> 'claude_otel'
GROUP BY bc.plugin_name, bc.connection_id
HAVING COUNT(DISTINCT COALESCE(p.name, '')) = 1 AND MIN(COALESCE(p.name, '')) <> ''
`

// addConnectionOwners creates the table of connection owners and fills it from the blueprints. It fills only an empty
// table, so running it twice changes nothing.
type addConnectionOwners struct{}

func (*addConnectionOwners) Up(basicRes context.BasicRes) errors.Error {
	db := basicRes.GetDal()
	if err := db.AutoMigrate(&archived.ConnectionOwner{}); err != nil {
		return errors.Default.Wrap(err, "create the connection owners table")
	}
	count, err := db.Count(dal.From(&archived.ConnectionOwner{}))
	if err != nil {
		return errors.Default.Wrap(err, "count the connection owners")
	}
	if count > 0 {
		return nil
	}
	if err := db.Exec(fillConnectionOwners); err != nil {
		return errors.Default.Wrap(err, "fill the connection owners from the blueprints")
	}
	return nil
}

func (*addConnectionOwners) Version() uint64 { return 20261215000000 }

func (*addConnectionOwners) Name() string { return "add the owner project of data connections" }
