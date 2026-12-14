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

package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// projectFilter removes from a plugin's JSON answer every project the caller does not reach. body is the answer
// decoded into generic JSON, and allows tells whether the caller reaches a project by name. It works on generic JSON,
// so no plugin type is imported here.
type projectFilter func(body interface{}, allows func(string) bool) interface{}

// projectFilteredPluginResources are the GET resources, by resource path, whose answers name projects.
var projectFilteredPluginResources = map[string]projectFilter{
	"connections/:connectionId/scopes":     keepScopeBlueprints,
	"scope-config/:scopeConfigId/projects": keepScopeConfigProjects,
	// python plugins name the parameter id
	"scope-config/:id/projects": keepScopeConfigProjects,
}

// projectFilteredPluginRoutes are the GET routes, as "METHOD path", whose answers name projects.
var projectFilteredPluginRoutes = map[string]projectFilter{
	"GET /plugins/claude_otel/connections": keepOtelConnectionProjects,
}

// scopeResourcePrefix starts the resource path of one data scope, as in connections/:connectionId/scopes/:scopeId.
const scopeResourcePrefix = "connections/:connectionId/scopes/"

// projectFilterFor returns the filter for a plugin route, or nil when its answer names no project.
func projectFilterFor(method, fullPath, resourcePath string) projectFilter {
	if method != http.MethodGet {
		return nil
	}
	if filter, ok := projectFilteredPluginRoutes[method+" "+fullPath]; ok {
		return filter
	}
	if filter, ok := projectFilteredPluginResources[resourcePath]; ok {
		return filter
	}
	// one scope is a single path segment after "scopes/"; deeper paths such as latest-sync-state name no project
	if rest, ok := strings.CutPrefix(resourcePath, scopeResourcePrefix); ok && rest != "" && !strings.Contains(rest, "/") {
		return keepScopeBlueprints
	}
	return nil
}

// asksSyncState reports whether a request on a scope route with a wildcard asks for the sync states of a scope. The
// route is the one that reads a scope, but its answer is a list that names no project, so it is not filtered. The id
// is trimmed as the handlers trim it.
func asksSyncState(c *gin.Context, resourcePath string) bool {
	param, ok := scopeParamOf(resourcePath)
	return ok && strings.HasSuffix(strings.TrimLeft(c.Param(param), "/"), "/latest-sync-state")
}

// applyProjectFilter decodes body into generic JSON, filters it and returns the result. Numbers keep their digits.
func applyProjectFilter(body interface{}, filter projectFilter, allows func(string) bool) (interface{}, error) {
	generic, err := toGenericJSON(body)
	if err != nil {
		return nil, err
	}
	return filter(generic, allows), nil
}

// connectionFilter removes from a plugin's JSON answer every connection that allows refuses. Like projectFilter, it
// works on generic JSON.
type connectionFilter func(body interface{}, allows func(uint64) bool) interface{}

const (
	// connectionsResource lists a plugin's connections, and scopeDuplicatesResource lists the data scopes that more
	// than one connection has.
	connectionsResource     = "connections"
	scopeDuplicatesResource = "scope-duplicates"
)

// connectionFilterFor returns the filter for a plugin route, or nil when its answer lists no connections. claude_otel
// filters its own by project (see keepOtelConnectionProjects).
func connectionFilterFor(pluginName, method, resourcePath string) connectionFilter {
	if method != http.MethodGet || pluginName == claudeOtelPlugin {
		return nil
	}
	switch resourcePath {
	case connectionsResource:
		return keepOwnedConnections
	case scopeDuplicatesResource:
		return keepOwnedDuplicates
	}
	return nil
}

// applyConnectionFilter is applyProjectFilter for a connectionFilter.
func applyConnectionFilter(body interface{}, filter connectionFilter, allows func(uint64) bool) (interface{}, error) {
	generic, err := toGenericJSON(body)
	if err != nil {
		return nil, err
	}
	return filter(generic, allows), nil
}

// keepOwnedConnections keeps the connections of a list whose "id" is allowed. A body that is not a list gives an empty
// one.
func keepOwnedConnections(body interface{}, allows func(uint64) bool) interface{} {
	return allowedItems(body, "id", allows)
}

// keepOwnedDuplicates cuts each group of {"duplicates": [{"connections": [...]}]} to the allowed connections and
// drops a group that has none left.
func keepOwnedDuplicates(body interface{}, allows func(uint64) bool) interface{} {
	root, _ := body.(map[string]interface{})
	groups, _ := root["duplicates"].([]interface{})
	kept := make([]interface{}, 0, len(groups))
	for _, group := range groups {
		item, ok := group.(map[string]interface{})
		if !ok {
			continue
		}
		connections := allowedItems(item["connections"], "connectionId", allows)
		if len(connections) == 0 {
			continue
		}
		item["connections"] = connections
		kept = append(kept, item)
	}
	return map[string]interface{}{"duplicates": kept}
}

// allowedItems returns the objects of a JSON list whose connection id, in field, is allowed.
func allowedItems(list interface{}, field string, allows func(uint64) bool) []interface{} {
	items, _ := list.([]interface{})
	kept := make([]interface{}, 0, len(items))
	for _, item := range items {
		object, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		number, ok := object[field].(json.Number)
		if !ok {
			continue
		}
		id, err := strconv.ParseUint(number.String(), 10, 64)
		if err == nil && allows(id) {
			kept = append(kept, object)
		}
	}
	return kept
}

// toGenericJSON returns body as decoded JSON, with numbers as json.Number.
func toGenericJSON(body interface{}) (interface{}, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var generic interface{}
	if err := decoder.Decode(&generic); err != nil {
		return nil, err
	}
	return generic, nil
}

// keepScopeBlueprints handles a scope list ({"scopes": [...]}) and a single scope. In each scope it keeps only the
// blueprints whose project the caller reaches. A blueprint with no readable project name is dropped.
func keepScopeBlueprints(body interface{}, allows func(string) bool) interface{} {
	root, ok := body.(map[string]interface{})
	if !ok {
		return nil
	}
	if scopes, ok := root["scopes"].([]interface{}); ok {
		for _, scope := range scopes {
			if item, ok := scope.(map[string]interface{}); ok {
				keepBlueprints(item, allows)
			}
		}
	}
	keepBlueprints(root, allows)
	return root
}

func keepBlueprints(holder map[string]interface{}, allows func(string) bool) {
	blueprints, ok := holder["blueprints"].([]interface{})
	if !ok {
		return
	}
	kept := make([]interface{}, 0, len(blueprints))
	for _, blueprint := range blueprints {
		item, ok := blueprint.(map[string]interface{})
		if !ok {
			continue
		}
		if name, ok := item["projectName"].(string); ok && allows(name) {
			kept = append(kept, item)
		}
	}
	holder["blueprints"] = kept
}

// keepScopeConfigProjects keeps the projects of a scope config that the caller reaches and sets count to match.
// otherProjects counts the ones left out, so the caller still learns that a change of the config reaches them.
func keepScopeConfigProjects(body interface{}, allows func(string) bool) interface{} {
	root, ok := body.(map[string]interface{})
	if !ok {
		return nil
	}
	all, _ := root["projects"].([]interface{})
	kept := reachedProjects(root["projects"], allows)
	root["projects"] = kept
	root["count"] = len(kept)
	root["otherProjects"] = len(all) - len(kept)
	return root
}

// keepOtelConnectionProjects cuts each Claude OTel connection's projects to the ones the caller reaches, and leaves out
// a connection that has none of them.
func keepOtelConnectionProjects(body interface{}, allows func(string) bool) interface{} {
	connections, ok := body.([]interface{})
	if !ok {
		return nil
	}
	kept := make([]interface{}, 0, len(connections))
	for _, connection := range connections {
		item, ok := connection.(map[string]interface{})
		if !ok {
			continue
		}
		projects := reachedProjects(item["projects"], allows)
		if len(projects) == 0 {
			continue
		}
		item["projects"] = projects
		kept = append(kept, item)
	}
	return kept
}

// reachedProjects returns the items of a JSON list of {"name": ...} objects whose name the caller reaches.
func reachedProjects(list interface{}, allows func(string) bool) []interface{} {
	projects, _ := list.([]interface{})
	kept := make([]interface{}, 0, len(projects))
	for _, project := range projects {
		item, ok := project.(map[string]interface{})
		if !ok {
			continue
		}
		if name, ok := item["name"].(string); ok && allows(name) {
			kept = append(kept, item)
		}
	}
	return kept
}
