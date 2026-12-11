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

package changenotify

import (
	"os"
	"reflect"
	"testing"

	"github.com/apache/incubator-devlake/core/config"
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/runner"
	"github.com/apache/incubator-devlake/impls/dalgorm"
	"github.com/apache/incubator-devlake/impls/logruslog"
	"github.com/apache/incubator-devlake/server/api/access"
)

// This test runs the notifier's SQL on MySQL. It runs only when E2E_DB_URL is set in the environment; .env is not
// read, so a URL left there can't point it at a real database by accident. It creates the tables it reads when
// missing, never changes existing ones, and writes every row inside a transaction that is always rolled back.

func notifierTx(t *testing.T) dal.Transaction {
	t.Helper()
	url := os.Getenv("E2E_DB_URL")
	if url == "" {
		t.Skip("E2E_DB_URL is not set in the environment")
	}
	cfg := config.GetConfig()
	cfg.Set("DB_URL", url)
	gormDB, err := runner.NewGormDb(cfg, logruslog.Global)
	if err != nil {
		t.Fatalf("connect to E2E_DB_URL: %v", err)
	}
	db := dalgorm.NewDalgorm(gormDB)
	for _, table := range []interface{}{&models.UserProjectMapping{}, &models.BlueprintConnection{}, &access.AccessUser{}} {
		if !db.HasTable(table) {
			if err := db.AutoMigrate(table); err != nil {
				t.Fatalf("create table for %T: %v", table, err)
			}
		}
	}
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS _devlake_blueprints (
		id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY, project_name VARCHAR(255))`); err != nil {
		t.Fatalf("create the blueprints table: %v", err)
	}
	tx := db.Begin()
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

func TestNotifierQueriesOnMySQL(t *testing.T) {
	tx := notifierTx(t)
	if err := tx.Exec("INSERT INTO _devlake_blueprints (id, project_name) VALUES (940001, 'Notice A'), (940002, 'Notice B'), (940003, '')"); err != nil {
		t.Fatalf("insert blueprints: %v", err)
	}
	for _, row := range []interface{}{
		&models.BlueprintConnection{BlueprintId: 940001, PluginName: "github", ConnectionId: 940}, &models.BlueprintConnection{BlueprintId: 940002, PluginName: "github", ConnectionId: 940},
		&models.BlueprintConnection{BlueprintId: 940003, PluginName: "github", ConnectionId: 940}, &models.BlueprintConnection{BlueprintId: 940001, PluginName: "jira", ConnectionId: 940},
		&access.AccessUser{Issuer: "", Subject: "email:ed.b@example.invalid", Email: "Ed.B@Example.invalid", Role: access.RoleEditor, Status: access.StatusActive},
		&access.AccessUser{Issuer: "", Subject: "email:view@example.invalid", Email: "view@example.invalid", Role: access.RoleViewer, Status: access.StatusActive},
		&access.AccessUser{Issuer: "", Subject: "email:off@example.invalid", Email: "off@example.invalid", Role: access.RoleEditor, Status: access.StatusDisabled},
		&access.AccessUser{Issuer: "", Subject: "email:boss@example.invalid", Email: "Boss@Example.invalid", Role: access.RoleCustomerAdmin, Status: access.StatusActive},
		&models.UserProjectMapping{UserLogin: "ed.b@example.invalid", ProjectName: "Notice B"},
		&models.UserProjectMapping{UserLogin: "view@example.invalid", ProjectName: "Notice B"},
		&models.UserProjectMapping{UserLogin: "off@example.invalid", ProjectName: "Notice B"},
		&models.UserProjectMapping{UserLogin: "boss@example.invalid", ProjectName: "Notice B"},
	} {
		if err := tx.Create(row); err != nil {
			t.Fatalf("insert %T: %v", row, err)
		}
	}
	n, _ := New(tx, &fakeMailer{}, fakeProjects{}, quietLogger{})

	using, err := n.projectsUsingConnection("github", 940)
	if err != nil || !reflect.DeepEqual(using, []string{"Notice A", "Notice B"}) {
		t.Errorf("projectsUsingConnection() = %q, %v, want the two named projects, without the blueprint that has none", using, err)
	}
	editors, err := n.editorRecipients([]string{"Notice A", "Notice B"})
	if err != nil || !reflect.DeepEqual(editors, map[string][]string{"ed.b@example.invalid": {"Notice B"}}) {
		t.Errorf("editorRecipients() = %v, %v, want only the active editor, in lower case", editors, err)
	}
	admins, err := n.adminEmails()
	found := false
	for _, email := range admins {
		found = found || email == "boss@example.invalid"
	}
	if err != nil || !found {
		t.Errorf("adminEmails() = %q, %v, want the active admin in lower case", admins, err)
	}
}
