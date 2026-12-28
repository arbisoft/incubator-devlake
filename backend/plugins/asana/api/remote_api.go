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
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	dsmodels "github.com/apache/incubator-devlake/helpers/pluginhelper/api/models"
	"github.com/apache/incubator-devlake/plugins/asana/models"
	"github.com/apache/incubator-devlake/server/api/shared"
)

type asanaProjectSource string

const (
	asanaProjectSourceOwned  asanaProjectSource = ""       // GET teams/{gid}/projects
	asanaProjectSourceShared asanaProjectSource = "shared" // GET memberships
)

const asanaProjectFields = "name,resource_type,archived,permalink_url,workspace,team"

const maxAsanaErrorBody = 64 * 1024

type AsanaRemotePagination struct {
	Offset string             `json:"offset"`
	Limit  int                `json:"limit"`
	Source asanaProjectSource `json:"source,omitempty"`
}

// Response types for Asana API
type asanaWorkspaceResponse struct {
	Gid            string `json:"gid"`
	Name           string `json:"name"`
	ResourceType   string `json:"resource_type"`
	IsOrganization bool   `json:"is_organization"`
}

type asanaWorkspacesListResponse struct {
	Data     []asanaWorkspaceResponse `json:"data"`
	NextPage *asanaNextPage           `json:"next_page"`
}

type asanaNextPage struct {
	Offset string `json:"offset"`
	Path   string `json:"path"`
	URI    string `json:"uri"`
}

type asanaTeamResponse struct {
	Gid          string `json:"gid"`
	Name         string `json:"name"`
	ResourceType string `json:"resource_type"`
	Description  string `json:"description"`
	PermalinkUrl string `json:"permalink_url"`
}

type asanaTeamsListResponse struct {
	Data     []asanaTeamResponse `json:"data"`
	NextPage *asanaNextPage      `json:"next_page"`
}

type asanaPortfolioResponse struct {
	Gid          string `json:"gid"`
	Name         string `json:"name"`
	ResourceType string `json:"resource_type"`
	PermalinkUrl string `json:"permalink_url"`
}

type asanaPortfoliosListResponse struct {
	Data     []asanaPortfolioResponse `json:"data"`
	NextPage *asanaNextPage           `json:"next_page"`
}

type asanaGoalResponse struct {
	Gid          string `json:"gid"`
	Name         string `json:"name"`
	ResourceType string `json:"resource_type"`
	Notes        string `json:"notes"`
}

type asanaGoalsListResponse struct {
	Data     []asanaGoalResponse `json:"data"`
	NextPage *asanaNextPage      `json:"next_page"`
}

type asanaProjectResponse struct {
	Gid          string `json:"gid"`
	Name         string `json:"name"`
	ResourceType string `json:"resource_type"`
	Archived     bool   `json:"archived"`
	PermalinkUrl string `json:"permalink_url"`
	Workspace    *struct {
		Gid string `json:"gid"`
	} `json:"workspace"`
	Team *struct {
		Gid  string `json:"gid"`
		Name string `json:"name"`
	} `json:"team"`
}

type asanaProjectsListResponse struct {
	Data     []asanaProjectResponse `json:"data"`
	NextPage *asanaNextPage         `json:"next_page"`
}

type asanaProjectMembershipsListResponse struct {
	Data []struct {
		Parent *asanaProjectResponse `json:"parent"`
	} `json:"data"`
	NextPage *asanaNextPage `json:"next_page"`
}

type asanaErrorResponse struct {
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func decodeAsanaResponse(res *http.Response, out interface{}, decodeFailure string) errors.Error {
	if res.StatusCode < http.StatusBadRequest {
		if err := api.UnmarshalResponse(res, out); err != nil {
			return errors.Default.Wrap(err, decodeFailure)
		}
		return nil
	}
	defer res.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(res.Body, maxAsanaErrorBody))
	if readErr != nil {
		return errors.Default.Wrap(readErr, "failed to read Asana error response")
	}
	message := http.StatusText(res.StatusCode)
	var response asanaErrorResponse
	if json.Unmarshal(body, &response) == nil && len(response.Errors) > 0 && response.Errors[0].Message != "" {
		message = response.Errors[0].Message
	}
	code := res.StatusCode
	// 401 and 403 become 400 to avoid the browser's Basic Auth dialog
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		code = http.StatusBadRequest
	}
	return errors.HttpStatus(code).New(
		fmt.Sprintf("Asana API returned %d: %s", res.StatusCode, message),
		errors.WithData(&shared.ApiBody{Code: res.StatusCode}),
	)
}

// withAsanaErrorCode puts Asana's own status in the body, where the config-ui picks its message from
func withAsanaErrorCode(output *plugin.ApiResourceOutput, err errors.Error) (*plugin.ApiResourceOutput, errors.Error) {
	if err != nil {
		if body, ok := err.GetData().(*shared.ApiBody); ok {
			return &plugin.ApiResourceOutput{Body: body}, err
		}
	}
	return output, err
}

type asanaScopeEntry = dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]

// collectAsanaPages reads on until it has a full page, because the picker asks for more only once its column can scroll
func collectAsanaPages(
	page AsanaRemotePagination,
	list func(page AsanaRemotePagination) ([]asanaScopeEntry, *AsanaRemotePagination, errors.Error),
) (
	children []asanaScopeEntry,
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	for {
		rows, next, err := list(page)
		if err != nil {
			if len(children) == 0 {
				return nil, nil, err
			}
			basicRes.GetLogger().Warn(err, "listed %d Asana projects, but a later page failed", len(children))
			return children, &page, nil
		}
		children = append(children, rows...)
		if next == nil || len(children) >= page.Limit {
			return children, next, nil
		}
		page = *next
	}
}

// Scope type constants
const (
	ScopeTypeTeam      = "team"
	ScopeTypePortfolio = "portfolio"
	ScopeTypeGoal      = "goal"
	ScopeTypeProject   = "project"
)

func listAsanaRemoteScopes(
	connection *models.AsanaConnection,
	apiClient plugin.ApiClient,
	groupId string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	if page.Limit == 0 {
		page.Limit = 100
	}

	// Level 1: No groupId - list workspaces
	if groupId == "" {
		return listAsanaWorkspaces(apiClient, page)
	}

	// Parse hierarchical groupId
	// Format examples:
	// - "workspace/{gid}" -> show Teams, Portfolios, Goals, All projects options
	// - "workspace/{gid}/project" -> list all projects in workspace
	// - "workspace/{gid}/team/{teamGid}" -> list projects in team
	// - "workspace/{gid}/portfolio/{portfolioGid}" -> list projects in portfolio
	// - "workspace/{gid}/goal/{goalGid}" -> list projects for goal

	if strings.HasPrefix(groupId, "workspace/") {
		parts := strings.Split(groupId[10:], "/") // Remove "workspace/" prefix

		if len(parts) == 1 {
			// Level 2: Workspace selected - show Teams, Portfolios, Goals, All projects as categories
			workspaceGid := parts[0]
			return listAsanaScopeCategories(apiClient, workspaceGid, page)
		}

		if len(parts) >= 3 {
			workspaceGid := parts[0]
			scopeType := parts[1]
			scopeGid := parts[2]

			switch scopeType {
			case ScopeTypeTeam:
				// Level 4: List projects in team
				return listAsanaTeamProjects(apiClient, workspaceGid, scopeGid, page)
			case ScopeTypePortfolio:
				// Level 4: List projects in portfolio
				return listAsanaPortfolioProjects(apiClient, workspaceGid, scopeGid, page)
			case ScopeTypeGoal:
				// Level 4: List projects for goal
				return listAsanaGoalProjects(apiClient, workspaceGid, scopeGid, page)
			}
		}

		if len(parts) == 2 {
			workspaceGid := parts[0]
			scopeType := parts[1]

			switch scopeType {
			case ScopeTypeTeam:
				// Level 3: List all teams
				return listAsanaTeams(apiClient, workspaceGid, page)
			case ScopeTypePortfolio:
				// Level 3: List all portfolios
				return listAsanaPortfolios(apiClient, workspaceGid, page)
			case ScopeTypeGoal:
				// Level 3: List all goals
				return listAsanaGoals(apiClient, workspaceGid, page)
			case ScopeTypeProject:
				// Level 3: List all projects
				return listAsanaWorkspaceProjects(apiClient, workspaceGid, page)
			}
		}
	}

	return nil, nil, errors.BadInput.New("invalid groupId format")
}

// Level 1: List workspaces
func listAsanaWorkspaces(
	apiClient plugin.ApiClient,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	workspaces, nextPage, err := fetchAsanaWorkspaces(apiClient, page)
	if err != nil {
		return nil, nil, err
	}

	for _, workspace := range workspaces {
		groupId := fmt.Sprintf("workspace/%s", workspace.Gid)
		children = append(children, dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]{
			Type:     api.RAS_ENTRY_TYPE_GROUP,
			ParentId: nil, // Root level, no parent
			Id:       groupId,
			Name:     workspace.Name,
			FullName: workspace.Name,
		})
	}

	return children, nextPage, nil
}

func fetchAsanaWorkspaces(
	apiClient plugin.ApiClient,
	page AsanaRemotePagination,
) (
	workspaces []asanaWorkspaceResponse,
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	query := url.Values{}
	query.Set("limit", fmt.Sprintf("%d", page.Limit))
	query.Set("opt_fields", "name,resource_type,is_organization")
	if page.Offset != "" {
		query.Set("offset", page.Offset)
	}

	res, err := apiClient.Get("workspaces", query, nil)
	if err != nil {
		return nil, nil, errors.Default.Wrap(err, "failed to fetch workspaces from Asana API")
	}

	var response asanaWorkspacesListResponse
	err = decodeAsanaResponse(res, &response, "failed to unmarshal Asana workspaces response")
	if err != nil {
		return nil, nil, err
	}

	if response.NextPage != nil && response.NextPage.Offset != "" {
		nextPage = &AsanaRemotePagination{
			Offset: response.NextPage.Offset,
			Limit:  page.Limit,
		}
	}

	return response.Data, nextPage, nil
}

// Level 2: Show scope categories (Teams, Portfolios, Goals, All projects)
func listAsanaScopeCategories(
	apiClient plugin.ApiClient,
	workspaceGid string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	// Parent is the workspace
	parentId := fmt.Sprintf("workspace/%s", workspaceGid)

	// Return the categories: Teams, Portfolios, Goals, All projects
	children = []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]{
		{
			Type:     api.RAS_ENTRY_TYPE_GROUP,
			ParentId: &parentId,
			Id:       fmt.Sprintf("workspace/%s/%s", workspaceGid, ScopeTypeTeam),
			Name:     "🏢 Teams",
			FullName: "Teams",
		},
		{
			Type:     api.RAS_ENTRY_TYPE_GROUP,
			ParentId: &parentId,
			Id:       fmt.Sprintf("workspace/%s/%s", workspaceGid, ScopeTypePortfolio),
			Name:     "📁 Portfolios",
			FullName: "Portfolios",
		},
		{
			Type:     api.RAS_ENTRY_TYPE_GROUP,
			ParentId: &parentId,
			Id:       fmt.Sprintf("workspace/%s/%s", workspaceGid, ScopeTypeGoal),
			Name:     "🎯 Goals",
			FullName: "Goals",
		},
		{
			Type:     api.RAS_ENTRY_TYPE_GROUP,
			ParentId: &parentId,
			Id:       fmt.Sprintf("workspace/%s/%s", workspaceGid, ScopeTypeProject),
			Name:     "📋 All projects",
			FullName: "All projects",
		},
	}

	return children, nil, nil
}

// Level 3: List teams in workspace
func listAsanaTeams(
	apiClient plugin.ApiClient,
	workspaceGid string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	// Parent is the "Teams" category
	parentId := fmt.Sprintf("workspace/%s/%s", workspaceGid, ScopeTypeTeam)

	query := url.Values{}
	query.Set("limit", fmt.Sprintf("%d", page.Limit))
	query.Set("opt_fields", "name,resource_type,description,permalink_url")
	if page.Offset != "" {
		query.Set("offset", page.Offset)
	}

	apiPath := fmt.Sprintf("workspaces/%s/teams", workspaceGid)
	res, err := apiClient.Get(apiPath, query, nil)
	if err != nil {
		return nil, nil, errors.Default.Wrap(err, "failed to fetch teams from Asana API")
	}

	var response asanaTeamsListResponse
	err = decodeAsanaResponse(res, &response, "failed to unmarshal Asana teams response")
	if err != nil {
		return nil, nil, err
	}

	for _, team := range response.Data {
		groupId := fmt.Sprintf("workspace/%s/%s/%s", workspaceGid, ScopeTypeTeam, team.Gid)
		children = append(children, dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]{
			Type:     api.RAS_ENTRY_TYPE_GROUP,
			ParentId: &parentId,
			Id:       groupId,
			Name:     team.Name,
			FullName: team.Name,
		})
	}

	if response.NextPage != nil && response.NextPage.Offset != "" {
		nextPage = &AsanaRemotePagination{
			Offset: response.NextPage.Offset,
			Limit:  page.Limit,
		}
	}

	return children, nextPage, nil
}

// Level 3: List portfolios in workspace
func listAsanaPortfolios(
	apiClient plugin.ApiClient,
	workspaceGid string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	// Parent is the "Portfolios" category
	parentId := fmt.Sprintf("workspace/%s/%s", workspaceGid, ScopeTypePortfolio)

	query := url.Values{}
	query.Set("limit", fmt.Sprintf("%d", page.Limit))
	query.Set("workspace", workspaceGid)
	query.Set("owner", "me")
	query.Set("opt_fields", "name,resource_type,permalink_url")
	if page.Offset != "" {
		query.Set("offset", page.Offset)
	}

	res, err := apiClient.Get("portfolios", query, nil)
	if err != nil {
		return nil, nil, errors.Default.Wrap(err, "failed to fetch portfolios from Asana API")
	}

	var response asanaPortfoliosListResponse
	err = decodeAsanaResponse(res, &response, "failed to unmarshal Asana portfolios response")
	if err != nil {
		return nil, nil, err
	}

	for _, portfolio := range response.Data {
		groupId := fmt.Sprintf("workspace/%s/%s/%s", workspaceGid, ScopeTypePortfolio, portfolio.Gid)
		children = append(children, dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]{
			Type:     api.RAS_ENTRY_TYPE_GROUP,
			ParentId: &parentId,
			Id:       groupId,
			Name:     portfolio.Name,
			FullName: portfolio.Name,
		})
	}

	if response.NextPage != nil && response.NextPage.Offset != "" {
		nextPage = &AsanaRemotePagination{
			Offset: response.NextPage.Offset,
			Limit:  page.Limit,
		}
	}

	return children, nextPage, nil
}

// Level 3: List goals in workspace
func listAsanaGoals(
	apiClient plugin.ApiClient,
	workspaceGid string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	// Parent is the "Goals" category
	parentId := fmt.Sprintf("workspace/%s/%s", workspaceGid, ScopeTypeGoal)

	query := url.Values{}
	query.Set("limit", fmt.Sprintf("%d", page.Limit))
	query.Set("workspace", workspaceGid)
	query.Set("opt_fields", "name,resource_type,notes")
	if page.Offset != "" {
		query.Set("offset", page.Offset)
	}

	res, err := apiClient.Get("goals", query, nil)
	if err != nil {
		return nil, nil, errors.Default.Wrap(err, "failed to fetch goals from Asana API")
	}

	var response asanaGoalsListResponse
	err = decodeAsanaResponse(res, &response, "failed to unmarshal Asana goals response")
	if err != nil {
		return nil, nil, err
	}

	for _, goal := range response.Data {
		groupId := fmt.Sprintf("workspace/%s/%s/%s", workspaceGid, ScopeTypeGoal, goal.Gid)
		children = append(children, dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]{
			Type:     api.RAS_ENTRY_TYPE_GROUP,
			ParentId: &parentId,
			Id:       groupId,
			Name:     goal.Name,
			FullName: goal.Name,
		})
	}

	if response.NextPage != nil && response.NextPage.Offset != "" {
		nextPage = &AsanaRemotePagination{
			Offset: response.NextPage.Offset,
			Limit:  page.Limit,
		}
	}

	return children, nextPage, nil
}

// Level 4: List projects in a team
func listAsanaTeamProjects(
	apiClient plugin.ApiClient,
	workspaceGid string,
	teamGid string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	// Parent is the specific team
	parentId := fmt.Sprintf("workspace/%s/%s/%s", workspaceGid, ScopeTypeTeam, teamGid)

	return collectAsanaPages(page, func(page AsanaRemotePagination) ([]asanaScopeEntry, *AsanaRemotePagination, errors.Error) {
		if page.Source == asanaProjectSourceShared {
			return listAsanaSharedProjects(apiClient, workspaceGid, teamGid, &parentId, page)
		}
		rows, next, err := listAsanaProjectsAt(apiClient, fmt.Sprintf("teams/%s/projects", teamGid), workspaceGid, &parentId, page)
		if err == nil && next == nil {
			next = &AsanaRemotePagination{Limit: page.Limit, Source: asanaProjectSourceShared}
		}
		return rows, next, err
	})
}

// Projects shared with a team that the team does not own
func listAsanaSharedProjects(
	apiClient plugin.ApiClient,
	workspaceGid string,
	teamGid string,
	parentId *string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	query := url.Values{}
	query.Set("member", teamGid)
	query.Set("resource_subtype", "project_membership")
	query.Set("limit", fmt.Sprintf("%d", page.Limit))
	query.Set("opt_fields", "parent."+strings.ReplaceAll(asanaProjectFields, ",", ",parent."))
	if page.Offset != "" {
		query.Set("offset", page.Offset)
	}

	res, err := apiClient.Get("memberships", query, nil)
	if err != nil {
		return nil, nil, errors.Default.Wrap(err, "failed to fetch team memberships from Asana API")
	}

	var response asanaProjectMembershipsListResponse
	err = decodeAsanaResponse(res, &response, "failed to unmarshal Asana team memberships response")
	if err != nil {
		return nil, nil, err
	}

	var projects []asanaProjectResponse
	for _, membership := range response.Data {
		project := membership.Parent
		if project == nil || (project.Team != nil && project.Team.Gid == teamGid) {
			continue
		}
		projects = append(projects, *project)
	}
	children = convertProjectsToScopes(projects, workspaceGid, parentId)

	if response.NextPage != nil && response.NextPage.Offset != "" {
		nextPage = &AsanaRemotePagination{
			Offset: response.NextPage.Offset,
			Limit:  page.Limit,
			Source: asanaProjectSourceShared,
		}
	}

	return children, nextPage, nil
}

// Level 4: List projects in a portfolio
func listAsanaPortfolioProjects(
	apiClient plugin.ApiClient,
	workspaceGid string,
	portfolioGid string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	// Parent is the specific portfolio
	parentId := fmt.Sprintf("workspace/%s/%s/%s", workspaceGid, ScopeTypePortfolio, portfolioGid)

	apiPath := fmt.Sprintf("portfolios/%s/items", portfolioGid)
	return collectAsanaPages(page, func(page AsanaRemotePagination) ([]asanaScopeEntry, *AsanaRemotePagination, errors.Error) {
		return listAsanaProjectsAt(apiClient, apiPath, workspaceGid, &parentId, page)
	})
}

// Level 3: List all projects in a workspace
func listAsanaWorkspaceProjects(
	apiClient plugin.ApiClient,
	workspaceGid string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	parentId := fmt.Sprintf("workspace/%s/%s", workspaceGid, ScopeTypeProject)
	apiPath := fmt.Sprintf("workspaces/%s/projects", workspaceGid)
	return listAsanaProjectsAt(apiClient, apiPath, workspaceGid, &parentId, page)
}

func listAsanaProjectsAt(
	apiClient plugin.ApiClient,
	apiPath string,
	workspaceGid string,
	parentId *string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	query := url.Values{}
	query.Set("limit", fmt.Sprintf("%d", page.Limit))
	query.Set("opt_fields", asanaProjectFields)
	if page.Offset != "" {
		query.Set("offset", page.Offset)
	}

	res, err := apiClient.Get(apiPath, query, nil)
	if err != nil {
		return nil, nil, errors.Default.Wrap(err, "failed to fetch projects from Asana API")
	}

	var response asanaProjectsListResponse
	err = decodeAsanaResponse(res, &response, "failed to unmarshal Asana projects response")
	if err != nil {
		return nil, nil, err
	}

	children = convertProjectsToScopes(response.Data, workspaceGid, parentId)

	if response.NextPage != nil && response.NextPage.Offset != "" {
		nextPage = &AsanaRemotePagination{
			Offset: response.NextPage.Offset,
			Limit:  page.Limit,
		}
	}

	return children, nextPage, nil
}

// Level 4: List projects associated with a goal
func listAsanaGoalProjects(
	apiClient plugin.ApiClient,
	workspaceGid string,
	goalGid string,
	page AsanaRemotePagination,
) (
	children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	nextPage *AsanaRemotePagination,
	err errors.Error,
) {
	// Parent is the specific goal
	parentId := fmt.Sprintf("workspace/%s/%s/%s", workspaceGid, ScopeTypeGoal, goalGid)

	// supportingWork is not in Asana's public API reference
	apiPath := fmt.Sprintf("goals/%s/supportingWork", goalGid)
	return collectAsanaPages(page, func(page AsanaRemotePagination) ([]asanaScopeEntry, *AsanaRemotePagination, errors.Error) {
		return listAsanaProjectsAt(apiClient, apiPath, workspaceGid, &parentId, page)
	})
}

// Helper function to convert Asana projects to scope entries
func convertProjectsToScopes(
	projects []asanaProjectResponse,
	workspaceGid string,
	parentId *string,
) []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject] {
	var children []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]

	for _, project := range projects {
		// portfolios can hold other portfolios
		if project.ResourceType != ScopeTypeProject {
			continue
		}
		workspaceGidVal := workspaceGid
		if project.Workspace != nil {
			workspaceGidVal = project.Workspace.Gid
		}
		children = append(children, dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]{
			Type:     api.RAS_ENTRY_TYPE_SCOPE,
			ParentId: parentId,
			Id:       project.Gid,
			Name:     project.Name,
			FullName: project.Name,
			Data: &models.AsanaProject{
				Gid:          project.Gid,
				Name:         project.Name,
				ResourceType: project.ResourceType,
				Archived:     project.Archived,
				PermalinkUrl: project.PermalinkUrl,
				WorkspaceGid: workspaceGidVal,
			},
		})
	}

	return children
}

// RemoteScopes list all available scopes (projects) for this connection
// @Summary list all available scopes (projects) for this connection
// @Description list all available scopes (projects) for this connection
// @Tags plugins/asana
// @Accept application/json
// @Param connectionId path int false "connection ID"
// @Param groupId query string false "group ID"
// @Param pageToken query string false "page Token"
// @Success 200  {object} RemoteScopesOutput
// @Failure 400  {object} shared.ApiBody "Bad Request"
// @Failure 500  {object} shared.ApiBody "Internal Error"
// @Router /plugins/asana/connections/{connectionId}/remote-scopes [GET]
func RemoteScopes(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	return withAsanaErrorCode(raScopeList.Get(input))
}

// searchAsanaRemoteScopes searches projects by name across all workspaces
func searchAsanaRemoteScopes(
	apiClient plugin.ApiClient,
	params *dsmodels.DsRemoteApiScopeSearchParams,
) (
	[]dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	errors.Error,
) {
	var projects []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]
	var searchErr errors.Error
	searched := 0
	workspacePage := &AsanaRemotePagination{Limit: 100}
	for workspacePage != nil {
		workspaces, next, err := fetchAsanaWorkspaces(apiClient, *workspacePage)
		if err != nil {
			return nil, err
		}
		for _, workspace := range workspaces {
			found, err := searchAsanaWorkspaceProjects(apiClient, workspace.Gid, params.Search)
			if err != nil {
				basicRes.GetLogger().Warn(err, "Asana project search skipped workspace %s", workspace.Gid)
				searchErr = err
				continue
			}
			searched++
			projects = append(projects, found...)
		}
		workspacePage = next
	}
	if searched == 0 && searchErr != nil {
		return nil, searchErr
	}

	// typeahead has no paging, so page over the merged list
	page, pageSize := params.Page, params.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 50
	}
	if page-1 > len(projects)/pageSize {
		return []dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]{}, nil
	}
	projects = projects[(page-1)*pageSize:]
	if len(projects) > pageSize {
		projects = projects[:pageSize]
	}
	return projects, nil
}

func searchAsanaWorkspaceProjects(
	apiClient plugin.ApiClient,
	workspaceGid string,
	search string,
) (
	[]dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject],
	errors.Error,
) {
	query := url.Values{}
	query.Set("resource_type", "project")
	query.Set("query", search)
	query.Set("count", "100")
	query.Set("opt_fields", asanaProjectFields)

	res, err := apiClient.Get(fmt.Sprintf("workspaces/%s/typeahead", workspaceGid), query, nil)
	if err != nil {
		return nil, errors.Default.Wrap(err, "failed to search projects with Asana API")
	}

	var response asanaProjectsListResponse
	err = decodeAsanaResponse(res, &response, "failed to unmarshal Asana typeahead response")
	if err != nil {
		return nil, err
	}

	return convertProjectsToScopes(response.Data, workspaceGid, nil), nil
}

// SearchRemoteScopes searches projects by name for this connection
// @Summary search scopes (projects) for this connection
// @Description search scopes (projects) for this connection
// @Tags plugins/asana
// @Accept application/json
// @Param connectionId path int false "connection ID"
// @Param search query string true "search keyword"
// @Param page query int false "page number"
// @Param pageSize query int false "page size"
// @Success 200  {object} dsmodels.DsRemoteApiScopeList[models.AsanaProject] "the parentIds are always null"
// @Failure 400  {object} shared.ApiBody "Bad Request"
// @Failure 500  {object} shared.ApiBody "Internal Error"
// @Router /plugins/asana/connections/{connectionId}/search-remote-scopes [GET]
func SearchRemoteScopes(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	return withAsanaErrorCode(raScopeSearch.Get(input))
}

func Proxy(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	return raProxy.Proxy(input)
}
