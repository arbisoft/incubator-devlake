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
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/server/api/shared"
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
	"GET /plugins/claude_otel/connections":                       keepOtelConnectionProjects,
	"GET /plugins/claude_otel/projects/:projectName/connections": keepOtelConnectionProjects,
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
// works on generic JSON. query is the request's query, for an answer that depends on what was asked.
type connectionFilter func(body interface{}, query url.Values, allows func(uint64) bool) interface{}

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
func applyConnectionFilter(body interface{}, query url.Values, filter connectionFilter, allows func(uint64) bool) (interface{}, error) {
	generic, err := toGenericJSON(body)
	if err != nil {
		return nil, err
	}
	return filter(generic, query, allows), nil
}

// ownerProjectField is the field of a listed connection that names its owner project.
const ownerProjectField = "ownerProject"

// sharedField marks a listed connection that the caller's projects use but do not own.
const sharedField = "shared"

// ownerNames returns the owner project of every owned connection of one plugin, by connection id.
type ownerNames func() (map[uint64]string, errors.Error)

// listsOwners reports whether the answer of a plugin route is a connection list that names each owner project.
// claude_otel places a connection in many projects and names them itself.
func listsOwners(pluginName, method, resourcePath string) bool {
	return pluginName != claudeOtelPlugin && method == http.MethodGet && resourcePath == connectionsResource
}

// addOwnerProjects gives each connection of a list the name of its owner project, "" when it has none. A body that is
// not a list is returned as it is, without a lookup.
func addOwnerProjects(body interface{}, lookup ownerNames, scope shared.ConnectionScope) (interface{}, errors.Error) {
	generic, err := toGenericJSON(body)
	if err != nil {
		return nil, errors.Default.Wrap(err, "read the connection list")
	}
	items, ok := generic.([]interface{})
	if !ok {
		return body, nil
	}
	names, lookupErr := lookup()
	if lookupErr != nil {
		return nil, lookupErr
	}
	for _, item := range items {
		object, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		id, known := idOf(object, "id")
		if known && !scope.Owns(id) {
			// the caller learns that the connection is another project's, but not which
			object[ownerProjectField] = ""
			object[sharedField] = true
			hideOwnerFields(object)
			continue
		}
		var name string
		if known {
			name = names[id]
		}
		object[ownerProjectField] = name
	}
	return items, nil
}

// hideOwnerFields removes from a connection what only its owner project may read: the proxy address, which can hold a
// password, and the record of a webhook's API key, which names who created it.
func hideOwnerFields(connection map[string]interface{}) {
	if _, ok := connection["proxy"]; ok {
		connection["proxy"] = ""
	}
	delete(connection, "apiKey")
}

// readsConnection reports whether a plugin route answers with one connection that a project may share. claude_otel keeps
// its own list of projects per connection.
func readsConnection(pluginName, method, resourcePath string) bool {
	return pluginName != claudeOtelPlugin && method == http.MethodGet && resourcePath == connectionResource
}

// withoutOwnerFields is hideOwnerFields for the answer of a route that reads one connection. A body that is not an
// object is returned as it is.
func withoutOwnerFields(body interface{}) (interface{}, error) {
	generic, err := toGenericJSON(body)
	if err != nil {
		return nil, err
	}
	connection, ok := generic.(map[string]interface{})
	if !ok {
		return body, nil
	}
	hideOwnerFields(connection)
	return connection, nil
}

// keepOwnedConnections keeps the connections of a list whose "id" is allowed. A body that is not a list gives an empty
// one.
func keepOwnedConnections(body interface{}, _ url.Values, allows func(uint64) bool) interface{} {
	return allowedItems(body, "id", allows)
}

// keepOwnedDuplicates cuts each group of {"duplicates": [{"connections": [...]}]} to the allowed connections.
// otherConnections counts the ones left out, so the caller still learns that the data scope is collected elsewhere. A group
// with no allowed connection is kept only when the request asks about a connection, that is, before adding data scopes. It
// then loses its name and URL, because the caller may have guessed the id of a repository they can't see.
func keepOwnedDuplicates(body interface{}, query url.Values, allows func(uint64) bool) interface{} {
	root, _ := body.(map[string]interface{})
	groups, _ := root["duplicates"].([]interface{})
	asksAboutOne := query.Get(connectionIDParam) != ""
	kept := make([]interface{}, 0, len(groups))
	for _, group := range groups {
		item, ok := group.(map[string]interface{})
		if !ok {
			continue
		}
		all, _ := item["connections"].([]interface{})
		connections := allowedItems(item["connections"], "connectionId", allows)
		if len(connections) == 0 {
			if !asksAboutOne || len(all) == 0 {
				continue
			}
			item["fullName"] = ""
			item["htmlUrl"] = ""
		}
		item["connections"] = connections
		item["otherConnections"] = len(all) - len(connections)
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
		if id, ok := idOf(object, field); ok && allows(id) {
			kept = append(kept, object)
		}
	}
	return kept
}

// idOf returns the connection id in field of a decoded JSON object.
func idOf(object map[string]interface{}, field string) (uint64, bool) {
	number, ok := object[field].(json.Number)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseUint(number.String(), 10, 64)
	return id, err == nil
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
// withoutProject tells that a blueprint with no project uses the config. It is a yes or no because the plugins join all
// such blueprints in one entry.
func keepScopeConfigProjects(body interface{}, allows func(string) bool) interface{} {
	root, ok := body.(map[string]interface{})
	if !ok {
		return nil
	}
	hidden := hiddenProjects(root["projects"], allows)
	usedWithoutProject := hasNamelessItem(root["projects"])
	kept := reachedProjects(root["projects"], allows)
	root["projects"] = kept
	root["count"] = len(kept)
	root["otherProjects"] = hidden
	root["withoutProject"] = usedWithoutProject
	return root
}

// hasNamelessItem reports whether a JSON list of {"name": ...} objects has one with an empty name, which stands for the
// blueprints that have no project.
func hasNamelessItem(list interface{}) bool {
	items, _ := list.([]interface{})
	for _, item := range items {
		object, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if name, ok := object["name"].(string); ok && name == "" {
			return true
		}
	}
	return false
}

// keepOtelConnectionProjects cuts each Claude OTel connection's projects to the ones the caller reaches, and leaves out
// a connection that has none of them. otherProjects counts the projects left out.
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
		// the caller still learns that the connection is shared, but not with whom
		item["otherProjects"] = hiddenProjects(item["projects"], allows)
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

// hiddenProjects counts the items of a JSON list of {"name": ...} objects whose name the caller does not reach. An item
// with no name is a blueprint with no project, so it is not counted.
func hiddenProjects(list interface{}, allows func(string) bool) int {
	projects, _ := list.([]interface{})
	hidden := 0
	for _, project := range projects {
		item, ok := project.(map[string]interface{})
		if !ok {
			continue
		}
		if name, ok := item["name"].(string); ok && name != "" && !allows(name) {
			hidden++
		}
	}
	return hidden
}
