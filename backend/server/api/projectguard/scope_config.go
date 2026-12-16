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

	"github.com/apache/incubator-devlake/core/errors"
)

const (
	// CodeScopeConfigInOtherProject is the error code of changing a scope config that another project uses, on a
	// connection the caller's project does not own.
	CodeScopeConfigInOtherProject    = "SCOPE_CONFIG_IN_OTHER_PROJECT"
	scopeConfigInOtherProjectMessage = "Another project also uses this scope config. Ask an administrator to change it."
)

// ScopeConfigUsers finds the projects that use the scope config a request names, with an empty name for a blueprint that
// has no project. known is false when the plugin can't tell.
type ScopeConfigUsers func(c *gin.Context) (projects []string, known bool, err errors.Error)

// ScopeConfig admits a change of a scope config when the caller reaches the project that owns the connection, or every
// project that uses the config. A config whose users are not known is refused. Admins and API keys are not checked. param
// is the URL parameter that holds the connection id.
func (g *Guard) ScopeConfig(pluginName, param string, users ScopeConfigUsers) gin.HandlerFunc {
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
		owns, err := g.reachesOwner(principal, pluginName, id)
		if err != nil {
			unavailable(c, err)
			return
		}
		if owns {
			c.Next()
			return
		}
		names, known, err := users(c)
		if err != nil {
			// the plugin's own answer, for example 404 for a config of another connection
			unavailable(c, err)
			return
		}
		allowed := known
		for _, name := range names {
			if !allowed {
				break
			}
			if name == "" {
				// a blueprint with no project is an admin's
				allowed = false
				break
			}
			if allowed, err = g.projects.CanAccessProject(principal, name); err != nil {
				unavailable(c, err)
				return
			}
		}
		if !allowed {
			abort(c, http.StatusForbidden, scopeConfigInOtherProjectMessage, CodeScopeConfigInOtherProject)
			return
		}
		c.Next()
	}
}
