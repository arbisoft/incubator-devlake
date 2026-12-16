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
	"strconv"
	"strings"

	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/impls/logruslog"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/adminonly"
	"github.com/apache/incubator-devlake/server/api/apikeys"
	"github.com/apache/incubator-devlake/server/api/auth"
	"github.com/apache/incubator-devlake/server/api/projectguard"
	"github.com/apache/incubator-devlake/server/api/store"

	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/server/api/blueprints"
	compliancescorecard "github.com/apache/incubator-devlake/server/api/compliance_scorecard"
	"github.com/apache/incubator-devlake/server/api/connectionowner"
	"github.com/apache/incubator-devlake/server/api/domainlayer"
	"github.com/apache/incubator-devlake/server/api/grafanausers"
	"github.com/apache/incubator-devlake/server/api/integration"
	statsrepositories "github.com/apache/incubator-devlake/server/api/integration/repositories"
	statsservices "github.com/apache/incubator-devlake/server/api/integration/services"
	"github.com/apache/incubator-devlake/server/api/pipelines"
	"github.com/apache/incubator-devlake/server/api/plugininfo"
	"github.com/apache/incubator-devlake/server/api/project"
	"github.com/apache/incubator-devlake/server/api/push"
	"github.com/apache/incubator-devlake/server/api/shared"
	"github.com/apache/incubator-devlake/server/api/task"
	userprojectmapping "github.com/apache/incubator-devlake/server/api/user_project_mapping"
	"github.com/apache/incubator-devlake/server/services"
	mailsvc "github.com/apache/incubator-devlake/server/services/mail"

	"github.com/gin-gonic/gin"
)

func RegisterRouter(r *gin.Engine, basicRes context.BasicRes) {
	guard := newProjectGuard(basicRes)
	registerCoreRoutes(r, guard)

	// api keys api (admin-only)
	admin := adminonly.Require()
	r.GET("/api-keys", admin, apikeys.GetApiKeys)
	r.POST("/api-keys", admin, apikeys.PostApiKey)
	r.PUT("/api-keys/:apiKeyId", admin, apikeys.PutApiKey)
	r.DELETE("/api-keys/:apiKeyId", admin, apikeys.DeleteApiKey)

	// mail status, test email and email history (admin-only)
	mailService, mailLinkBaseURL := registerMailRoutes(r, basicRes, admin)

	// auth (OIDC and local user login)
	auth.RegisterRoutes(r)

	// fork-owned native OIDC access directory
	access.RegisterRoutes(r)
	grafanausers.RegisterRoutes(r)

	// Integration Service endpoints, reachable only through /rest/... with a DevLake API key.
	registerIntegrationRoutes(r, basicRes, guard, mailService, mailLinkBaseURL)

	// user project mapping api
	// admin-only: customer-admin sessions. API keys can't manage keys, or project access through these routes. The
	// one way a key grants access is POST /integration/map-project-user, when its allowed path names that route.
	r.GET("/user-project-mappings", admin, userprojectmapping.GetAllMappings)
	r.GET("/user-project-mappings/:userLogin", admin, userprojectmapping.GetMappingsByUser)
	r.POST("/user-project-mappings/:userLogin", admin, userprojectmapping.PostMapping)
	r.DELETE("/user-project-mappings/:userLogin/:projectName", admin, userprojectmapping.DeleteMapping)

	// mount all api resources for all plugins
	resources, err := services.GetPluginsApiResources()
	if err != nil {
		panic(err)
	}
	notices := newChangeNotices(basicRes, resources, mailService)
	owners := errors.Must1(newConnectionOwners(serviceOwners{}, basicRes.GetLogger().Nested("connection-owners"), connectionRemover(resources)))
	ownerHandlers := errors.Must1(connectionowner.NewHandlers(connectionowner.ServiceStore{}, connectionExists(resources)))
	registerConnectionOwnerRoutes(r, guard, ownerHandlers)
	// mount all api resources for all plugins
	for pluginName, apiResources := range resources {
		registerPluginEndpoints(r, basicRes, guard, notices, owners, pluginName, apiResources)
	}
}

// registerConnectionOwnerRoutes registers the admin routes that read and set the owner project of a connection. An API
// key can read the owner but not change it: the owner decides who controls the connection's token.
func registerConnectionOwnerRoutes(r gin.IRoutes, guard *projectguard.Guard, handlers *connectionowner.Handlers) {
	r.GET("/connection-owners/:plugin/:connectionId", guard.Admins(), handlers.Get)
	r.PUT("/connection-owners/:plugin/:connectionId", adminonly.Require(), handlers.Put)
}

// connectionExists reports whether a plugin has a connection, through the plugin's own GET route for it.
func connectionExists(resources map[string]map[string]map[string]plugin.ApiResourceHandler) connectionowner.Lookup {
	return func(pluginName string, connectionID uint64) (bool, errors.Error) {
		_, found, err := storedHostFrom(pluginName, resources[pluginName])(connectionID)
		return found, err
	}
}

// connectionRemover deletes a connection through the plugin's own DELETE route for it.
func connectionRemover(resources map[string]map[string]map[string]plugin.ApiResourceHandler) removeConnection {
	return func(pluginName string, connectionID uint64) errors.Error {
		handler := resources[pluginName][connectionResource][http.MethodDelete]
		if handler == nil {
			return errors.Default.New(pluginName + " has no route that deletes a connection")
		}
		_, err := handler(&plugin.ApiResourceInput{Params: map[string]string{
			"plugin":          pluginName,
			connectionIDParam: strconv.FormatUint(connectionID, 10),
		}})
		return err
	}
}

// newProjectGuard is the composition root of the project access checks.
func newProjectGuard(basicRes context.BasicRes) *projectguard.Guard {
	db := basicRes.GetDal()
	projects := errors.Must1(access.NewProjectAccess(db))
	owners := errors.Must1(projectguard.NewDBOwners(db))
	return errors.Must1(projectguard.New(access.Default(), projects, owners))
}

// registerIntegrationRoutes is the composition root for the Integration Service endpoints. Project invites are
// sent through mailService, with links that start with mailLinkBaseURL (none when it is empty).
// registerCoreRoutes registers the framework's own routes, each behind the project guard checks it needs.
func registerCoreRoutes(r gin.IRoutes, guard *projectguard.Guard) {
	scope, writers, adminOrKey := guard.Scope(), guard.Writers(), guard.Admins()
	byProject := guard.Project(projectguard.ByName("projectName"))
	byBlueprint := guard.Project(guard.ByBlueprint("blueprintId"))
	byPipeline := guard.Project(guard.ByPipeline("pipelineId"))
	byTask := guard.Project(guard.ByTask("taskId"))

	// On write routes the role check runs first, so a Viewer is refused without a project lookup.
	// Editors and Viewers reach only the projects mapped to them: every route that names a project, blueprint, pipeline
	// or task is checked, and every list route returns only their own projects. Viewers change nothing. Admins and API
	// keys pass these checks.
	r.GET("/pipelines", scope, pipelines.Index)
	// a pipeline's plan is free-form and can run any task on any connection, so only admins and API keys post one;
	// Editors run their project through /blueprints/:blueprintId/trigger
	r.POST("/pipelines", adminOrKey, pipelines.Post)
	r.GET("/pipelines/:pipelineId", byPipeline, pipelines.Get)
	r.DELETE("/pipelines/:pipelineId", writers, byPipeline, pipelines.Delete)
	r.GET("/pipelines/:pipelineId/tasks", byPipeline, task.GetTaskByPipeline)
	r.GET("/pipelines/:pipelineId/subtasks", byPipeline, task.GetSubtaskByPipeline)
	r.POST("/pipelines/:pipelineId/rerun", writers, byPipeline, pipelines.PostRerun)
	r.GET("/pipelines/:pipelineId/logging.tar.gz", byPipeline, pipelines.DownloadLogs)

	r.GET("/blueprints", scope, blueprints.Index)
	r.POST("/blueprints", writers, guard.Project(projectguard.ByBodyProject()), guard.BlueprintCreate(), blueprints.Post)
	r.PATCH("/blueprints/:blueprintId", writers, byBlueprint, guard.BlueprintPatch("blueprintId"), blueprints.Patch)
	r.DELETE("/blueprints/:blueprintId", adminOrKey, blueprints.Delete)
	r.GET("/blueprints/:blueprintId", byBlueprint, blueprints.Get)
	r.POST("/blueprints/:blueprintId/trigger", writers, byBlueprint, blueprints.Trigger)
	r.GET("/blueprints/:blueprintId/pipelines", byBlueprint, blueprints.GetBlueprintPipelines)

	r.POST("/tasks/:taskId/rerun", writers, byTask, task.PostRerun)

	// not tied to a project: admins only
	r.POST("/push/:tableName", adminOrKey, push.Post)
	r.GET("/domainlayer/repos", scope, domainlayer.ReposIndex)

	// compliance scorecard api
	r.GET("/compliance-scorecard", scope, compliancescorecard.Get)

	// plugin api
	r.GET("/plugininfo", plugininfo.Get)
	r.GET("/plugins", plugininfo.GetPluginMetas)

	// project api: creating, renaming and deleting a project is for admins
	r.GET("/projects/:projectName", byProject, project.GetProject)
	r.GET("/projects/:projectName/check", byProject, project.GetProjectCheck)
	r.PATCH("/projects/:projectName", adminOrKey, project.PatchProject)
	r.DELETE("/projects/:projectName", adminOrKey, project.DeleteProject)
	r.POST("/projects", adminOrKey, project.PostProject)
	r.GET("/projects", scope, project.GetProjects)
	// on board api: anyone reads it, only admins write it
	r.GET("/store/:storeKey", store.GetStore)
	r.PUT("/store/:storeKey", adminOrKey, store.PutStore)
}

func registerIntegrationRoutes(r *gin.Engine, basicRes context.BasicRes, guard *projectguard.Guard, mailService *mailsvc.Service, mailLinkBaseURL string) {
	db := basicRes.GetDal()
	activity, err := statsrepositories.NewActivity(db)
	if err != nil {
		panic(err)
	}
	jira, err := statsrepositories.NewIssues(db, statsrepositories.SourceJira)
	if err != nil {
		panic(err)
	}
	github, err := statsrepositories.NewCode(db, statsrepositories.SourceGitHub)
	if err != nil {
		panic(err)
	}
	ai, err := statsrepositories.NewAI(db)
	if err != nil {
		panic(err)
	}
	stats, err := statsservices.NewStatsService(activity, jira, github, ai)
	if err != nil {
		panic(err)
	}
	handlers, err := integration.NewHandlers(stats)
	if err != nil {
		panic(err)
	}
	apiKeyOnly := integration.RequireAPIKey()
	r.GET("/is_valid", apiKeyOnly, handlers.IsValid)
	r.GET("/stats/:email/jira", apiKeyOnly, handlers.GetJiraStats)
	r.GET("/stats/:email/github", apiKeyOnly, handlers.GetGitHubStats)
	r.GET("/stats/:email/ai_usage", apiKeyOnly, handlers.GetAIUsageStats)
	r.GET("/stats/:email/ai_cost", apiKeyOnly, handlers.GetAICostStats)

	onboarding, err := statsrepositories.NewOnboarding(db)
	if err != nil {
		panic(err)
	}
	projectAccess, err := statsservices.NewProjectAccess(onboarding)
	if err != nil {
		panic(err)
	}
	invites, err := statsservices.NewInviteSender(onboarding, mailService, mailLinkBaseURL)
	if err != nil {
		panic(err)
	}
	onboardingHandlers, err := integration.NewOnboardingHandlers(projectAccess, invites, basicRes.GetLogger())
	if err != nil {
		panic(err)
	}
	projectUserHandlers, err := integration.NewProjectUserHandlers(projectAccess, invites, onboarding, basicRes.GetLogger())
	if err != nil {
		panic(err)
	}
	// These two grant project access and send email, so a catch-all API key can't call them.
	scopedKeyOnly := integration.RequireScopedAPIKey()
	r.POST("/integration/map-project-user", scopedKeyOnly, onboardingHandlers.PostMapProjectUser)
	r.POST("/integration/send-invite-email", scopedKeyOnly, onboardingHandlers.PostSendInviteEmail)

	// An Editor adds people to their own project, as Viewers. These are for signed-in users, not API keys.
	byProject := guard.Project(projectguard.ByName(integration.ProjectNameParam))
	r.POST("/projects/:projectName/users/role", integration.RequireSession(), guard.Writers(), byProject, projectUserHandlers.LookupUserRole)
	r.POST("/projects/:projectName/users", integration.RequireSession(), guard.Writers(), byProject, projectUserHandlers.PostUser)
}

// pluginGate is the role and project check in front of every plugin route. projectguard.Guard satisfies it.
type pluginGate interface {
	// Writers admits admins and editors.
	Writers() gin.HandlerFunc
	// Admins admits admins and API keys.
	Admins() gin.HandlerFunc
	// ProjectByName admits callers who reach the project named by the URL parameter param.
	ProjectByName(param string) gin.HandlerFunc
	// ProjectsInBody admits callers who reach every project named in the list field of the JSON body.
	ProjectsInBody(field string) gin.HandlerFunc
	// Scope stores the projects the caller reaches, for routes whose answer is filtered by project.
	Scope() gin.HandlerFunc
	// ConnectionHost admits a change of a stored connection's endpoint or proxy only to callers who reach every
	// project that uses the connection. param is the URL parameter of the connection id.
	ConnectionHost(pluginName, param string, stored projectguard.StoredHost) gin.HandlerFunc
	// Scopes admits a change of data scopes only to callers who reach every project that uses them.
	Scopes(pluginName string, find projectguard.ScopeFinder) gin.HandlerFunc
	// ConnectionOwner admits callers who reach the project that owns the connection named by the URL parameter param.
	ConnectionOwner(pluginName, param string) gin.HandlerFunc
	// ConnectionUser admits callers who reach the project that owns the connection or one whose blueprint uses it.
	ConnectionUser(pluginName, param string) gin.HandlerFunc
	// ScopeConfig admits a change of a scope config to the connection's owner project, and to callers who reach every
	// project that uses the config.
	ScopeConfig(pluginName, param string, users projectguard.ScopeConfigUsers) gin.HandlerFunc
	// ReachedConnectionScope stores the connections the caller's projects own or use, for routes whose answer lists them.
	ReachedConnectionScope(pluginName string) gin.HandlerFunc
	// WebhookName refuses a non-admin giving a webhook a name that a push by project name looks for.
	WebhookName(param string, stored projectguard.StoredName) gin.HandlerFunc
	// CreateConnection admits a new connection only for a project the caller reaches, and a new webhook only for one
	// that owns none.
	CreateConnection(pluginName string) gin.HandlerFunc
	// ConnectionOwners returns the owner project of every owned connection of the plugin, for the connection list.
	ConnectionOwners(pluginName string) (map[uint64]string, errors.Error)
}

var _ pluginGate = (*projectguard.Guard)(nil)

// projectNameParam is the URL parameter by which plugin routes name a project.
const projectNameParam = "projectName"

// connectionIDParam is the URL parameter by which plugin routes name a connection, and connectionTestResource is the
// resource path that tests a stored connection.
const (
	connectionIDParam      = "connectionId"
	webhookPlugin          = "webhook"
	connectionTestResource = "connections/:connectionId/test"
)

// adminOnlyPluginRoutes are plugin routes, as "METHOD path", that change or list data across every project. The role
// gate alone would let Editors call them. The org CSV exports list the whole user directory, whatever project a person
// belongs to.
var adminOnlyPluginRoutes = map[string]bool{
	"PUT /plugins/org/users.csv":                                  true,
	"PUT /plugins/org/teams.csv":                                  true,
	"PUT /plugins/org/user_account_mapping.csv":                   true,
	"GET /plugins/org/users.csv":                                  true,
	"GET /plugins/org/teams.csv":                                  true,
	"GET /plugins/org/user_account_mapping.csv":                   true,
	"PUT /plugins/org/project_mapping.csv":                        true,
	"GET /plugins/org/project_mapping.csv":                        true,
	"GET /plugins/claude_otel/projects":                           true,
	"PUT /plugins/claude_otel/connections/:connectionId/projects": true,
	// revoking stops a connection's data for every project it is placed in, and hide removes the revoked connection
	"POST /plugins/claude_otel/connections/:connectionId/revoke": true,
	"POST /plugins/claude_otel/connections/:connectionId/hide":   true,
	// each of these changes a connection for every project it is placed in, or reprocesses data across projects, and
	// none of them checks the caller's projects
	"POST /plugins/claude_otel/connections/:connectionId/rotate":            true,
	"POST /plugins/claude_otel/connections/:connectionId/finalize-rotation": true,
	"POST /plugins/claude_otel/connections/:connectionId/apply":             true,
	"PATCH /plugins/claude_otel/connections/:connectionId/organization":     true,
	"POST /plugins/claude_otel/replays":                                     true,
	"POST /plugins/claude_otel/replays/:replayId/cancel":                    true,
	"GET /plugins/claude_otel/replays":                                      true,
	// CI pushes with an API key, which Admins still admits, and the UI never pushes with a session.
	"POST /plugins/webhook/projects/:projectName/deployments":                         true,
	"POST /plugins/webhook/connections/:connectionId/deployments":                     true,
	"POST /plugins/webhook/connections/:connectionId/pull_requests":                   true,
	"POST /plugins/webhook/connections/:connectionId/issues":                          true,
	"POST /plugins/webhook/connections/:connectionId/issue/:issueKey/close":           true,
	"POST /plugins/webhook/:connectionId/deployments":                                 true,
	"POST /plugins/webhook/:connectionId/pull_requests":                               true,
	"POST /plugins/webhook/:connectionId/issues":                                      true,
	"POST /plugins/webhook/:connectionId/issue/:issueKey/close":                       true,
	"POST /plugins/webhook/connections/by-name/:connectionName/deployments":           true,
	"POST /plugins/webhook/connections/by-name/:connectionName/pull_requests":         true,
	"POST /plugins/webhook/connections/by-name/:connectionName/issues":                true,
	"POST /plugins/webhook/connections/by-name/:connectionName/issue/:issueKey/close": true,
	// a webhook's name finds it whatever project owns it; CI calls this with an API key, which Admins admits
	"GET /plugins/webhook/connections/by-name/:connectionName": true,
	// the by-name routes carry no connection id, so the owner check can't run on them
	"PATCH /plugins/webhook/connections/by-name/:connectionName": true,
	// customize adds columns to domain tables and imports CSVs that replace a board's issues, sprints and QA data,
	// whatever project they belong to
	"POST /plugins/customize/:table/fields":                        true,
	"POST /plugins/customize/csvfiles/issues.csv":                  true,
	"POST /plugins/customize/csvfiles/issue_commits.csv":           true,
	"POST /plugins/customize/csvfiles/issue_repo_commits.csv":      true,
	"POST /plugins/customize/csvfiles/issue_changelogs.csv":        true,
	"POST /plugins/customize/csvfiles/issue_worklogs.csv":          true,
	"POST /plugins/customize/csvfiles/sprints.csv":                 true,
	"POST /plugins/customize/csvfiles/qa_apis.csv":                 true,
	"POST /plugins/customize/csvfiles/qa_test_cases.csv":           true,
	"POST /plugins/customize/csvfiles/qa_test_case_executions.csv": true,
}

// credentialReadPluginResources are the GET resources that call the source system with a connection's stored
// credential, so any caller of them reads whatever that credential reaches. Viewers must not call them. The proxy
// routes have a wildcard tail and are matched by usesStoredCredential.
var credentialReadPluginResources = map[string]bool{
	"connections/:connectionId/remote-scopes":        true,
	"connections/:connectionId/search-remote-scopes": true,
	"connections/:connectionId/dev-panel-commits":    true,
	"connections/:connectionId/application-types":    true,
}

// credentialProxyPrefix starts the resource paths that forward a request to the source system.
const credentialProxyPrefix = "connections/:connectionId/proxy/"

// usesStoredCredential reports whether a plugin resource calls the source system with a connection's stored credential.
func usesStoredCredential(resourcePath string) bool {
	return credentialReadPluginResources[resourcePath] || strings.HasPrefix(resourcePath, credentialProxyPrefix)
}

// connectionUserPluginResources are the plugin resources, as "METHOD resource path", that a project may call on a
// connection it uses but does not own. Every other route with a connection id is for the owner project, so a route added
// later is closed to the others until it is listed here.
var connectionUserPluginResources = map[string]bool{
	"GET connections/:connectionId":                                   true,
	"GET connections/:connectionId/remote-scopes":                     true,
	"GET connections/:connectionId/search-remote-scopes":              true,
	"GET connections/:connectionId/application-types":                 true,
	"GET connections/:connectionId/dev-panel-commits":                 true,
	"GET connections/:connectionId/scopes":                            true,
	"PUT connections/:connectionId/scopes":                            true,
	"GET connections/:connectionId/scopes/:scopeId":                   true,
	"PATCH connections/:connectionId/scopes/:scopeId":                 true,
	"GET connections/:connectionId/scopes/*scopeId":                   true,
	"PATCH connections/:connectionId/scopes/*scopeId":                 true,
	"GET connections/:connectionId/scopes/:boardId":                   true,
	"PATCH connections/:connectionId/scopes/:boardId":                 true,
	"GET connections/:connectionId/scopes/:scopeId/latest-sync-state": true,
	"GET connections/:connectionId/scope-configs":                     true,
	"POST connections/:connectionId/scope-configs":                    true,
	"GET connections/:connectionId/scope-configs/:scopeConfigId":      true,
	"PATCH connections/:connectionId/scope-configs/:scopeConfigId":    true,
	"GET connections/:connectionId/scope-configs/*scopeConfigId":      true,
	"PATCH connections/:connectionId/scope-configs/*scopeConfigId":    true,
	"GET connections/:connectionId/scope-configs/:id":                 true,
	"PATCH connections/:connectionId/scope-configs/:id":               true,
}

// admitsConnectionUsers reports whether a project that uses a connection without owning it may call a plugin resource.
func admitsConnectionUsers(method, resourcePath string) bool {
	return connectionUserPluginResources[method+" "+resourcePath] ||
		(method == http.MethodGet && strings.HasPrefix(resourcePath, credentialProxyPrefix))
}

// projectListBodyPluginRoutes are plugin routes, as "METHOD path", whose JSON body names projects in a list field.
var projectListBodyPluginRoutes = map[string]string{
	"POST /plugins/claude_otel/connections": "projectNames",
}

func registerPluginEndpoints(r *gin.Engine, basicRes context.BasicRes, gate pluginGate, notices *changeNotices, owners *connectionOwners, pluginName string, apiResources map[string]map[string]plugin.ApiResourceHandler) {
	for resourcePath, resourceHandlers := range apiResources {
		for method, h := range resourceHandlers {
			fullPath := fmt.Sprintf("/plugins/%s/%s", pluginName, resourcePath)
			filter := projectFilterFor(method, fullPath, resourcePath)
			checks := pluginChecks(gate, pluginName, apiResources, method, fullPath, resourcePath)
			if filter != nil {
				checks = append(checks, gate.Scope())
			}
			var names ownerNames
			if listsOwners(pluginName, method, resourcePath) {
				names = func() (map[uint64]string, errors.Error) { return gate.ConnectionOwners(pluginName) }
			}
			r.Handle(method, fullPath, append(checks,
				handlePluginCall(basicRes, notices, owners, pluginName, resourcePath, method, h, filter, names))...)
		}
	}
}

// numericIDParams are the URL parameters of plugin routes that hold a numeric database id.
var numericIDParams = map[string]bool{connectionIDParam: true, "scopeConfigId": true}

// scopeConfigSegments are the path segments after which python plugins put a scope config id in a parameter named id.
var scopeConfigSegments = map[string]bool{"scope-configs": true, "scope-config": true}

// numericIDs refuses a request whose connection or scope config id is not a number with 400, or returns nil when the
// route has no such id. MySQL reads "5abc" as 5, so a handler would change row 5, while the code around it, which parses
// the id, would skip the change notice and the owner cleanup. A wildcard parameter keeps its leading slashes, which the
// handlers trim.
func numericIDs(resourcePath string) gin.HandlerFunc {
	wildcard := map[string]bool{}
	var params []string
	segments := strings.Split(resourcePath, "/")
	for i, segment := range segments {
		if len(segment) < 2 || (segment[0] != ':' && segment[0] != '*') {
			continue
		}
		name := segment[1:]
		if !numericIDParams[name] && !(name == "id" && i > 0 && scopeConfigSegments[segments[i-1]]) {
			continue
		}
		params = append(params, name)
		wildcard[name] = segment[0] == '*'
	}
	if len(params) == 0 {
		return nil
	}
	return func(c *gin.Context) {
		for _, param := range params {
			id := c.Param(param)
			if wildcard[param] {
				id = strings.TrimLeft(id, "/")
			}
			if _, err := strconv.ParseUint(id, 10, 64); err != nil {
				shared.ApiOutputError(c, errors.BadInput.New(param+" must be a number"))
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

// pluginChecks returns the middleware in front of one plugin route: the role check first, then the project checks.
func pluginChecks(gate pluginGate, pluginName string, apiResources map[string]map[string]plugin.ApiResourceHandler, method, fullPath, resourcePath string) []gin.HandlerFunc {
	// The OTLP ingest paths are public: the collector signs in with its own credential, not a session.
	if auth.IsClaudeOtelIngestPath(fullPath) {
		return nil
	}
	var checks []gin.HandlerFunc
	route := method + " " + fullPath
	switch {
	case adminOnlyPluginRoutes[route], method == http.MethodDelete:
		checks = append(checks, gate.Admins())
	case method == http.MethodPost, method == http.MethodPut, method == http.MethodPatch:
		checks = append(checks, gate.Writers())
	case method == http.MethodGet && usesStoredCredential(resourcePath):
		checks = append(checks, gate.Writers())
	}
	owned := pluginName != claudeOtelPlugin
	// first after the role check, so a connection of another project is not found whatever else the request says
	if owned && strings.Contains(resourcePath, ":"+connectionIDParam) {
		if admitsConnectionUsers(method, resourcePath) {
			checks = append(checks, gate.ConnectionUser(pluginName, connectionIDParam))
		} else {
			checks = append(checks, gate.ConnectionOwner(pluginName, connectionIDParam))
		}
	}
	// after the owner check, which answers a non-admin's bad connection id with 404
	if check := numericIDs(resourcePath); check != nil {
		checks = append(checks, check)
	}
	if param, ok := scopeConfigParamOf(resourcePath); ok && owned && method == http.MethodPatch {
		checks = append(checks, gate.ScopeConfig(pluginName, connectionIDParam, scopeConfigUsers(pluginName, param, resourcePath, apiResources)))
	}
	if connectionFilterFor(pluginName, method, resourcePath) != nil || readsConnection(pluginName, method, resourcePath) {
		checks = append(checks, gate.ReachedConnectionScope(pluginName))
	}
	if owned && method == http.MethodPost && resourcePath == connectionsResource {
		checks = append(checks, gate.CreateConnection(pluginName))
	}
	if pluginName == webhookPlugin && ((method == http.MethodPost && resourcePath == connectionsResource) ||
		(method == http.MethodPatch && resourcePath == connectionResource)) {
		checks = append(checks, gate.WebhookName(connectionIDParam, storedNameFrom(pluginName, apiResources)))
	}
	if strings.Contains(resourcePath, ":"+projectNameParam) {
		checks = append(checks, gate.ProjectByName(projectNameParam))
	}
	if field, ok := projectListBodyPluginRoutes[route]; ok {
		checks = append(checks, gate.ProjectsInBody(field))
	}
	if find := scopeFinderFor(pluginName, method, resourcePath, apiResources); find != nil {
		checks = append(checks, gate.Scopes(pluginName, find))
	}
	// editing or testing a stored connection keeps its token, so a new host would receive it. Putting scopes is checked
	// too: a plugin may merge the body over the connection to look the scopes up.
	if (method == http.MethodPatch && resourcePath == connectionResource) ||
		(method == http.MethodPost && resourcePath == connectionTestResource) ||
		(method == http.MethodPut && resourcePath == scopesResource) {
		checks = append(checks, gate.ConnectionHost(pluginName, connectionIDParam, storedHostFrom(pluginName, apiResources)))
	}
	return checks
}

// storedHostFrom reads the endpoint and proxy of a stored connection through the plugin's own GET route for it. A
// plugin without that route, or a connection that does not exist, is not found. Nothing else of the connection, the
// token above all, is read.
func storedHostFrom(pluginName string, apiResources map[string]map[string]plugin.ApiResourceHandler) projectguard.StoredHost {
	return func(connectionID uint64) (projectguard.Host, bool, errors.Error) {
		var stored struct {
			Endpoint string `json:"endpoint"`
			Proxy    string `json:"proxy"`
		}
		found, err := readStoredConnection(pluginName, apiResources, connectionID, &stored)
		if err != nil || !found {
			return projectguard.Host{}, false, err
		}
		return projectguard.Host{Endpoint: stored.Endpoint, Proxy: stored.Proxy}, true, nil
	}
}

// storedNameFrom reads the name of a stored connection.
func storedNameFrom(pluginName string, apiResources map[string]map[string]plugin.ApiResourceHandler) projectguard.StoredName {
	return func(connectionID uint64) (string, bool, errors.Error) {
		var stored struct {
			Name string `json:"name"`
		}
		found, err := readStoredConnection(pluginName, apiResources, connectionID, &stored)
		return stored.Name, found, err
	}
}

// readStoredConnection reads fields of a stored connection into out, through the plugin's own GET route for it. It reports
// false for a plugin without that route and for a connection that does not exist. Read only the fields you need: the
// answer may carry the token.
func readStoredConnection(pluginName string, apiResources map[string]map[string]plugin.ApiResourceHandler, connectionID uint64, out interface{}) (bool, errors.Error) {
	handler := apiResources[connectionResource][http.MethodGet]
	if handler == nil {
		return false, nil
	}
	output, err := handler(&plugin.ApiResourceInput{Params: map[string]string{
		"plugin":          pluginName,
		connectionIDParam: strconv.FormatUint(connectionID, 10),
	}})
	if err != nil {
		if err.GetType() == errors.NotFound {
			return false, nil
		}
		return false, err
	}
	if output == nil || output.Body == nil {
		return false, nil
	}
	raw, marshalErr := json.Marshal(output.Body)
	if marshalErr != nil {
		return false, errors.Default.Wrap(marshalErr, "read the stored connection")
	}
	if unmarshalErr := json.Unmarshal(raw, out); unmarshalErr != nil {
		return false, errors.Default.Wrap(unmarshalErr, "read the stored connection")
	}
	return true, nil
}

func handlePluginCall(basicRes context.BasicRes, notices *changeNotices, owners *connectionOwners, pluginName, resourcePath, method string, handler plugin.ApiResourceHandler, filter projectFilter, names ownerNames) func(c *gin.Context) {
	ownedFilter := connectionFilterFor(pluginName, method, resourcePath)
	return func(c *gin.Context) {
		var err errors.Error
		input := &plugin.ApiResourceInput{}
		input.Params = make(map[string]string)
		if len(c.Params) > 0 {
			for _, param := range c.Params {
				input.Params[param.Key] = param.Value
			}
		}
		input.Params["plugin"] = pluginName
		input.Query = c.Request.URL.Query()
		user, exist := shared.GetUser(c)
		if !exist {
			basicRes.GetLogger().Debug("user doesn't exist")
		} else {
			input.User = user
		}
		// An API key has no principal, so IsCustomerAdmin stays false for it and every plugin endpoint gated on it
		// stays forbidden. This is deliberate: failing closed on a data-access boundary is correct, even though it
		// makes such an endpoint unreachable by key.
		principal, principalErr := access.Default().CurrentPrincipal(c)
		if principalErr != nil {
			principal = nil
		}
		input.IsCustomerAdmin = principal.IsAdmin()
		if c.Request.Body != nil {
			contentType := c.Request.Header.Get("Content-Type")
			if strings.HasPrefix(contentType, "multipart/form-data;") || strings.HasPrefix(contentType, "application/x-protobuf") {
				input.Request = c.Request
			} else {
				shouldBindJSONErr := c.ShouldBindJSON(&input.Body)
				if shouldBindJSONErr != nil && shouldBindJSONErr.Error() != "EOF" {
					shared.ApiOutputError(c, errors.BadInput.Wrap(shouldBindJSONErr, shared.BadRequestBody))
					return
				}
			}
		}
		// scope-duplicates leaves the connection in the query out of its answer, so an unreached one is not found
		if ownedFilter != nil && resourcePath == scopeDuplicatesResource {
			id, parseErr := strconv.ParseUint(input.Query.Get(connectionIDParam), 10, 64)
			if parseErr == nil && !shared.GetConnectionScope(c).Allows(id) {
				projectguard.ConnectionNotFound(c)
				return
			}
		}
		owner, ownerErr := owners.before(pluginName, resourcePath, method, input)
		if ownerErr != nil {
			shared.ApiOutputError(c, ownerErr)
			return
		}
		output, err := handler(input)
		if err == nil {
			if ownerErr := owners.after(pluginName, resourcePath, method, owner, input, output); ownerErr != nil {
				shared.ApiOutputError(c, ownerErr)
				return
			}
		}
		if err == nil && principal != nil {
			notices.after(principal, pluginName, resourcePath, method, input, output)
		}
		// a caller who does not reach every project sees only their own in the answer
		if err == nil && filter != nil && !asksSyncState(c, resourcePath) && output != nil && output.Body != nil {
			if scope := shared.GetProjectScope(c); !scope.All {
				filtered, filterErr := applyProjectFilter(output.Body, filter, scope.Allows)
				if filterErr != nil {
					shared.ApiOutputError(c, errors.Default.Wrap(filterErr, "error filtering the answer by project"))
					return
				}
				output.Body = filtered
			}
		}
		// a caller who does not own every connection sees only their projects' own, also beside an error
		if ownedFilter != nil && output != nil {
			if scope := shared.GetConnectionScope(c); !scope.All {
				if err != nil {
					output = nil
				} else {
					filtered, filterErr := applyConnectionFilter(output.Body, input.Query, ownedFilter, scope.Allows)
					if filterErr != nil {
						shared.ApiOutputError(c, errors.Default.Wrap(filterErr, "error filtering the answer by connection"))
						return
					}
					output.Body = filtered
				}
			}
		}
		// after the filter above, so a name is given only for a connection the caller sees
		if names != nil && err == nil && output != nil {
			named, namesErr := addOwnerProjects(output.Body, names, shared.GetConnectionScope(c))
			if namesErr != nil {
				shared.ApiOutputError(c, errors.Default.Wrap(namesErr, "error naming the owner projects of the connections"))
				return
			}
			output.Body = named
		}
		if err == nil && output != nil && readsConnection(pluginName, method, resourcePath) {
			id, _ := strconv.ParseUint(input.Params[connectionIDParam], 10, 64)
			if !shared.GetConnectionScope(c).Owns(id) {
				cut, cutErr := withoutOwnerFields(output.Body)
				if cutErr != nil {
					shared.ApiOutputError(c, errors.Default.Wrap(cutErr, "error hiding the owner's fields of a connection"))
					return
				}
				output.Body = cut
			}
		}
		if err != nil {
			err = shared.NormalizeError(err)
			if output != nil && output.Body != nil {
				logruslog.Global.Error(err, "")
				// helpers build these bodies from err.Error(), which carries the
				// full wrap chain; keep only the client-safe message
				if body, ok := output.Body.(*shared.ApiBody); ok {
					body.Message = shared.SafeErrorMessage(err)
					body.Causes = nil
				}
				shared.ApiOutputSuccess(c, output.Body, err.GetType().GetHttpCode())
			} else {
				shared.ApiOutputError(c, err)
			}
		} else if output != nil {
			status := output.Status
			if status < http.StatusContinue {
				status = http.StatusOK
			}
			if output.Header != nil {
				for k, vs := range output.Header {
					for _, v := range vs {
						c.Header(k, v)
					}
				}
			}
			if output.File != nil {
				c.Data(status, output.File.ContentType, output.File.Data)
				return
			}
			if blob, ok := output.Body.([]byte); ok && output.ContentType != "" {
				c.Data(status, output.ContentType, blob)
			} else {
				shared.ApiOutputSuccess(c, output.Body, status)
			}
		} else {
			shared.ApiOutputSuccess(c, nil, http.StatusOK)
		}
	}
}
