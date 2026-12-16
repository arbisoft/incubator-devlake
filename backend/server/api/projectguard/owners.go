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
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
)

// ownerDB is what DBOwners reads. dal.Dal satisfies it.
type ownerDB interface {
	Pluck(column string, dest interface{}, clauses ...dal.Clause) errors.Error
	All(dst interface{}, clauses ...dal.Clause) errors.Error
	First(dst interface{}, clauses ...dal.Clause) errors.Error
	IsErrorNotFound(err error) bool
}

var _ ownerDB = (dal.Dal)(nil)

// DBOwners finds the owner project of blueprints, pipelines and tasks in the database.
type DBOwners struct {
	db ownerDB
}

var _ owners = (*DBOwners)(nil)

// NewDBOwners returns the lookup. db must not be nil.
func NewDBOwners(db ownerDB) (*DBOwners, errors.Error) {
	if db == nil {
		return nil, errors.Default.New("project owners: nil db")
	}
	return &DBOwners{db: db}, nil
}

// StoredProjectName returns the name of a project as it is stored, or "" when there is no such project. The database
// decides whether case matters: with a collation that ignores it, "mine" finds the project "Mine".
func (o *DBOwners) StoredProjectName(name string) (string, errors.Error) {
	return o.firstName("name", dal.From("projects"), dal.Where("name = ?", name))
}

// BlueprintProject returns the project of blueprint id, or an empty name when there is none.
func (o *DBOwners) BlueprintProject(id uint64) (string, errors.Error) {
	return o.firstName("project_name", dal.From("_devlake_blueprints"), dal.Where("id = ?", id))
}

// PipelineProject returns the project of the blueprint that created pipeline id, or an empty name.
func (o *DBOwners) PipelineProject(id uint64) (string, errors.Error) {
	return o.firstName("b.project_name",
		dal.From("_devlake_pipelines p"),
		dal.Join("JOIN _devlake_blueprints b ON b.id = p.blueprint_id"),
		dal.Where("p.id = ?", id),
	)
}

// TaskProject returns the project of the pipeline that owns task id, or an empty name.
func (o *DBOwners) TaskProject(id uint64) (string, errors.Error) {
	return o.firstName("b.project_name",
		dal.From("_devlake_tasks t"),
		dal.Join("JOIN _devlake_pipelines p ON p.id = t.pipeline_id"),
		dal.Join("JOIN _devlake_blueprints b ON b.id = p.blueprint_id"),
		dal.Where("t.id = ?", id),
	)
}

// BlueprintConnections returns the connections blueprint id uses.
func (o *DBOwners) BlueprintConnections(id uint64) ([]Connection, errors.Error) {
	var rows []models.BlueprintConnection
	if err := o.db.All(&rows, dal.Where("blueprint_id = ?", id)); err != nil {
		return nil, errors.Default.Wrap(err, "look up the blueprint's connections")
	}
	connections := make([]Connection, 0, len(rows))
	for _, row := range rows {
		connections = append(connections, Connection{PluginName: row.PluginName, ConnectionId: row.ConnectionId})
	}
	return connections, nil
}

// BlueprintScopes returns the data scopes blueprint id uses, over all its connections.
func (o *DBOwners) BlueprintScopes(id uint64) ([]BlueprintScope, errors.Error) {
	var rows []models.BlueprintScope
	if err := o.db.All(&rows, dal.Where("blueprint_id = ?", id)); err != nil {
		return nil, errors.Default.Wrap(err, "look up the blueprint's data scopes")
	}
	scopes := make([]BlueprintScope, 0, len(rows))
	for _, row := range rows {
		scopes = append(scopes, BlueprintScope{
			Connection: Connection{PluginName: row.PluginName, ConnectionId: row.ConnectionId},
			ScopeId:    row.ScopeId,
		})
	}
	return scopes, nil
}

// ConnectionProjects returns the names of the projects whose blueprints use the connection. A blueprint with no project
// gives an empty name.
func (o *DBOwners) ConnectionProjects(pluginName string, connectionID uint64) ([]string, errors.Error) {
	var names []string
	err := o.db.Pluck("DISTINCT b.project_name", &names,
		dal.From("_devlake_blueprint_connections bc"),
		dal.Join("JOIN _devlake_blueprints b ON b.id = bc.blueprint_id"),
		dal.Where("bc.plugin_name = ? AND bc.connection_id = ?", pluginName, connectionID),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "look up the projects that use a connection")
	}
	return names, nil
}

// ScopeProjects returns the names of the projects whose blueprints use any of the data scopes of the connection, spelled
// as the projects are stored. A blueprint with no project gives an empty name.
func (o *DBOwners) ScopeProjects(pluginName string, connectionID uint64, scopeIDs []string) ([]string, errors.Error) {
	if len(scopeIDs) == 0 {
		return nil, nil
	}
	var names []string
	err := o.db.Pluck("DISTINCT COALESCE(p.name, b.project_name, '')", &names,
		dal.From("_devlake_blueprint_scopes bs"),
		dal.Join("JOIN _devlake_blueprints b ON b.id = bs.blueprint_id"),
		dal.Join("LEFT JOIN projects p ON p.name = b.project_name"),
		dal.Where("bs.plugin_name = ? AND bs.connection_id = ? AND bs.scope_id IN ?", pluginName, connectionID, scopeIDs),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "look up the projects that use a data scope")
	}
	return names, nil
}

// ConnectionOwner returns the owner project of a connection, or "" when it has none.
func (o *DBOwners) ConnectionOwner(pluginName string, connectionID uint64) (string, errors.Error) {
	return o.firstName("project_name",
		dal.From("_devlake_connection_owners"),
		dal.Where("plugin_name = ? AND connection_id = ?", pluginName, connectionID),
	)
}

// OwnedConnections returns the ids of the plugin's connections owned by any of projects.
func (o *DBOwners) OwnedConnections(pluginName string, projects []string) ([]uint64, errors.Error) {
	if len(projects) == 0 {
		return nil, nil
	}
	var ids []uint64
	err := o.db.Pluck("connection_id", &ids,
		dal.From("_devlake_connection_owners"),
		dal.Where("plugin_name = ? AND project_name IN ?", pluginName, projects),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "look up the connections the projects own")
	}
	return ids, nil
}

// UsedConnections returns the ids of the plugin's connections that blueprints of any of projects use.
func (o *DBOwners) UsedConnections(pluginName string, projects []string) ([]uint64, errors.Error) {
	if len(projects) == 0 {
		return nil, nil
	}
	var ids []uint64
	err := o.db.Pluck("DISTINCT bc.connection_id", &ids,
		dal.From("_devlake_blueprint_connections bc"),
		dal.Join("JOIN _devlake_blueprints b ON b.id = bc.blueprint_id"),
		dal.Where("bc.plugin_name = ? AND b.project_name IN ?", pluginName, projects),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "look up the connections the projects use")
	}
	return ids, nil
}

// ConnectionOwners returns the owner project of every owned connection of the plugin, by connection id.
func (o *DBOwners) ConnectionOwners(pluginName string) (map[uint64]string, errors.Error) {
	var rows []models.ConnectionOwner
	if err := o.db.All(&rows, dal.Where("plugin_name = ?", pluginName)); err != nil {
		return nil, errors.Default.Wrap(err, "look up the owners of the plugin's connections")
	}
	owners := make(map[uint64]string, len(rows))
	for _, row := range rows {
		owners[row.ConnectionId] = row.ProjectName
	}
	return owners, nil
}

// BlueprintPlans returns the mode and the hand-written plans of blueprint id, or nil when there is no such blueprint.
func (o *DBOwners) BlueprintPlans(id uint64) (*BlueprintPlans, errors.Error) {
	var blueprint models.Blueprint
	if err := o.db.First(&blueprint, dal.Where("id = ?", id)); err != nil {
		if o.db.IsErrorNotFound(err) {
			return nil, nil
		}
		return nil, errors.Default.Wrap(err, "look up the blueprint's plans")
	}
	return &BlueprintPlans{Mode: blueprint.Mode, BeforePlan: blueprint.BeforePlan, AfterPlan: blueprint.AfterPlan}, nil
}

func (o *DBOwners) firstName(column string, clauses ...dal.Clause) (string, errors.Error) {
	var names []string
	if err := o.db.Pluck(column, &names, append(clauses, dal.Limit(1))...); err != nil {
		return "", errors.Default.Wrap(err, "look up the project of a request")
	}
	if len(names) == 0 {
		return "", nil
	}
	return names[0], nil
}
