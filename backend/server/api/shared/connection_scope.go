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

package shared

import "github.com/gin-gonic/gin"

const connectionScopeKey = "devlake_connection_scope"

// ConnectionScope is the set of one plugin's connections a request may see. The project guard stores it before a
// handler that lists connections runs. A request without one sees none.
type ConnectionScope struct {
	// All is true when the caller may see every connection.
	All bool
	// IDs are the connections the caller's projects own or use, when All is false. It may be empty.
	IDs map[uint64]bool
	// Owned are the connections among IDs that the caller's projects own.
	Owned map[uint64]bool
}

// Allows reports whether the scope holds the connection.
func (s ConnectionScope) Allows(id uint64) bool { return s.All || s.IDs[id] }

// Owns reports whether the caller may manage the connection, and not only use it.
func (s ConnectionScope) Owns(id uint64) bool { return s.All || s.Owned[id] }

// SetConnectionScope records the connection scope of this request.
func SetConnectionScope(c *gin.Context, scope ConnectionScope) { c.Set(connectionScopeKey, scope) }

// GetConnectionScope returns the scope the project guard stored. When it stored none, the scope is empty, so a list
// route that misses the guard shows no connection instead of every connection.
func GetConnectionScope(c *gin.Context) ConnectionScope {
	if scope, ok := c.Get(connectionScopeKey); ok {
		if typed, ok := scope.(ConnectionScope); ok {
			return typed
		}
	}
	return ConnectionScope{}
}
