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
	goerrors "errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/server/api/access"
)

const (
	scopeForbiddenMessage = "This data scope is used by a project you do not have access to."
	badScopeRequest       = "The request does not name its data scopes."
)

// ScopeFinder finds the connection and the data scopes a request puts or patches. A scope that the request names but
// that no blueprint uses yet is not a problem, so it may name new scopes.
type ScopeFinder func(c *gin.Context) (connectionID uint64, scopeIDs []string, err error)

// LookupFailure is a ScopeFinder error that is the server's fault, not the request's. The guard answers it as Err.
type LookupFailure struct{ Err errors.Error }

// Error returns the message of Err.
func (f LookupFailure) Error() string { return f.Err.Error() }

// Scopes admits a request that changes data scopes of a pluginName connection when the caller reaches every project
// whose blueprint uses one of them, because a change of a scope reaches all those projects. A scope that no blueprint
// uses is free for any writer. A request whose scopes can't be found gets 400, or the answer for the cause of a
// LookupFailure. Admins and API keys are not checked.
func (g *Guard) Scopes(pluginName string, find ScopeFinder) gin.HandlerFunc {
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
		connectionID, scopeIDs, findErr := find(c)
		var failure LookupFailure
		if goerrors.As(findErr, &failure) {
			unavailable(c, failure.Err)
			return
		}
		if findErr != nil {
			abort(c, http.StatusBadRequest, badScopeRequest, "")
			return
		}
		users, err := g.owners.ScopeProjects(pluginName, connectionID, scopeIDs)
		if err != nil {
			unavailable(c, err)
			return
		}
		for _, name := range users {
			allowed, accessErr := g.projects.CanAccessProject(principal, name)
			if accessErr != nil {
				unavailable(c, accessErr)
				return
			}
			if !allowed {
				abort(c, http.StatusForbidden, scopeForbiddenMessage, access.ErrCodeProjectForbidden)
				return
			}
		}
		c.Next()
	}
}
