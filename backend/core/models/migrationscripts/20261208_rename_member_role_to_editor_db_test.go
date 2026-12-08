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

package migrationscripts_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/apache/incubator-devlake/core/config"
	"github.com/apache/incubator-devlake/core/models/migrationscripts"
	"github.com/apache/incubator-devlake/core/runner"
	"github.com/apache/incubator-devlake/impls/logruslog"
	"github.com/apache/incubator-devlake/server/api/access"
)

// TestRenameMemberRoleToEditorOnMySQL runs the migration on MySQL. It runs only when E2E_DB_URL is set in the
// environment; .env is not read, so a URL left there can't point it at a real database by accident. It creates the
// two access tables when missing, never changes existing ones, and writes every row inside a transaction that is
// always rolled back.
func TestRenameMemberRoleToEditorOnMySQL(t *testing.T) {
	url := os.Getenv("E2E_DB_URL")
	if url == "" {
		t.Skip("E2E_DB_URL is not set in the environment")
	}
	cfg := config.GetConfig()
	cfg.Set("DB_URL", url)
	gormDB, err := runner.NewGormDb(cfg, logruslog.Global)
	require.NoError(t, err)
	// DDL commits in MySQL, so the tables are created before the transaction starts
	require.NoError(t, gormDB.AutoMigrate(&access.AccessUser{}, &access.AccessDomain{}))
	tx := gormDB.Begin()
	t.Cleanup(func() { tx.Rollback() })

	require.NoError(t, tx.Create(&[]access.AccessUser{
		{Issuer: "i", Subject: "s1", Email: "member@example.invalid", Role: "member", Status: access.StatusActive},
		{Issuer: "i", Subject: "s2", Email: "admin@example.invalid", Role: access.RoleCustomerAdmin, Status: access.StatusActive},
		{Issuer: "i", Subject: "s3", Email: "viewer@example.invalid", Role: access.RoleViewer, Status: access.StatusActive},
	}).Error)
	require.NoError(t, tx.Create(&[]access.AccessDomain{
		{Domain: "member.example.invalid", DefaultRole: "member"},
		{Domain: "admin.example.invalid", DefaultRole: access.RoleCustomerAdmin},
	}).Error)
	all := migrationscripts.All()
	script := all[len(all)-1]
	res := runner.CreateBasicRes(cfg, logruslog.Global, tx)

	for run := 1; run <= 2; run++ { // the second run must change nothing
		require.Nil(t, script.Up(res), "run %d", run)

		roles := map[string]string{}
		var users []access.AccessUser
		require.NoError(t, tx.Where("email LIKE ?", "%@example.invalid").Find(&users).Error)
		for _, user := range users {
			roles[user.Email] = user.Role
		}
		require.Equal(t, map[string]string{
			"member@example.invalid": access.RoleEditor, "admin@example.invalid": access.RoleCustomerAdmin, "viewer@example.invalid": access.RoleViewer,
		}, roles, "run %d: only member rows change", run)

		defaults := map[string]string{}
		var domains []access.AccessDomain
		require.NoError(t, tx.Where("domain LIKE ?", "%.example.invalid").Find(&domains).Error)
		for _, domain := range domains {
			defaults[domain.Domain] = domain.DefaultRole
		}
		require.Equal(t, map[string]string{"member.example.invalid": access.RoleEditor, "admin.example.invalid": access.RoleCustomerAdmin}, defaults, "run %d", run)
	}
}
