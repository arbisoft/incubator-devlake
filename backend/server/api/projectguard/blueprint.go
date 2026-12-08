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

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"github.com/apache/incubator-devlake/server/api/access"
)

const (
	// webhookPlugin is the plugin name of webhook connections.
	webhookPlugin = "webhook"
	// CodeWebhookLimit is the error code of an Editor adding a webhook to a project that has one.
	CodeWebhookLimit      = "WEBHOOK_LIMIT"
	webhookLimitMessage   = "A project can take a new webhook only while it has none."
	projectMovedForbidden = "You cannot move a blueprint to a project you do not have access to."
	bodyNotJSONMessage    = "The request body must be a JSON object of at most 4 MiB."
)

// BlueprintPatch limits what an Editor may change when it patches the blueprint whose id is in the URL parameter
// param. The blueprint can't be moved to a project the Editor can't reach, and a webhook can be added only while the
// blueprint has none. Admins and API keys are not limited.
func (g *Guard) BlueprintPatch(param string) gin.HandlerFunc {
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
		var body struct {
			ProjectName *string `json:"projectName"`
			Connections *[]struct {
				PluginName   string `json:"pluginName"`
				ConnectionId uint64 `json:"connectionId"`
			} `json:"connections"`
		}
		// The handler binds by Content-Type, so a YAML or TOML body would reach it unread by this check. Only JSON
		// that this guard has read whole goes through.
		if c.ContentType() != binding.MIMEJSON {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		if err := peekJSON(c, &body); err != nil {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		id, found := parseID(c.Param(param))
		if !found {
			c.Next()
			return
		}
		if body.ProjectName != nil {
			current, err := g.owners.BlueprintProject(id)
			if err != nil {
				unavailable(c, err)
				return
			}
			if *body.ProjectName != current {
				allowed, accessErr := g.projects.CanAccessProject(principal, *body.ProjectName)
				if accessErr != nil {
					unavailable(c, accessErr)
					return
				}
				if !allowed {
					abort(c, http.StatusForbidden, projectMovedForbidden, access.ErrCodeProjectForbidden)
					return
				}
			}
		}
		if body.Connections != nil {
			existing, err := g.owners.BlueprintConnections(id)
			if err != nil {
				unavailable(c, err)
				return
			}
			known := make(map[Connection]bool, len(existing))
			webhooks := 0
			for _, connection := range existing {
				known[connection] = true
				if connection.PluginName == webhookPlugin {
					webhooks++
				}
			}
			added := 0
			for _, requested := range *body.Connections {
				connection := Connection{PluginName: requested.PluginName, ConnectionId: requested.ConnectionId}
				if connection.PluginName == webhookPlugin && !known[connection] {
					known[connection] = true
					added++
				}
			}
			if added > 0 && webhooks+added > 1 {
				abort(c, http.StatusForbidden, webhookLimitMessage, CodeWebhookLimit)
				return
			}
		}
		c.Next()
	}
}
