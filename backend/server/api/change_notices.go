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
	"net/http"
	"strconv"

	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/changenotify"
	mailsvc "github.com/apache/incubator-devlake/server/services/mail"
)

const (
	// connectionResource and scopeConfigResource are the plugin resource paths whose edit tells other projects.
	connectionResource  = "connections/:connectionId"
	scopeConfigResource = "connections/:connectionId/scope-configs/:scopeConfigId"
	// scopeConfigProjectsResource is the plugin resource that lists the projects using a scope config.
	scopeConfigProjectsResource = "scope-config/:scopeConfigId/projects"
)

// changeNotifier sends the notices. changenotify.Notifier satisfies it.
type changeNotifier interface {
	ConnectionChanged(change changenotify.Change, connectionID uint64)
	ScopeConfigChanged(change changenotify.Change, scopeConfigID uint64, using []string)
}

var _ changeNotifier = (*changenotify.Notifier)(nil)

// changeNotices tells the people a plugin edit reaches. A nil *changeNotices does nothing, so tests can leave it out.
type changeNotices struct {
	notifier  changeNotifier
	resources map[string]map[string]map[string]plugin.ApiResourceHandler
}

// newChangeNotices is the composition root of the change notices. When it can't build the notifier it logs and
// returns nil: an edit must work without its notice.
func newChangeNotices(basicRes context.BasicRes, resources map[string]map[string]map[string]plugin.ApiResourceHandler, mail *mailsvc.Service) *changeNotices {
	db := basicRes.GetDal()
	projects, err := access.NewProjectAccess(db)
	if err == nil {
		var notifier *changenotify.Notifier
		if notifier, err = changenotify.New(db, mail, projects, basicRes.GetLogger().Nested("change-notice")); err == nil {
			return &changeNotices{notifier: notifier, resources: resources}
		}
	}
	basicRes.GetLogger().Error(err, "change notices are off")
	return nil
}

// after sends the notice that the successful call to a plugin resource calls for, if any: editing a connection tells
// the Editors of the other projects that use it and every admin, and editing a scope config tells the Editors of the
// other projects that use it.
func (n *changeNotices) after(principal *access.Principal, pluginName, resourcePath, method string, input *plugin.ApiResourceInput, output *plugin.ApiResourceOutput) {
	if n == nil || method != http.MethodPatch {
		return
	}
	change := changenotify.Change{Actor: principal, ChangedBy: principal.Email, Plugin: pluginName, Name: displayName(output)}
	switch resourcePath {
	case connectionResource:
		id, err := strconv.ParseUint(input.Params["connectionId"], 10, 64)
		if err != nil {
			return
		}
		if change.Name == "" {
			change.Name = "#" + input.Params["connectionId"]
		}
		n.notifier.ConnectionChanged(change, id)
	case scopeConfigResource:
		id, err := strconv.ParseUint(input.Params["scopeConfigId"], 10, 64)
		if err != nil {
			return
		}
		if change.Name == "" {
			change.Name = "#" + input.Params["scopeConfigId"]
		}
		n.notifier.ScopeConfigChanged(change, id, n.scopeConfigProjects(pluginName, input.Params["scopeConfigId"]))
	}
}

// scopeConfigProjects asks the plugin which projects use the scope config, through the plugin's own route. A plugin
// without that route, or a failed call, gives no projects, and so no notice.
func (n *changeNotices) scopeConfigProjects(pluginName, scopeConfigID string) []string {
	handler := n.resources[pluginName][scopeConfigProjectsResource][http.MethodGet]
	if handler == nil {
		return nil
	}
	output, err := handler(&plugin.ApiResourceInput{Params: map[string]string{"plugin": pluginName, "scopeConfigId": scopeConfigID}})
	if err != nil || output == nil {
		return nil
	}
	scope, ok := output.Body.(*models.ProjectScopeOutput)
	if !ok || scope == nil {
		return nil
	}
	names := make([]string, 0, len(scope.Projects))
	for _, project := range scope.Projects {
		if project.Name != "" {
			names = append(names, project.Name)
		}
	}
	return names
}

// displayName reads only the "name" of a response body. Nothing else of a connection, the token above all, is read,
// so nothing else can reach an email.
func displayName(output *plugin.ApiResourceOutput) string {
	if output == nil || output.Body == nil {
		return ""
	}
	raw, err := json.Marshal(output.Body)
	if err != nil {
		return ""
	}
	var named struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(raw, &named) != nil {
		return ""
	}
	return named.Name
}
