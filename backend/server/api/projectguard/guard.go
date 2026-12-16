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

// Package projectguard holds the gin middleware that keeps Editors and Viewers inside their own projects and keeps
// Viewers from changing anything. API keys pass through unchanged: their allowed-path pattern already decides what
// they may call.
package projectguard

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/shared"
)

const (
	projectForbiddenMessage = "You do not have access to this project."
	roleForbiddenMessage    = "Your role does not allow this action."
	adminRequiredMessage    = "administrator role required"
	// maxPeekedBody is the most request body a guard reads to find a project name, blueprint id or connection list.
	maxPeekedBody = 4 << 20
)

// principals returns the signed-in user of a request. access.Service satisfies it.
type principals interface {
	CurrentPrincipal(c *gin.Context) (*access.Principal, errors.Error)
}

// projectAccess answers which projects a principal reaches. access.ProjectAccess satisfies it.
type projectAccess interface {
	CanAccessProject(principal *access.Principal, projectName string) (bool, errors.Error)
	AllowedProjects(principal *access.Principal) (names []string, all bool, err errors.Error)
}

// owners finds the project a blueprint, pipeline or task belongs to. It returns an empty name when the object does
// not exist or belongs to no project, which only admins may reach.
type owners interface {
	// StoredProjectName returns the name of a project as it is stored, or "" when there is no such project.
	StoredProjectName(name string) (string, errors.Error)
	BlueprintProject(id uint64) (string, errors.Error)
	PipelineProject(id uint64) (string, errors.Error)
	TaskProject(id uint64) (string, errors.Error)
	BlueprintConnections(id uint64) ([]Connection, errors.Error)
	// BlueprintScopes returns the data scopes blueprint id uses, over all its connections.
	BlueprintScopes(id uint64) ([]BlueprintScope, errors.Error)
	// BlueprintPlans returns nil when the blueprint does not exist.
	BlueprintPlans(id uint64) (*BlueprintPlans, errors.Error)
	// ConnectionProjects returns the names of the projects whose blueprints use the connection, with an empty name for
	// a blueprint that has no project.
	ConnectionProjects(pluginName string, connectionID uint64) ([]string, errors.Error)
	// PlanProjects returns the names of the projects whose hand-written plans run a task on the connection, with an
	// empty name for a blueprint that has no project.
	PlanProjects(pluginName string, connectionID uint64) ([]string, errors.Error)
	// ScopeProjects returns the names of the projects whose blueprints use any of the connection's data scopes, as the
	// projects are stored, with an empty name for a blueprint that has no project.
	ScopeProjects(pluginName string, connectionID uint64, scopeIDs []string) ([]string, errors.Error)
	// ConnectionOwner returns the owner project of a connection, or "" when it has none.
	ConnectionOwner(pluginName string, connectionID uint64) (string, errors.Error)
	// OwnedConnections returns the ids of the plugin's connections owned by any of projects.
	OwnedConnections(pluginName string, projects []string) ([]uint64, errors.Error)
	// UsedConnections returns the ids of the plugin's connections that blueprints of any of projects use.
	UsedConnections(pluginName string, projects []string) ([]uint64, errors.Error)
	// ConnectionOwners returns the owner project of every owned connection of the plugin, by connection id.
	ConnectionOwners(pluginName string) (map[uint64]string, errors.Error)
}

var (
	_ principals    = (*access.Service)(nil)
	_ projectAccess = (*access.ProjectAccess)(nil)
)

// Connection names a data connection of a blueprint.
type Connection struct {
	PluginName   string
	ConnectionId uint64
}

// BlueprintScope names a data scope that a blueprint uses.
type BlueprintScope struct {
	Connection
	ScopeId string
}

// BlueprintPlans holds what decides which tasks a blueprint runs besides those made from its connections: its mode,
// and the plans run before and after them. An ADVANCED blueprint runs only its hand-written plan.
type BlueprintPlans struct {
	Mode       string
	BeforePlan models.PipelinePlan
	AfterPlan  models.PipelinePlan
}

// Roles builds the middleware that depends on the caller's role only. It holds no state besides its collaborator and
// is safe for concurrent use.
type Roles struct {
	principals principals
}

// NewRoles returns the role middleware. p must not be nil.
func NewRoles(p principals) (*Roles, errors.Error) {
	if p == nil {
		return nil, errors.Default.New("role guard: nil dependency")
	}
	return &Roles{principals: p}, nil
}

// Guard adds the project checks to Roles.
type Guard struct {
	*Roles
	projects projectAccess
	owners   owners
}

// New returns a Guard. None of the collaborators may be nil.
func New(p principals, a projectAccess, o owners) (*Guard, errors.Error) {
	roles, err := NewRoles(p)
	if err != nil {
		return nil, err
	}
	if a == nil || o == nil {
		return nil, errors.Default.New("project guard: nil dependency")
	}
	return &Guard{Roles: roles, projects: a, owners: o}, nil
}

// viaAPIKey reports whether a REST API key authenticated the request.
func viaAPIKey(c *gin.Context) bool {
	_, ok := shared.GetRestAuthUser(c.Request)
	return ok
}

// principal returns the session user, or aborts the request and returns false. A request with no session gets 401;
// a failure to check the session is answered as that failure, not as a missing sign-in.
func (g *Roles) principal(c *gin.Context) (*access.Principal, bool) {
	principal, err := g.principals.CurrentPrincipal(c)
	if err == nil {
		return principal, true
	}
	if err.GetType() == errors.Unauthorized {
		abort(c, http.StatusUnauthorized, "authentication is required", "")
	} else {
		unavailable(c, err)
	}
	return nil, false
}

// abort ends the request with the error body every API client reads: success, message and an optional code.
func abort(c *gin.Context, status int, message, code string) {
	body := gin.H{"success": false, "message": message}
	if code != "" {
		body["code"] = code
	}
	c.AbortWithStatusJSON(status, body)
}

func forbidProject(c *gin.Context) {
	abort(c, http.StatusForbidden, projectForbiddenMessage, access.ErrCodeProjectForbidden)
}

func forbidRole(c *gin.Context) {
	abort(c, http.StatusForbidden, roleForbiddenMessage, access.ErrCodeRoleForbidden)
}

func unavailable(c *gin.Context, err errors.Error) {
	shared.ApiOutputError(c, err)
	c.Abort()
}

// Writers admits admins and editors. Viewers get 403 ROLE_FORBIDDEN.
func (g *Roles) Writers() gin.HandlerFunc {
	return func(c *gin.Context) {
		if viaAPIKey(c) {
			c.Next()
			return
		}
		principal, ok := g.principal(c)
		if !ok {
			return
		}
		if !principal.CanWrite() {
			forbidRole(c)
			return
		}
		c.Next()
	}
}

// Admins admits customer admins and API keys. Use it on an admin-only route that an API key may call too.
func (g *Roles) Admins() gin.HandlerFunc {
	return func(c *gin.Context) {
		if viaAPIKey(c) {
			c.Next()
			return
		}
		principal, ok := g.principal(c)
		if !ok {
			return
		}
		if !principal.IsAdmin() {
			abort(c, http.StatusForbidden, adminRequiredMessage, access.ErrCodeRoleForbidden)
			return
		}
		c.Next()
	}
}

// Scope stores the projects a list route may show. Admins and API keys see every project. A list route without it
// shows nothing (see shared.GetProjectScope).
func (g *Guard) Scope() gin.HandlerFunc {
	return func(c *gin.Context) {
		if viaAPIKey(c) {
			shared.SetProjectScope(c, shared.AllProjects())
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
		shared.SetProjectScope(c, shared.ProjectScope{All: all, Names: names})
		c.Next()
	}
}

// Resolver finds the project a request is about. It returns an empty name when the request names no project.
type Resolver func(c *gin.Context) (string, errors.Error)

// Project admits a request when the caller reaches the project that find returns. A request that names no project,
// or a project the caller cannot reach, gets 403 PROJECT_FORBIDDEN; a project that does not exist is answered the
// same way, so names cannot be guessed. Admins pass whatever find returns.
func (g *Guard) Project(find Resolver) gin.HandlerFunc {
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
		name, err := find(c)
		if err != nil {
			unavailable(c, err)
			return
		}
		allowed, err := g.projects.CanAccessProject(principal, name)
		if err != nil {
			unavailable(c, err)
			return
		}
		if !allowed {
			forbidProject(c)
			return
		}
		c.Next()
	}
}

// ProjectByName is Project(ByName(param)), for routes whose URL parameter param names the project.
func (g *Guard) ProjectByName(param string) gin.HandlerFunc {
	return g.Project(ByName(param))
}

// ProjectsInBody admits a request when the caller reaches every project named in field, a list of project names in
// the JSON body. The field is matched ignoring case, as the handlers' decoder does. An empty or missing list names no
// project and passes. A body that is not JSON gets 400. Admins and API keys are not checked.
func (g *Guard) ProjectsInBody(field string) gin.HandlerFunc {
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
		names, readErr := projectNamesIn(c, field)
		if readErr != nil {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		for _, name := range names {
			allowed, err := g.projects.CanAccessProject(principal, name)
			if err != nil {
				unavailable(c, err)
				return
			}
			if !allowed {
				forbidProject(c)
				return
			}
		}
		c.Next()
	}
}
