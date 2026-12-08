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

package integration

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/server/api/shared"
)

// RequireAPIKey admits only requests that RestAuthentication authenticated with a DevLake API key, that is, calls
// to /rest/... with "Authorization: Bearer <API key>". It keeps these routes closed to direct calls even when session
// authentication is turned off.
func RequireAPIKey() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, viaAPIKey := shared.GetRestAuthUser(c.Request); !viaAPIKey {
			abortWithoutAPIKey(c)
			return
		}
		c.Next()
	}
}

// RequireSession admits only a signed-in user's session. An API key is refused, because these routes act for the
// person who calls them.
func RequireSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, viaAPIKey := shared.GetRestAuthUser(c.Request); viaAPIKey {
			c.AbortWithStatusJSON(http.StatusForbidden, &shared.ApiBody{
				Success: false,
				Message: "a signed-in user is required: this route does not accept API keys",
			})
			return
		}
		c.Next()
	}
}

// scopeProbes are paths a key that names its routes never needs. They are made-up paths of one, two and three
// segments, with and without - and _, plus a project path and a blueprint path shaped like real routes. An allowed
// path that matches any of them is a catch-all or close to one, such as ".*", "^/[^_]*$", "/[a-z]+/.*" or "/[^s_].*".
// A key that covers /projects/<name> or /blueprints/<id> is refused too, because those routes change and delete
// projects.
var scopeProbes = []string{
	"/__scope_probe__", "/scope-probe", "/scope-probe/nested", "/scope-probe/nested/path",
	"/scopeprobe", "/scopeprobe/nested", "/scopeprobe/nested/path", "/projects/scopeprobe", "/blueprints/1",
}

// RequireScopedAPIKey admits only an API key whose allowed path names its routes. A catch-all key, such as the ".*"
// config-ui proposes for new keys, is refused. Use it on routes that change who can see what. RestAuthentication has
// already checked that the allowed path covers this request.
func RequireScopedAPIKey() gin.HandlerFunc {
	return func(c *gin.Context) {
		key, viaAPIKey := shared.GetRestAPIKey(c.Request)
		if !viaAPIKey {
			abortWithoutAPIKey(c)
			return
		}
		if !namesItsRoutes(key.AllowedPath) {
			c.AbortWithStatusJSON(http.StatusForbidden, &shared.ApiBody{
				Success: false,
				Message: "this API key's allowed path must name " + c.Request.URL.Path + " explicitly",
			})
			return
		}
		c.Next()
	}
}

// namesItsRoutes reports whether allowedPath matches none of the probes. A pattern that doesn't compile counts as
// not naming them.
func namesItsRoutes(allowedPath string) bool {
	for _, probe := range scopeProbes {
		if matched, err := shared.PathAllowed(allowedPath, probe); err != nil || matched {
			return false
		}
	}
	return true
}

func abortWithoutAPIKey(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, &shared.ApiBody{
		Success: false,
		Message: "a DevLake API key is required: call /rest" + c.Request.URL.Path + " with Authorization: Bearer <API key>",
	})
}
