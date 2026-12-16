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

	"github.com/apache/incubator-devlake/core/errors"
)

const (
	// CodeConnectionHostForbidden is the error code of a non-admin changing the address of a connection that another
	// project, a blueprint with no project, or no project at all uses.
	CodeConnectionHostForbidden = "CONNECTION_HOST_FORBIDDEN"
	connectionHostMessage       = "Only an administrator can change the address of a connection that another project uses."
	unusedConnectionHostMessage = "Only an administrator can change the address of a connection that your project does not own and no project uses."
	badConnectionIDMessage      = "The connection id must be a number."
)

// Host is where a connection sends its requests, together with its stored credential.
type Host struct {
	Endpoint string
	Proxy    string
}

// StoredHost reads the host of a stored connection. It returns false when the connection does not exist.
type StoredHost func(connectionID uint64) (host Host, found bool, err errors.Error)

// ConnectionHost keeps a non-admin from pointing a connection's stored credential at a new host while a project they
// cannot reach uses that connection. Testing or editing a connection merges the request body over the stored row and
// keeps the stored token, so a new endpoint or proxy would send that token to the new host.
//
// The check applies only when the body sets an endpoint or proxy that differs from the stored one, ignoring spaces and
// trailing slashes. A host that can't be read counts as a change. The caller must then reach every project that uses
// the connection. A connection that no blueprint uses passes when the caller reaches the project that owns it. One
// with no owner, and one that a blueprint with no project uses, belongs to the admins, so its host is theirs to
// change. A body that is not JSON gets 400, and so does a new address for a connection id that is not a
// number: the database would still match "5abc" to connection 5. Admins and API keys are not checked. param is the
// URL parameter that holds the connection id.
func (g *Guard) ConnectionHost(pluginName, param string, stored StoredHost) gin.HandlerFunc {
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
		raw, readErr := peekBody(c)
		if readErr != nil {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		if strings.TrimSpace(string(raw)) == "" {
			c.Next()
			return
		}
		var sent struct {
			Endpoint *string `json:"endpoint"`
			Proxy    *string `json:"proxy"`
		}
		if decodePeeked(raw, &sent) != nil {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		if sent.Endpoint == nil && sent.Proxy == nil {
			c.Next()
			return
		}
		id, found := parseID(c.Param(param))
		if !found {
			abort(c, http.StatusBadRequest, badConnectionIDMessage, "")
			return
		}
		if !hostChanged(stored, id, sent.Endpoint, sent.Proxy) {
			c.Next()
			return
		}
		users, err := g.hostUsers(pluginName, id)
		if err != nil {
			unavailable(c, err)
			return
		}
		if len(users) == 0 {
			reached, err := g.reachesOwner(principal, pluginName, id)
			if err != nil {
				unavailable(c, err)
				return
			}
			if !reached {
				abort(c, http.StatusForbidden, unusedConnectionHostMessage, CodeConnectionHostForbidden)
				return
			}
		}
		for _, name := range users {
			if name == "" {
				// a blueprint with no project is an admin's
				abort(c, http.StatusForbidden, connectionHostMessage, CodeConnectionHostForbidden)
				return
			}
			allowed, accessErr := g.projects.CanAccessProject(principal, name)
			if accessErr != nil {
				unavailable(c, accessErr)
				return
			}
			if !allowed {
				abort(c, http.StatusForbidden, connectionHostMessage, CodeConnectionHostForbidden)
				return
			}
		}
		c.Next()
	}
}

// hostUsers returns the projects whose blueprints use the connection, through their connections or a hand-written plan.
func (g *Guard) hostUsers(pluginName string, connectionID uint64) ([]string, errors.Error) {
	users, err := g.owners.ConnectionProjects(pluginName, connectionID)
	if err != nil {
		return nil, err
	}
	planned, err := g.owners.PlanProjects(pluginName, connectionID)
	if err != nil {
		return nil, err
	}
	return append(users, planned...), nil
}

// hostChanged reports whether the endpoint or proxy sent differs from the stored host. A connection whose host can't
// be read counts as changed, so the project check decides.
func hostChanged(stored StoredHost, id uint64, endpoint, proxy *string) bool {
	if stored == nil {
		return true
	}
	host, found, err := stored(id)
	if err != nil || !found {
		return true
	}
	return differs(endpoint, host.Endpoint) || differs(proxy, host.Proxy)
}

// differs reports whether a sent address is set and differs from the stored one once spaces and trailing slashes are
// ignored.
func differs(sent *string, stored string) bool {
	return sent != nil && normalizeAddress(*sent) != normalizeAddress(stored)
}

func normalizeAddress(address string) string {
	return strings.TrimRight(strings.TrimSpace(address), "/")
}
