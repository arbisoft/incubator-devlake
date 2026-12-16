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

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/server/services"
)

const (
	// claudeOtelPlugin places each connection in many projects itself, so its connections have no owner project.
	claudeOtelPlugin = "claude_otel"
	// ownerField is the body field of a new connection that names its owner project.
	ownerField = "projectName"
)

// connectionOwnerStore keeps the owner project of connections.
type connectionOwnerStore interface {
	// FindProjectName returns the stored name of a project, or errors.BadInput when there is none.
	FindProjectName(name string) (string, errors.Error)
	// SetConnectionOwner saves the owner of a connection. An empty projectName removes it.
	SetConnectionOwner(pluginName string, connectionID uint64, projectName string) errors.Error
}

// serviceOwners is the connectionOwnerStore of the services package.
type serviceOwners struct{}

var _ connectionOwnerStore = serviceOwners{}

func (serviceOwners) FindProjectName(name string) (string, errors.Error) {
	return services.FindProjectName(name)
}

func (serviceOwners) SetConnectionOwner(pluginName string, connectionID uint64, projectName string) errors.Error {
	return services.SetConnectionOwner(pluginName, connectionID, projectName)
}

// removeConnection deletes a stored connection through its plugin.
type removeConnection func(pluginName string, connectionID uint64) errors.Error

// connectionOwners records who owns a connection as the plugins create and delete them. A nil *connectionOwners does
// nothing, so tests can leave it out.
type connectionOwners struct {
	store  connectionOwnerStore
	logger log.Logger
	remove removeConnection
}

// newConnectionOwners returns the hook. No dependency may be nil.
func newConnectionOwners(store connectionOwnerStore, logger log.Logger, remove removeConnection) (*connectionOwners, errors.Error) {
	if store == nil || logger == nil || remove == nil {
		return nil, errors.Default.New("connection owners: nil dependency")
	}
	return &connectionOwners{store: store, logger: logger, remove: remove}, nil
}

// before runs ahead of the plugin handler. For a new connection it takes projectName out of the body, so that the
// plugin never sees it, and returns the owner to save, or "" for none. An unknown project is refused here, before
// the connection is made.
func (o *connectionOwners) before(pluginName, resourcePath, method string, input *plugin.ApiResourceInput) (string, errors.Error) {
	if o == nil || !createsConnection(pluginName, resourcePath, method) {
		return "", nil
	}
	var name string
	// the guard reads the field ignoring case, so it is taken out in every case
	for key, value := range input.Body {
		if !strings.EqualFold(key, ownerField) {
			continue
		}
		delete(input.Body, key)
		if value == nil {
			continue
		}
		text, ok := value.(string)
		if !ok {
			return "", errors.BadInput.New("projectName must be a string")
		}
		name = text
	}
	if name == "" {
		return "", nil
	}
	return o.store.FindProjectName(name)
}

// after runs when the plugin handler succeeded. It saves the owner of a new connection, and removes that of a deleted
// one. When the owner of a new connection can't be saved, the connection is removed again and the call is an error.
func (o *connectionOwners) after(pluginName, resourcePath, method, owner string, input *plugin.ApiResourceInput, output *plugin.ApiResourceOutput) errors.Error {
	if o == nil || pluginName == claudeOtelPlugin || (output != nil && output.Status >= http.StatusMultipleChoices) {
		return nil
	}
	switch {
	case createsConnection(pluginName, resourcePath, method):
		id, err := createdID(output)
		if err != nil {
			return errors.Internal.Wrap(err, fmt.Sprintf("read the id of the new %s connection", pluginName))
		}
		// an empty owner also clears a row left by an earlier connection with this id
		if err := o.store.SetConnectionOwner(pluginName, id, owner); err != nil {
			// without its owner only admins would see the connection, and its name would block a second try
			if removeErr := o.remove(pluginName, id); removeErr != nil {
				o.logger.Error(removeErr, "remove %s connection %d, whose owner could not be saved", pluginName, id)
			}
			return errors.Internal.Wrap(err, fmt.Sprintf("save the owner of %s connection %d", pluginName, id))
		}
	case method == http.MethodDelete && resourcePath == connectionResource:
		id, parseErr := strconv.ParseUint(input.Params[connectionIDParam], 10, 64)
		if parseErr != nil {
			return nil
		}
		// the connection is gone already, so a failure only leaves a row behind
		if err := o.store.SetConnectionOwner(pluginName, id, ""); err != nil {
			o.logger.Error(err, "remove the owner of %s connection %d", pluginName, id)
		}
	}
	return nil
}

func createsConnection(pluginName, resourcePath, method string) bool {
	return pluginName != claudeOtelPlugin && method == http.MethodPost && resourcePath == connectionsResource
}

// createdID reads the id of the connection a plugin answers with.
func createdID(output *plugin.ApiResourceOutput) (uint64, errors.Error) {
	if output == nil || output.Body == nil {
		return 0, errors.Default.New("the plugin answered no connection")
	}
	raw, err := json.Marshal(output.Body)
	if err != nil {
		return 0, errors.Default.Wrap(err, "encode the connection")
	}
	var created struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		return 0, errors.Default.Wrap(err, "decode the connection")
	}
	if created.ID == 0 {
		return 0, errors.Default.New("the connection has no id")
	}
	return created.ID, nil
}
