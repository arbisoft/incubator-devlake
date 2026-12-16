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
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/server/api/projectguard"
)

// scopesResource is the plugin resource that puts data scopes, and scopeResourcePrefix (see router_filters.go) starts
// the resource that patches one.
const scopesResource = "connections/:connectionId/scopes"

// scopeFinderFor returns the finder of the data scopes a plugin route puts or patches, or nil when the route changes
// none. apiResources are the routes of the plugin.
func scopeFinderFor(pluginName, method, resourcePath string, apiResources map[string]map[string]plugin.ApiResourceHandler) projectguard.ScopeFinder {
	switch {
	case method == http.MethodPut && resourcePath == scopesResource:
		return scopesInBody(pluginName)
	case method == http.MethodPatch:
		if param, ok := scopeParamOf(resourcePath); ok {
			return scopeInURL(pluginName, param, apiResources[resourcePath][http.MethodGet])
		}
	}
	return nil
}

// scopeConfigUsers finds the projects that use the scope config in the URL parameter param. It first reads the config
// through the plugin's own GET route, so that a config of another connection is not found. A plugin without that route,
// or without the one that lists the projects of a config, can't tell.
func scopeConfigUsers(pluginName, param, resourcePath string, apiResources map[string]map[string]plugin.ApiResourceHandler) projectguard.ScopeConfigUsers {
	return func(c *gin.Context) ([]string, bool, errors.Error) {
		get := apiResources[resourcePath][http.MethodGet]
		id, parseErr := strconv.ParseUint(strings.TrimLeft(c.Param(param), "/"), 10, 64)
		if get == nil || parseErr != nil {
			return nil, false, nil
		}
		input := &plugin.ApiResourceInput{Params: map[string]string{"plugin": pluginName}, Query: url.Values{}}
		for _, p := range c.Params {
			input.Params[p.Key] = p.Value
		}
		if _, err := get(input); err != nil {
			return nil, false, err
		}
		return projectsOfScopeConfig(apiResources, pluginName, strconv.FormatUint(id, 10))
	}
}

// scopeParamOf returns the name of the URL parameter that holds the scope id in a resource path such as
// connections/:connectionId/scopes/:scopeId. A wildcard parameter (*scopeId) counts too.
func scopeParamOf(resourcePath string) (string, bool) {
	rest, ok := strings.CutPrefix(resourcePath, scopeResourcePrefix)
	if !ok || rest == "" || strings.Contains(rest, "/") || (rest[0] != ':' && rest[0] != '*') {
		return "", false
	}
	return rest[1:], true
}

func connectionIDOf(c *gin.Context) (uint64, error) {
	return strconv.ParseUint(c.Param(connectionIDParam), 10, 64)
}

// scopeInURL finds the one scope named by the URL parameter param. The database matches "0123" or "//org/repo" to a
// scope whose id is written otherwise, so the id is not taken from the URL. It is read from what get, the plugin's own
// GET route for a scope, answers. A scope that does not exist is used by no project.
func scopeInURL(pluginName, param string, get plugin.ApiResourceHandler) projectguard.ScopeFinder {
	return func(c *gin.Context) (uint64, []string, error) {
		connectionID, err := connectionIDOf(c)
		if err != nil {
			return 0, nil, err
		}
		// The id goes to the GET route as it came, leading slashes included: plugins trim them differently, and the GET of a
		// plugin must read the id as its PATCH does, or this would check another scope than the one that changes.
		if strings.Trim(c.Param(param), "/") == "" {
			return connectionID, nil, nil
		}
		if get == nil {
			return 0, nil, fmt.Errorf("%s has no route that reads a scope", pluginName)
		}
		input := &plugin.ApiResourceInput{Params: map[string]string{"plugin": pluginName}, Query: url.Values{}}
		for _, p := range c.Params {
			input.Params[p.Key] = p.Value
		}
		output, getErr := get(input)
		if getErr != nil {
			if getErr.GetType() == errors.NotFound {
				return connectionID, nil, nil
			}
			return 0, nil, projectguard.LookupFailure{Err: getErr}
		}
		if output != nil {
			if id, ok := scopeIDOf(output.Body); ok {
				return connectionID, []string{id}, nil
			}
		}
		return 0, nil, fmt.Errorf("%s answered with no scope id", pluginName)
	}
}

// scopeIDOf reads the scope id from the answer of a GET scope route: a map with the scope's fields, which python
// plugins return, or a struct whose Scope field is the scope.
func scopeIDOf(body interface{}) (string, bool) {
	if fields, ok := body.(map[string]interface{}); ok {
		id, ok := fields["id"].(string)
		return id, ok && id != ""
	}
	detail := reflect.Indirect(reflect.ValueOf(body))
	if detail.Kind() != reflect.Struct {
		return "", false
	}
	field := detail.FieldByName("Scope")
	if !field.IsValid() || !field.CanInterface() {
		return "", false
	}
	scope, ok := field.Interface().(plugin.ToolLayerScope)
	if !ok {
		return "", false
	}
	return scope.ScopeId(), true
}

// scopesInBody finds the scopes in the data list of the body, with the scope type of the plugin. Without that type the
// scopes can't be read, so the request is refused.
func scopesInBody(pluginName string) projectguard.ScopeFinder {
	return func(c *gin.Context) (uint64, []string, error) {
		connectionID, err := connectionIDOf(c)
		if err != nil {
			return 0, nil, err
		}
		newScope := scopeMakerOf(pluginName)
		if newScope == nil {
			return 0, nil, fmt.Errorf("%s has no data scope type", pluginName)
		}
		var body struct {
			Data []map[string]interface{} `json:"data"`
		}
		if err := projectguard.PeekJSON(c, &body); err != nil {
			return 0, nil, err
		}
		ids, err := scopeIDsFor(newScope, body.Data)
		return connectionID, ids, err
	}
}

// scopeMakerOf returns a function that makes an empty data scope of a plugin, or nil when the plugin has none. The
// plugin makes the scope itself, because a python plugin's scope is a struct built at run time that a new value of its
// Go type would not hold.
func scopeMakerOf(pluginName string) func() plugin.ToolLayerScope {
	meta, err := plugin.GetPlugin(pluginName)
	if err != nil {
		return nil
	}
	source, ok := meta.(plugin.PluginSource)
	if !ok || source.Scope() == nil {
		return nil
	}
	return source.Scope
}

// scopeIDsFor decodes each item of a PUT body into a scope made by newScope, the way the plugin's handler does, and
// returns the scope ids. A python plugin's scope reads JSON; the others are decoded with mapstructure.
func scopeIDsFor(newScope func() plugin.ToolLayerScope, items []map[string]interface{}) ([]string, error) {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		scope := newScope()
		if err := decodeScope(item, scope); err != nil {
			return nil, err
		}
		ids = append(ids, scope.ScopeId())
	}
	return ids, nil
}

func decodeScope(item map[string]interface{}, scope plugin.ToolLayerScope) error {
	if _, readsJSON := scope.(json.Unmarshaler); !readsJSON {
		return api.DecodeMapStruct(item, scope, true)
	}
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, scope)
}
