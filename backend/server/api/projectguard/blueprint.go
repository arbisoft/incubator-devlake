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
	"bytes"
	"encoding/json"
	goerrors "errors"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/server/api/access"
)

const (
	// webhookPlugin is the plugin name of webhook connections.
	webhookPlugin = "webhook"
	// claudeOtelPlugin places each connection in many projects itself, so its connections have no owner project.
	claudeOtelPlugin = "claude_otel"
	// CodeConnectionNotInProject is the error code of an Editor adding a connection that the blueprint's project does
	// not own, or a data scope of one.
	CodeConnectionNotInProject    = "CONNECTION_NOT_IN_PROJECT"
	connectionNotInProjectMessage = "You can add only connections that belong to this project, and only data scopes of those connections."
	// CodeWebhookLimit is the error code of an Editor adding a webhook to a project that has one.
	CodeWebhookLimit      = "WEBHOOK_LIMIT"
	webhookLimitMessage   = "A project can take a new webhook only while it has none."
	projectMovedForbidden = "You cannot move a blueprint to a project you do not have access to."
	bodyNotJSONMessage    = "The request body must be a JSON object of at most 4 MiB."
	scopeIDTypeMessage    = "scopeId must be a string or a number."
	// CodeAdvancedBlueprint is the error code of an Editor creating or changing an ADVANCED blueprint, whose plan can
	// run any task on any connection.
	CodeAdvancedBlueprint = "ADVANCED_BLUEPRINT_ADMIN_ONLY"
	advancedMessage       = "Only an administrator can create or change an advanced-mode blueprint."
	// CodePlanAdminOnly is the error code of an Editor setting a blueprint's beforePlan or afterPlan.
	CodePlanAdminOnly = "PLAN_ADMIN_ONLY"
	planMessage       = "Only an administrator can change the plans run before and after a blueprint."
)

// errScopeIDType reports a scopeId in a blueprint body that is neither a string nor a number.
var errScopeIDType = goerrors.New("scopeId must be a string or a number")

// scopeID is the id of a data scope in a blueprint body. The PATCH handler decodes the body weakly: a number becomes its
// decimal text and null the empty string, so both are read the same way here.
type scopeID string

// UnmarshalJSON reads a string, a number or null.
func (s *scopeID) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if bytes.Equal(raw, []byte("null")) {
		*s = ""
		return nil
	}
	if len(raw) > 0 && raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		*s = scopeID(text)
		return nil
	}
	number, err := strconv.ParseFloat(string(raw), 64)
	if err != nil {
		return errScopeIDType
	}
	// as mapstructure writes a float64 into a string field
	*s = scopeID(strconv.FormatFloat(number, 'f', -1, 64))
	return nil
}

// refuseBody ends a request whose blueprint body can't be read, and says so when only a scope id has the wrong type.
func refuseBody(c *gin.Context, err error) {
	if goerrors.Is(err, errScopeIDType) {
		abort(c, http.StatusBadRequest, scopeIDTypeMessage, "")
		return
	}
	abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
}

// handWrittenPlans is the part of a blueprint body that can name any task on any connection. The plans are raw, not
// pointers, so that a JSON null, which makes the handler clear the field, is told apart from a missing field.
type handWrittenPlans struct {
	Mode       *string         `json:"mode"`
	BeforePlan json.RawMessage `json:"beforePlan"`
	AfterPlan  json.RawMessage `json:"afterPlan"`
}

// requestedConnection is a connection named in the connections list of a blueprint body.
type requestedConnection struct {
	PluginName   string `json:"pluginName"`
	ConnectionId uint64 `json:"connectionId"`
	Scopes       []struct {
		ScopeId scopeID `json:"scopeId"`
	} `json:"scopes"`
}

func (r requestedConnection) connection() Connection {
	return Connection{PluginName: r.PluginName, ConnectionId: r.ConnectionId}
}

// withNewScopes returns the connections in requested that the blueprint already has, as listed in existing, and that
// name a data scope it does not have yet, as listed in stored. A connection listed twice is returned once.
func withNewScopes(requested []requestedConnection, existing []Connection, stored []BlueprintScope) []Connection {
	attached := make(map[Connection]bool, len(existing))
	for _, connection := range existing {
		attached[connection] = true
	}
	has := make(map[BlueprintScope]bool, len(stored))
	for _, scope := range stored {
		has[scope] = true
	}
	var grown []Connection
	for _, item := range requested {
		connection := item.connection()
		if !attached[connection] {
			continue
		}
		for _, scope := range item.Scopes {
			if !has[BlueprintScope{Connection: connection, ScopeId: string(scope.ScopeId)}] {
				grown = append(grown, connection)
				// one new scope is enough to check the owner, and only once
				attached[connection] = false
				break
			}
		}
	}
	return grown
}

// distinctWebhooks counts the different webhook connections in a list of connections.
func distinctWebhooks(connections []requestedConnection) int {
	seen := make(map[uint64]bool)
	for _, connection := range connections {
		if connection.PluginName == webhookPlugin {
			seen[connection.ConnectionId] = true
		}
	}
	return len(seen)
}

// BlueprintCreate keeps Editors to NORMAL blueprints, whose plan is made from the project's own connections: no
// ADVANCED mode, no beforePlan or afterPlan, at most one webhook, and only connections that the blueprint's project
// owns. Admins and API keys are not limited. Put it after the project check.
func (g *Guard) BlueprintCreate() gin.HandlerFunc {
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
			handWrittenPlans
			ProjectName string                `json:"projectName"`
			Connections []requestedConnection `json:"connections"`
		}
		if c.ContentType() != binding.MIMEJSON {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		if err := peekJSON(c, &body); err != nil {
			refuseBody(c, err)
			return
		}
		if body.Mode != nil && *body.Mode == models.BLUEPRINT_MODE_ADVANCED {
			abort(c, http.StatusForbidden, advancedMessage, CodeAdvancedBlueprint)
			return
		}
		if changesPlan(body.BeforePlan, nil) || changesPlan(body.AfterPlan, nil) {
			abort(c, http.StatusForbidden, planMessage, CodePlanAdminOnly)
			return
		}
		if distinctWebhooks(body.Connections) > 1 {
			abort(c, http.StatusForbidden, webhookLimitMessage, CodeWebhookLimit)
			return
		}
		added := make([]Connection, 0, len(body.Connections))
		for _, requested := range body.Connections {
			added = append(added, requested.connection())
		}
		if !g.ownsAll(c, body.ProjectName, added) {
			return
		}
		c.Next()
	}
}

// ownsAll reports whether project owns every connection in added, claude_otel aside. It ends the request when one is
// not owned or an owner can't be looked up.
func (g *Guard) ownsAll(c *gin.Context, project string, added []Connection) bool {
	for _, connection := range added {
		if connection.PluginName == claudeOtelPlugin {
			continue
		}
		owner, err := g.owners.ConnectionOwner(connection.PluginName, connection.ConnectionId)
		if err != nil {
			unavailable(c, err)
			return false
		}
		// names are compared as the database compares them, ignoring case
		if owner == "" || !strings.EqualFold(owner, project) {
			abort(c, http.StatusForbidden, connectionNotInProjectMessage, CodeConnectionNotInProject)
			return false
		}
	}
	return true
}

// changesPlan reports whether sent, a plan from a request body, differs from stored. A missing field changes
// nothing, and every empty form (null, [], [[]]) is the same plan. A plan that can't be compared counts as a change.
func changesPlan(sent json.RawMessage, stored models.PipelinePlan) bool {
	if len(sent) == 0 {
		return false
	}
	var got interface{}
	if err := json.Unmarshal(sent, &got); err != nil {
		return true
	}
	storedJSON, err := json.Marshal(stored)
	if err != nil {
		return true
	}
	var want interface{}
	if err := json.Unmarshal(storedJSON, &want); err != nil {
		return true
	}
	if planIsEmpty(got) && planIsEmpty(want) {
		return false
	}
	return !reflect.DeepEqual(got, want)
}

// planIsEmpty reports whether a decoded plan has no task: null, or a list of stages that are all null or empty.
func planIsEmpty(plan interface{}) bool {
	if plan == nil {
		return true
	}
	stages, ok := plan.([]interface{})
	if !ok {
		return false
	}
	for _, stage := range stages {
		if stage == nil {
			continue
		}
		tasks, ok := stage.([]interface{})
		if !ok || len(tasks) > 0 {
			return false
		}
	}
	return true
}

// BlueprintPatch limits what an Editor may change when it patches the blueprint whose id is in the URL parameter
// param. The blueprint can't be moved to a project the Editor can't reach, or out of its project with a null name,
// a webhook can be added only while the blueprint has none, and an added connection must be owned by the project the
// blueprint is in after the patch. Connections and data scopes it already has stay, but a connection the project does
// not own, which an admin attached, gets no new data scope: that would lock the owner's Editors out of the scope (see
// Scopes). An ADVANCED blueprint can't be changed at all, and the
// beforePlan and afterPlan of any blueprint stay as they are, because those plans can run any task on any connection.
// Admins and API keys are not limited.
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
			handWrittenPlans
			ProjectName json.RawMessage        `json:"projectName"`
			Connections *[]requestedConnection `json:"connections"`
		}
		// The handler binds by Content-Type, so a YAML or TOML body would reach it unread by this check. Only JSON
		// that this guard has read whole goes through.
		if c.ContentType() != binding.MIMEJSON {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		if err := peekJSON(c, &body); err != nil {
			refuseBody(c, err)
			return
		}
		id, found := parseID(c.Param(param))
		if !found {
			c.Next()
			return
		}
		plans, err := g.owners.BlueprintPlans(id)
		if err != nil {
			unavailable(c, err)
			return
		}
		if plans != nil {
			if plans.Mode == models.BLUEPRINT_MODE_ADVANCED {
				abort(c, http.StatusForbidden, advancedMessage, CodeAdvancedBlueprint)
				return
			}
			if changesPlan(body.BeforePlan, plans.BeforePlan) || changesPlan(body.AfterPlan, plans.AfterPlan) {
				abort(c, http.StatusForbidden, planMessage, CodePlanAdminOnly)
				return
			}
		}
		var movedTo *string
		if len(body.ProjectName) > 0 {
			// a null leaves the name empty, which is how the handler reads it
			var projectName string
			if json.Unmarshal(body.ProjectName, &projectName) != nil {
				abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
				return
			}
			current, err := g.owners.BlueprintProject(id)
			if err != nil {
				unavailable(c, err)
				return
			}
			if projectName != current {
				movedTo = &projectName
				allowed, accessErr := g.projects.CanAccessProject(principal, projectName)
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
			var added []Connection
			addedWebhooks := 0
			for _, requested := range *body.Connections {
				connection := requested.connection()
				if known[connection] {
					continue
				}
				known[connection] = true
				added = append(added, connection)
				if connection.PluginName == webhookPlugin {
					addedWebhooks++
				}
			}
			if addedWebhooks > 0 && webhooks+addedWebhooks > 1 {
				abort(c, http.StatusForbidden, webhookLimitMessage, CodeWebhookLimit)
				return
			}
			stored, err := g.owners.BlueprintScopes(id)
			if err != nil {
				unavailable(c, err)
				return
			}
			// a new data scope of a connection the project does not own is refused like the connection itself
			added = append(added, withNewScopes(*body.Connections, existing, stored)...)
			if len(added) > 0 {
				var project string
				if movedTo != nil {
					project = *movedTo
				} else if project, err = g.owners.BlueprintProject(id); err != nil {
					unavailable(c, err)
					return
				}
				if !g.ownsAll(c, project, added) {
					return
				}
			}
		}
		c.Next()
	}
}
