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

const projectScopeKey = "devlake_project_scope"

// ProjectScope is the set of projects a request may list. The project guard stores it before a list handler runs,
// so the handler returns only the caller's own projects. A request without one lists nothing: a list route must have
// the guard's Scope middleware, which stores every project for admins and API keys.
type ProjectScope struct {
	// All is true when the caller may list every project.
	All bool
	// Names are the projects the caller may list when All is false. It may be empty.
	Names []string
}

// AllProjects returns the scope that lists every project.
func AllProjects() ProjectScope { return ProjectScope{All: true} }

// SetProjectScope records the scope of this request.
func SetProjectScope(c *gin.Context, scope ProjectScope) { c.Set(projectScopeKey, scope) }

// GetProjectScope returns the scope the project guard stored. When it stored none, the scope is empty, so a list
// route that misses the guard shows no project instead of every project.
func GetProjectScope(c *gin.Context) ProjectScope {
	if scope, ok := c.Get(projectScopeKey); ok {
		if typed, ok := scope.(ProjectScope); ok {
			return typed
		}
	}
	return ProjectScope{}
}

// Restrict narrows the project names a client asked for to those the scope allows. When the client asked for none,
// the allowed names are the answer. none is true when no project qualifies, so the caller returns an empty list
// without a query.
func (s ProjectScope) Restrict(requested []string) (names []string, none bool) {
	if s.All {
		return requested, false
	}
	if len(requested) == 0 {
		return s.Names, len(s.Names) == 0
	}
	allowed := make(map[string]bool, len(s.Names))
	for _, name := range s.Names {
		allowed[name] = true
	}
	for _, name := range requested {
		if allowed[name] {
			names = append(names, name)
		}
	}
	return names, len(names) == 0
}

// Allows reports whether the scope lists the project.
func (s ProjectScope) Allows(name string) bool {
	if s.All {
		return true
	}
	for _, allowed := range s.Names {
		if allowed == name {
			return true
		}
	}
	return false
}
