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

package services

import (
	"fmt"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
)

// FindProjectName returns the stored name of the project called name. A name with no project is errors.BadInput.
func FindProjectName(name string) (string, errors.Error) {
	project, err := getProjectByName(db, name)
	if err != nil {
		if err.GetType() == errors.NotFound {
			return "", errors.BadInput.New(fmt.Sprintf("project not found: %s", name))
		}
		return "", err
	}
	return project.Name, nil
}

// SetConnectionOwner makes projectName the owner of a connection. An empty projectName leaves the connection with no
// owner, and a name with no project is errors.BadInput.
func SetConnectionOwner(pluginName string, connectionID uint64, projectName string) errors.Error {
	if projectName == "" {
		return DeleteConnectionOwner(pluginName, connectionID)
	}
	name, err := FindProjectName(projectName)
	if err != nil {
		return err
	}
	owner := &models.ConnectionOwner{PluginName: pluginName, ConnectionId: connectionID, ProjectName: name}
	if err := db.CreateOrUpdate(owner); err != nil {
		return errors.Default.Wrap(err, "save the owner of a connection")
	}
	return nil
}

// GetConnectionOwner returns the owner project of a connection, or "" when it has none.
func GetConnectionOwner(pluginName string, connectionID uint64) (string, errors.Error) {
	owner := &models.ConnectionOwner{}
	err := db.First(owner, dal.Where("plugin_name = ? AND connection_id = ?", pluginName, connectionID))
	if err != nil {
		if db.IsErrorNotFound(err) {
			return "", nil
		}
		return "", errors.Default.Wrap(err, "look up the owner of a connection")
	}
	return owner.ProjectName, nil
}

// DeleteConnectionOwner leaves a connection with no owner. A connection that has none is not an error.
func DeleteConnectionOwner(pluginName string, connectionID uint64) errors.Error {
	err := db.Delete(&models.ConnectionOwner{}, dal.Where("plugin_name = ? AND connection_id = ?", pluginName, connectionID))
	if err != nil {
		return errors.Default.Wrap(err, "delete the owner of a connection")
	}
	return nil
}
