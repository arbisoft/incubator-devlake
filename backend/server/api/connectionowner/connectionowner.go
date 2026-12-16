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

// Package connectionowner holds the admin API of the owner project of a data connection. The router puts the admin
// check in front of it.
package connectionowner

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/server/api/shared"
	"github.com/apache/incubator-devlake/server/services"
)

// claudeOtelPlugin places each connection in many projects itself, so it takes no owner.
const claudeOtelPlugin = "claude_otel"

// Store keeps the owner project of connections.
type Store interface {
	// GetConnectionOwner returns the owner project, or "" when there is none.
	GetConnectionOwner(pluginName string, connectionID uint64) (string, errors.Error)
	// SetConnectionOwner saves the owner. An empty projectName removes it, and an unknown project is errors.BadInput.
	SetConnectionOwner(pluginName string, connectionID uint64, projectName string) errors.Error
}

// ServiceStore is the Store of the services package.
type ServiceStore struct{}

var _ Store = ServiceStore{}

// GetConnectionOwner calls services.GetConnectionOwner.
func (ServiceStore) GetConnectionOwner(pluginName string, connectionID uint64) (string, errors.Error) {
	return services.GetConnectionOwner(pluginName, connectionID)
}

// SetConnectionOwner calls services.SetConnectionOwner.
func (ServiceStore) SetConnectionOwner(pluginName string, connectionID uint64, projectName string) errors.Error {
	return services.SetConnectionOwner(pluginName, connectionID, projectName)
}

// Lookup reports whether a plugin has a connection. An unknown plugin has none.
type Lookup func(pluginName string, connectionID uint64) (bool, errors.Error)

// Owner is the request body of Put and the answer of Get and Put.
type Owner struct {
	// ProjectName is the owner project, or "" for none. A request must have the field.
	ProjectName *string `json:"projectName" example:"my-project"`
}

// Handlers serves the owner of a connection.
type Handlers struct {
	store  Store
	exists Lookup
}

// NewHandlers returns the handlers. Neither dependency may be nil.
func NewHandlers(store Store, exists Lookup) (*Handlers, errors.Error) {
	if store == nil || exists == nil {
		return nil, errors.Default.New("connection owner handlers: nil dependency")
	}
	return &Handlers{store: store, exists: exists}, nil
}

// Get answers the owner project of a connection.
// @Summary Get the owner project of a connection
// @Description projectName is "" when the connection has no owner. Admins and API keys only.
// @Tags framework/connection-owners
// @Produce json
// @Param plugin path string true "plugin name"
// @Param connectionId path int true "connection id"
// @Success 200 {object} Owner
// @Failure 401 {object} shared.ApiBody "Unauthorized"
// @Failure 403 {object} shared.ApiBody "Forbidden"
// @Failure 404 {object} shared.ApiBody "No such connection"
// @Failure 500 {object} shared.ApiBody "Internal Error"
// @Router /connection-owners/{plugin}/{connectionId} [get]
func (h *Handlers) Get(c *gin.Context) {
	pluginName, id, ok := h.connection(c)
	if !ok {
		return
	}
	h.answer(c, pluginName, id)
}

// Put sets or clears the owner project of a connection.
// @Summary Set the owner project of a connection
// @Description An empty projectName removes the owner. Signed-in admins only: an API key gets 403.
// @Tags framework/connection-owners
// @Accept json
// @Produce json
// @Param plugin path string true "plugin name"
// @Param connectionId path int true "connection id"
// @Param body body Owner true "the new owner"
// @Success 200 {object} Owner
// @Failure 400 {object} shared.ApiBody "Unknown project, missing projectName or a claude_otel connection"
// @Failure 401 {object} shared.ApiBody "Unauthorized"
// @Failure 403 {object} shared.ApiBody "Forbidden"
// @Failure 404 {object} shared.ApiBody "No such connection"
// @Failure 500 {object} shared.ApiBody "Internal Error"
// @Router /connection-owners/{plugin}/{connectionId} [put]
func (h *Handlers) Put(c *gin.Context) {
	if c.Param("plugin") == claudeOtelPlugin {
		shared.ApiOutputError(c, errors.BadInput.New("claude_otel connections take no owner project"))
		return
	}
	var body Owner
	if err := c.ShouldBindJSON(&body); err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, shared.BadRequestBody))
		return
	}
	if body.ProjectName == nil {
		shared.ApiOutputError(c, errors.BadInput.New("projectName is required"))
		return
	}
	pluginName, id, ok := h.connection(c)
	if !ok {
		return
	}
	if err := h.store.SetConnectionOwner(pluginName, id, *body.ProjectName); err != nil {
		shared.ApiOutputError(c, err)
		return
	}
	// read back, so the answer has the project's stored name
	h.answer(c, pluginName, id)
}

// connection returns the connection the URL names. It answers 404 and returns false when there is none.
func (h *Handlers) connection(c *gin.Context) (string, uint64, bool) {
	pluginName := c.Param("plugin")
	id, parseErr := strconv.ParseUint(c.Param("connectionId"), 10, 64)
	found := false
	if parseErr == nil {
		var err errors.Error
		if found, err = h.exists(pluginName, id); err != nil {
			shared.ApiOutputError(c, err)
			return "", 0, false
		}
	}
	if !found {
		shared.ApiOutputError(c, errors.NotFound.New("connection not found"))
		return "", 0, false
	}
	return pluginName, id, true
}

func (h *Handlers) answer(c *gin.Context, pluginName string, connectionID uint64) {
	name, err := h.store.GetConnectionOwner(pluginName, connectionID)
	if err != nil {
		shared.ApiOutputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, Owner{ProjectName: &name}, http.StatusOK)
}
