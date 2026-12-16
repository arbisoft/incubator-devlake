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
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/shared"
)

const (
	// connectionNotFoundMessage is what the plugins answer for a missing connection, so that a connection the caller
	// cannot reach looks the same and ids can't be probed.
	connectionNotFoundMessage = "connection not found"
	// CodeConnectionProjectRequired is the error code of a non-admin creating a connection for no project.
	CodeConnectionProjectRequired = "CONNECTION_PROJECT_REQUIRED"
	connectionProjectMessage      = "Choose the project this connection is for."
)

// ConnectionNotFound ends the request as for a connection that does not exist.
func ConnectionNotFound(c *gin.Context) {
	abort(c, http.StatusNotFound, connectionNotFoundMessage, "")
}

// ConnectionOwner admits a request on a pluginName connection when the caller reaches the project that owns it. A
// connection with no owner, one owned by a project the caller cannot reach and an id that is not a number all get
// 404. Admins and API keys are not checked. param is the URL parameter that holds the connection id.
func (g *Guard) ConnectionOwner(pluginName, param string) gin.HandlerFunc {
	return g.connectionCheck(pluginName, param, g.reachesOwner)
}

// ConnectionUser admits a request on a pluginName connection when the caller reaches the project that owns it or a
// project whose blueprint uses it. Everyone else gets 404, as from ConnectionOwner. Put it only on routes that a project
// sharing the connection may call: reading it, browsing its source, and its data scopes and scope configs.
func (g *Guard) ConnectionUser(pluginName, param string) gin.HandlerFunc {
	return g.connectionCheck(pluginName, param, g.reachesConnection)
}

// reachesConnection reports whether the principal reaches the owner project of the connection or a project that uses it.
func (g *Guard) reachesConnection(principal *access.Principal, pluginName string, connectionID uint64) (bool, errors.Error) {
	reached, err := g.reachesOwner(principal, pluginName, connectionID)
	if err != nil || reached {
		return reached, err
	}
	users, err := g.owners.ConnectionProjects(pluginName, connectionID)
	if err != nil {
		return false, err
	}
	for _, name := range users {
		if name == "" {
			// a blueprint with no project gives nobody access
			continue
		}
		allowed, err := g.projects.CanAccessProject(principal, name)
		if err != nil || allowed {
			return allowed, err
		}
	}
	return false, nil
}

// connectionCheck admits a request on a pluginName connection for which reaches is true, and answers 404 otherwise.
func (g *Guard) connectionCheck(pluginName, param string, reaches func(*access.Principal, string, uint64) (bool, errors.Error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if viaAPIKey(c) {
			c.Next()
			return
		}
		principal, ok := g.principal(c)
		if !ok {
			return
		}
		if principal.IsAdmin() {
			c.Next()
			return
		}
		id, found := parseID(c.Param(param))
		if !found {
			ConnectionNotFound(c)
			return
		}
		reached, err := reaches(principal, pluginName, id)
		if err != nil {
			unavailable(c, err)
			return
		}
		if !reached {
			ConnectionNotFound(c)
			return
		}
		c.Next()
	}
}

// ReachedConnectionScope stores the pluginName connections a route may show: every one for admins and API keys, and
// otherwise those the caller's projects own or use. See shared.GetConnectionScope.
func (g *Guard) ReachedConnectionScope(pluginName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if viaAPIKey(c) {
			shared.SetConnectionScope(c, shared.ConnectionScope{All: true})
			c.Next()
			return
		}
		principal, ok := g.principal(c)
		if !ok {
			return
		}
		names, all, err := g.projects.AllowedProjects(principal)
		if err != nil {
			unavailable(c, err)
			return
		}
		scope := shared.ConnectionScope{All: all}
		if !all {
			owned, err := g.owners.OwnedConnections(pluginName, names)
			if err != nil {
				unavailable(c, err)
				return
			}
			used, err := g.owners.UsedConnections(pluginName, names)
			if err != nil {
				unavailable(c, err)
				return
			}
			scope.IDs = make(map[uint64]bool, len(owned)+len(used))
			scope.Owned = make(map[uint64]bool, len(owned))
			for _, id := range owned {
				scope.IDs[id], scope.Owned[id] = true, true
			}
			for _, id := range used {
				scope.IDs[id] = true
			}
		}
		shared.SetConnectionScope(c, scope)
		c.Next()
	}
}

// CreateConnection admits a non-admin creating a connection only for a project they reach, named by the projectName
// field of the JSON body. A missing or empty name gets 400 CONNECTION_PROJECT_REQUIRED, and a project the caller
// cannot reach 403 PROJECT_FORBIDDEN. A webhook comes with an API key that never expires, so a project that owns a
// webhook already gets 403 WEBHOOK_LIMIT for another. Admins and API keys are not checked: they may create a connection
// that no project owns, and any number of webhooks.
func (g *Guard) CreateConnection(pluginName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if viaAPIKey(c) {
			c.Next()
			return
		}
		principal, ok := g.principal(c)
		if !ok {
			return
		}
		if principal.IsAdmin() {
			c.Next()
			return
		}
		// a multipart body would reach the handler unread by this check
		if c.ContentType() != binding.MIMEJSON {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		raw, readErr := peekBody(c)
		if readErr != nil {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		var body struct {
			ProjectName string `json:"projectName"`
		}
		if strings.TrimSpace(string(raw)) != "" && decodePeeked(raw, &body) != nil {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		if body.ProjectName == "" {
			abort(c, http.StatusBadRequest, connectionProjectMessage, CodeConnectionProjectRequired)
			return
		}
		allowed, err := g.projects.CanAccessProject(principal, body.ProjectName)
		if err != nil {
			unavailable(c, err)
			return
		}
		if !allowed {
			forbidProject(c)
			return
		}
		if pluginName == webhookPlugin && !g.mayOwnNewWebhook(c, body.ProjectName) {
			return
		}
		c.Next()
	}
}

// mayOwnNewWebhook reports whether the project owns no webhook yet. It ends the request when it does, or when that
// can't be looked up. Owners are stored under the project's stored name, so that name is looked up.
func (g *Guard) mayOwnNewWebhook(c *gin.Context, project string) bool {
	stored, err := g.owners.StoredProjectName(project)
	if err != nil {
		unavailable(c, err)
		return false
	}
	owned, err := g.owners.OwnedConnections(webhookPlugin, []string{stored})
	if err != nil {
		unavailable(c, err)
		return false
	}
	if len(owned) > 0 {
		abort(c, http.StatusForbidden, webhookLimitMessage, CodeWebhookLimit)
		return false
	}
	return true
}

// reachesOwner reports whether the connection has an owner project and the principal reaches it.
func (g *Guard) reachesOwner(principal *access.Principal, pluginName string, connectionID uint64) (bool, errors.Error) {
	owner, err := g.owners.ConnectionOwner(pluginName, connectionID)
	if err != nil || owner == "" {
		return false, err
	}
	return g.projects.CanAccessProject(principal, owner)
}

// ConnectionOwners returns the owner project of every owned connection of the plugin, by connection id. It checks no
// caller, so give a name only to one who may see its connection.
func (g *Guard) ConnectionOwners(pluginName string) (map[uint64]string, errors.Error) {
	return g.owners.ConnectionOwners(pluginName)
}
