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

var _ plugin.MigrationScript = (*renameMemberRoleToEditor)(nil)

// renameMemberRoleToEditor replaces the access role "member" with "editor", for users and for the default role of
// sign-in domains. Rows with any other role are left as they are, so running it twice changes nothing.
type renameMemberRoleToEditor struct{}

func (*renameMemberRoleToEditor) Up(basicRes context.BasicRes) errors.Error {
	db := basicRes.GetDal()
	renames := []struct{ table, column string }{
		{"auth_access_users", "role"},
		{"auth_access_domains", "default_role"},
	}
	for _, rename := range renames {
		if err := db.UpdateColumn(rename.table, rename.column, "editor", dal.Where(rename.column+" = ?", "member")); err != nil {
			return errors.Default.Wrap(err, "rename member to editor in "+rename.table+"."+rename.column)
		}
	}
	return nil
}

func (*renameMemberRoleToEditor) Version() uint64 { return 20261208120000 }

func (*renameMemberRoleToEditor) Name() string { return "rename the member access role to editor" }
