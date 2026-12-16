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

package projectguard

import (
	"os"
	"reflect"
	"sort"
	"testing"

	"github.com/apache/incubator-devlake/core/config"
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/runner"
	"github.com/apache/incubator-devlake/impls/dalgorm"
	"github.com/apache/incubator-devlake/impls/logruslog"
	"github.com/apache/incubator-devlake/server/api/access"
)

// These tests run the guard's SQL on MySQL. They run only when E2E_DB_URL is set in the environment; .env is not
// read, so a URL left there can't point them at a real database by accident. They create the tables they read when
// missing, never change existing ones, and write every row inside a transaction that is always rolled back.

var ownerDDL = []string{
	`CREATE TABLE IF NOT EXISTS _devlake_blueprints (
		id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY, project_name VARCHAR(255),
		mode VARCHAR(20), plan LONGTEXT, before_plan LONGTEXT, after_plan LONGTEXT)`,
	`CREATE TABLE IF NOT EXISTS projects (name VARCHAR(255) NOT NULL PRIMARY KEY)`,
	`CREATE TABLE IF NOT EXISTS _devlake_pipelines (
		id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY, blueprint_id BIGINT UNSIGNED)`,
	`CREATE TABLE IF NOT EXISTS _devlake_tasks (
		id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY, pipeline_id BIGINT UNSIGNED)`,
}

func ownersTx(t *testing.T) dal.Transaction {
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
	// the blueprint plans are read through this serializer
	dalgorm.Init("test-secret")
	db := dalgorm.NewDalgorm(gormDB)
	for _, table := range []interface{}{&models.UserProjectMapping{}, &models.BlueprintConnection{}, &models.BlueprintScope{}, &models.ConnectionOwner{}} {
		if !db.HasTable(table) {
			if err := db.AutoMigrate(table); err != nil {
				t.Fatalf("create table for %T: %v", table, err)
			}
		}
	}
	for _, ddl := range ownerDDL {
		if err := db.Exec(ddl); err != nil {
			t.Fatalf("create a table: %v", err)
		}
	}
	tx := db.Begin()
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

func TestOwnersAndProjectAccessOnMySQL(t *testing.T) {
	tx := ownersTx(t)
	for _, row := range []string{
		"INSERT INTO _devlake_blueprints (id, project_name) VALUES (910001, 'Guard Test A'), (910002, 'Guard Test B'), (910003, ''), (910004, NULL)",
		"INSERT INTO projects (name) VALUES ('Guard Test A'), ('Guard Test B')",
		"INSERT INTO _devlake_pipelines (id, blueprint_id) VALUES (920001, 910001), (920002, 910002), (920003, 999999)",
		"INSERT INTO _devlake_tasks (id, pipeline_id) VALUES (930001, 920001), (930002, 920003)",
	} {
		if err := tx.Exec(row); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	for _, row := range []interface{}{
		&models.BlueprintConnection{BlueprintId: 910001, PluginName: "webhook", ConnectionId: 1},
		&models.BlueprintConnection{BlueprintId: 910001, PluginName: "github", ConnectionId: 2},
		&models.BlueprintConnection{BlueprintId: 910002, PluginName: "github", ConnectionId: 2},
		&models.BlueprintConnection{BlueprintId: 910003, PluginName: "github", ConnectionId: 2},
		&models.BlueprintScope{BlueprintId: 910001, PluginName: "github", ConnectionId: 2, ScopeId: "s1"},
		&models.BlueprintScope{BlueprintId: 910002, PluginName: "github", ConnectionId: 2, ScopeId: "s1"},
		&models.BlueprintScope{BlueprintId: 910003, PluginName: "github", ConnectionId: 2, ScopeId: "s1"},
		&models.BlueprintScope{BlueprintId: 910001, PluginName: "github", ConnectionId: 2, ScopeId: "s2"},
		&models.BlueprintScope{BlueprintId: 910004, PluginName: "github", ConnectionId: 2, ScopeId: "s3"},
		&models.UserProjectMapping{UserLogin: "Guard.Editor@Example.invalid", ProjectName: "Guard Test A"},
		&models.UserProjectMapping{UserLogin: "guard.editor@example.invalid", ProjectName: "Guard Test C"},
	} {
		if err := tx.Create(row); err != nil {
			t.Fatalf("insert %T: %v", row, err)
		}
	}
	for _, row := range []*models.ConnectionOwner{
		{PluginName: "guard_test", ConnectionId: 1, ProjectName: "Guard Test A"},
		{PluginName: "guard_test", ConnectionId: 2, ProjectName: "Guard Test B"},
		{PluginName: "guard_test_other", ConnectionId: 3, ProjectName: "Guard Test A"},
	} {
		if err := tx.Create(row); err != nil {
			t.Fatalf("insert %T: %v", row, err)
		}
	}
	owners, _ := NewDBOwners(tx)

	t.Run("owners of connections", func(t *testing.T) {
		if got, err := owners.ConnectionOwner("guard_test", 2); err != nil || got != "Guard Test B" {
			t.Errorf("ConnectionOwner(2) = %q, %v, want Guard Test B", got, err)
		}
		all, err := owners.ConnectionOwners("guard_test")
		if want := map[uint64]string{1: "Guard Test A", 2: "Guard Test B"}; err != nil || !reflect.DeepEqual(all, want) {
			t.Errorf("ConnectionOwners() = %v, %v, want %v, without another plugin's", all, err, want)
		}
		if got, err := owners.ConnectionOwner("guard_test", 3); err != nil || got != "" {
			t.Errorf("ConnectionOwner of an unowned connection = %q, %v, want none", got, err)
		}
		got, err := owners.OwnedConnections("guard_test", []string{"Guard Test A", "Guard Test C"})
		if err != nil || !reflect.DeepEqual(got, []uint64{1}) {
			t.Errorf("OwnedConnections() = %v, %v, want [1]", got, err)
		}
		if got, err := owners.OwnedConnections("guard_test", nil); err != nil || len(got) != 0 {
			t.Errorf("OwnedConnections of no project = %v, %v, want none", got, err)
		}
	})

	t.Run("projects of blueprints, pipelines and tasks", func(t *testing.T) {
		cases := []struct {
			kind string
			find func(uint64) (string, error)
			id   uint64
			want string
		}{
			{"blueprint", func(id uint64) (string, error) { return nilIfNoError(owners.BlueprintProject(id)) }, 910001, "Guard Test A"},
			{"blueprint without a project", func(id uint64) (string, error) { return nilIfNoError(owners.BlueprintProject(id)) }, 910003, ""},
			{"missing blueprint", func(id uint64) (string, error) { return nilIfNoError(owners.BlueprintProject(id)) }, 1, ""},
			{"pipeline", func(id uint64) (string, error) { return nilIfNoError(owners.PipelineProject(id)) }, 920002, "Guard Test B"},
			{"pipeline of a deleted blueprint", func(id uint64) (string, error) { return nilIfNoError(owners.PipelineProject(id)) }, 920003, ""},
			{"task", func(id uint64) (string, error) { return nilIfNoError(owners.TaskProject(id)) }, 930001, "Guard Test A"},
			{"task of a pipeline with no project", func(id uint64) (string, error) { return nilIfNoError(owners.TaskProject(id)) }, 930002, ""},
		}
		for _, tc := range cases {
			if got, err := tc.find(tc.id); err != nil || got != tc.want {
				t.Errorf("%s %d = %q, %v, want %q", tc.kind, tc.id, got, err, tc.want)
			}
		}
	})

	t.Run("connections of a blueprint", func(t *testing.T) {
		got, err := owners.BlueprintConnections(910001)
		if err != nil || len(got) != 2 {
			t.Fatalf("BlueprintConnections() = %+v, %v, want two", got, err)
		}
		if got, _ := owners.BlueprintConnections(910002); len(got) != 1 {
			t.Errorf("a blueprint with one connection gave %+v", got)
		}
	})

	t.Run("data scopes of a blueprint", func(t *testing.T) {
		got, err := owners.BlueprintScopes(910001)
		sort.Slice(got, func(i, j int) bool { return got[i].ScopeId < got[j].ScopeId })
		connection := Connection{PluginName: "github", ConnectionId: 2}
		if want := []BlueprintScope{{connection, "s1"}, {connection, "s2"}}; err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("BlueprintScopes() = %+v, %v, want %+v", got, err, want)
		}
	})

	t.Run("projects that use a connection", func(t *testing.T) {
		got, err := owners.ConnectionProjects("github", 2)
		sort.Strings(got)
		if err != nil || !reflect.DeepEqual(got, []string{"", "Guard Test A", "Guard Test B"}) {
			t.Errorf("ConnectionProjects(github, 2) = %q, %v, want the two named projects and an empty name for the blueprint that has none", got, err)
		}
		if got, err := owners.ConnectionProjects("webhook", 1); err != nil || !reflect.DeepEqual(got, []string{"Guard Test A"}) {
			t.Errorf("ConnectionProjects(webhook, 1) = %q, %v, want one project", got, err)
		}
		if got, err := owners.ConnectionProjects("github", 999); err != nil || len(got) != 0 {
			t.Errorf("ConnectionProjects(github, 999) = %q, %v, want none", got, err)
		}
	})

	t.Run("connections that projects use", func(t *testing.T) {
		got, err := owners.UsedConnections("github", []string{"Guard Test A", "Guard Test B"})
		if err != nil || !reflect.DeepEqual(got, []uint64{2}) {
			t.Errorf("UsedConnections(github) = %v, %v, want [2]", got, err)
		}
		if got, err := owners.UsedConnections("webhook", []string{"Guard Test B"}); err != nil || len(got) != 0 {
			t.Errorf("UsedConnections(webhook) = %v, %v, want none", got, err)
		}
	})

	t.Run("plans that use a connection, of blueprints with no plans", func(t *testing.T) {
		if got, err := owners.PlanProjects("github", 2); err != nil || len(got) != 0 {
			t.Errorf("PlanProjects(github, 2) = %q, %v, want none", got, err)
		}
	})

	t.Run("projects that use a data scope", func(t *testing.T) {
		cases := []struct {
			name     string
			plugin   string
			conn     uint64
			scopeIDs []string
			want     []string
		}{
			{"a shared scope, with an empty name for the blueprint that has no project", "github", 2, []string{"s1"}, []string{"", "Guard Test A", "Guard Test B"}},
			{"a scope of one project", "github", 2, []string{"s2"}, []string{"Guard Test A"}},
			{"several scopes", "github", 2, []string{"s1", "s2", "missing"}, []string{"", "Guard Test A", "Guard Test B"}},
			{"a scope of a blueprint whose project is NULL", "github", 2, []string{"s3"}, []string{""}},
			{"a new scope", "github", 2, []string{"missing"}, nil},
			{"another connection", "github", 3, []string{"s1"}, nil},
			{"another plugin", "gitlab", 2, []string{"s1"}, nil},
			{"no scope", "github", 2, nil, nil},
		}
		for _, tc := range cases {
			got, err := owners.ScopeProjects(tc.plugin, tc.conn, tc.scopeIDs)
			sort.Strings(got)
			if err != nil || len(got) != len(tc.want) || (len(got) > 0 && !reflect.DeepEqual(got, tc.want)) {
				t.Errorf("%s: ScopeProjects() = %q, %v, want %q", tc.name, got, err, tc.want)
			}
		}
	})

	t.Run("the stored name of a project", func(t *testing.T) {
		for name, want := range map[string]string{"Guard Test A": "Guard Test A", "No Such": "", "": ""} {
			if got, err := owners.StoredProjectName(name); err != nil || got != want {
				t.Errorf("StoredProjectName(%q) = %q, %v, want %q", name, got, err, want)
			}
		}
	})

	t.Run("project access matches the email in any case", func(t *testing.T) {
		svc, _ := access.NewProjectAccess(tx)
		editor := &access.Principal{Role: access.RoleEditor, Email: "Guard.Editor@example.invalid"}
		for project, want := range map[string]bool{"Guard Test A": true, "Guard Test C": true, "Guard Test B": false, "No Such": false} {
			if got, err := svc.CanAccessProject(editor, project); err != nil || got != want {
				t.Errorf("CanAccessProject(%q) = %v, %v, want %v", project, got, err, want)
			}
		}
		names, all, err := svc.AllowedProjects(editor)
		if err != nil || all || len(names) != 2 || names[0] != "Guard Test A" || names[1] != "Guard Test C" {
			t.Errorf("AllowedProjects() = %q, %v, %v, want the two mapped projects in order", names, all, err)
		}
	})
}

func nilIfNoError(name string, err interface{ Error() string }) (string, error) {
	if err == nil {
		return name, nil
	}
	return name, err
}
