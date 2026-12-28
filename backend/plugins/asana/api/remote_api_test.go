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
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	helper "github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	dsmodels "github.com/apache/incubator-devlake/helpers/pluginhelper/api/models"
	contextimpl "github.com/apache/incubator-devlake/impls/context"
	"github.com/apache/incubator-devlake/impls/logruslog"
	"github.com/apache/incubator-devlake/plugins/asana/models"
	"github.com/apache/incubator-devlake/server/api/shared"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type projectEntry = dsmodels.DsRemoteApiScopeListEntry[models.AsanaProject]

func newTestClient(t *testing.T, handler http.HandlerFunc) plugin.ApiClient {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	br := contextimpl.NewDefaultBasicRes(viper.New(), logruslog.Global, nil)
	basicRes = br
	connection := &models.AsanaConnection{AsanaConn: models.AsanaConn{
		RestConnection: helper.RestConnection{Endpoint: server.URL},
		Token:          "test-token",
	}}
	apiClient, err := helper.NewApiClientFromConnection(context.TODO(), br, connection)
	require.NoError(t, err)
	return apiClient
}

func unexpected(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Errorf("unexpected request %s", r.URL.String())
	w.WriteHeader(http.StatusTeapot)
}

func projectJSON(gid, name, teamGid string) string {
	team := "null"
	if teamGid != "" {
		team = fmt.Sprintf(`{"gid":%q,"resource_type":"team"}`, teamGid)
	}
	return fmt.Sprintf(`{"gid":%q,"name":%q,"resource_type":"project","archived":false,"workspace":{"gid":"100","resource_type":"workspace"},"team":%s}`, gid, name, team)
}

func membershipJSON(project string) string {
	return fmt.Sprintf(`{"gid":"900","resource_type":"membership","parent":%s}`, project)
}

func pageJSON(offset string, items ...string) string {
	next := "null"
	if offset != "" {
		next = fmt.Sprintf(`{"offset":%q,"path":"/next","uri":"https://example.invalid/next"}`, offset)
	}
	return fmt.Sprintf(`{"data":[%s],"next_page":%s}`, strings.Join(items, ","), next)
}

func listTeam(apiClient plugin.ApiClient, page AsanaRemotePagination) ([]projectEntry, *AsanaRemotePagination, errors.Error) {
	return listAsanaRemoteScopes(nil, apiClient, "workspace/100/team/200", page)
}

// walkTeam follows every page and fails on an empty page that has a next page
func walkTeam(t *testing.T, apiClient plugin.ApiClient, limit int) (ids []string, responses int) {
	page := &AsanaRemotePagination{Limit: limit}
	for ; page != nil; responses++ {
		require.Less(t, responses, 10)
		children, next, err := listTeam(apiClient, *page)
		require.NoError(t, err)
		if next != nil {
			require.NotEmpty(t, children)
		}
		for _, child := range children {
			ids = append(ids, child.Id)
		}
		page = next
	}
	return ids, responses
}

func TestTeamListsSharedProject(t *testing.T) {
	apiClient := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/teams/200/projects":
			_, _ = w.Write([]byte(pageJSON("")))
		case "/memberships":
			query := r.URL.Query()
			assert.Equal(t, "200", query.Get("member"))
			assert.Equal(t, "project_membership", query.Get("resource_subtype"))
			assert.Equal(t, "parent.name,parent.resource_type,parent.archived,parent.permalink_url,parent.workspace,parent.team", query.Get("opt_fields"))
			_, _ = w.Write([]byte(pageJSON("", membershipJSON(projectJSON("301", "Shared", "")))))
		default:
			unexpected(t, w, r)
		}
	})

	children, next, err := listTeam(apiClient, AsanaRemotePagination{})
	require.NoError(t, err)
	require.Nil(t, next)
	require.Len(t, children, 1)
	require.Equal(t, "301", children[0].Id)
	require.Equal(t, "Shared", children[0].Name)
	require.Equal(t, "workspace/100/team/200", *children[0].ParentId)
	require.Equal(t, "100", children[0].Data.WorkspaceGid)
}

func TestTeamListsOwnedAndSharedOnce(t *testing.T) {
	apiClient := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/teams/200/projects":
			_, _ = w.Write([]byte(pageJSON("", projectJSON("301", "A", "200"))))
		case "/memberships":
			_, _ = w.Write([]byte(pageJSON("",
				membershipJSON(projectJSON("301", "A", "200")),
				membershipJSON(projectJSON("302", "B", "")))))
		default:
			unexpected(t, w, r)
		}
	})

	ids, responses := walkTeam(t, apiClient, 100)
	require.Equal(t, []string{"301", "302"}, ids)
	require.Equal(t, 1, responses)
}

func TestTeamPagingNeverReturnsEmptyPageWithNext(t *testing.T) {
	apiClient := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		offset := r.URL.Query().Get("offset")
		switch {
		case r.URL.Path == "/teams/200/projects" && offset == "":
			_, _ = w.Write([]byte(pageJSON("owned-2", projectJSON("301", "A", "200"))))
		case r.URL.Path == "/teams/200/projects" && offset == "owned-2":
			_, _ = w.Write([]byte(pageJSON("", projectJSON("302", "B", "200"))))
		case r.URL.Path == "/memberships" && offset == "":
			_, _ = w.Write([]byte(pageJSON("shared-2", membershipJSON(projectJSON("301", "A", "200")))))
		case r.URL.Path == "/memberships" && offset == "shared-2":
			_, _ = w.Write([]byte(pageJSON("", membershipJSON(projectJSON("303", "C", "201")))))
		default:
			unexpected(t, w, r)
		}
	})

	for limit, wantResponses := range map[int]int{1: 3, 100: 1} {
		ids, responses := walkTeam(t, apiClient, limit)
		require.Equal(t, []string{"301", "302", "303"}, ids)
		require.Equal(t, wantResponses, responses)
	}
}

func TestTeamKeepsOwnedProjectsWhenMembershipsFail(t *testing.T) {
	membershipCalls := 0
	apiClient := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/memberships" {
			membershipCalls++
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(pageJSON("", projectJSON("301", "A", "200"))))
	})

	children, next, err := listTeam(apiClient, AsanaRemotePagination{})
	require.NoError(t, err)
	require.Len(t, children, 1)
	require.Equal(t, 1, membershipCalls)
	require.NotNil(t, next)

	_, _, err = listTeam(apiClient, *next)
	require.Error(t, err)
	require.Equal(t, 2, membershipCalls)
}

func TestPortfolioSkipsNestedPortfolios(t *testing.T) {
	apiClient := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("offset") == "" {
			_, _ = w.Write([]byte(pageJSON("p2", `{"gid":"400","name":"Nested","resource_type":"portfolio"}`)))
			return
		}
		_, _ = w.Write([]byte(pageJSON("", projectJSON("301", "A", ""))))
	})

	children, next, err := listAsanaRemoteScopes(nil, apiClient, "workspace/100/portfolio/400", AsanaRemotePagination{})
	require.NoError(t, err)
	require.Nil(t, next)
	require.Len(t, children, 1)
	require.Equal(t, "301", children[0].Id)
}

func TestGoalReturnsTransportError(t *testing.T) {
	apiClient := newTestClient(t, func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	})

	_, _, err := listAsanaRemoteScopes(nil, apiClient, "workspace/100/goal/500", AsanaRemotePagination{})
	require.Error(t, err)
}

func TestAllProjectsListsProjectsWithoutTeam(t *testing.T) {
	apiClient := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/workspaces/100/projects" {
			unexpected(t, w, r)
			return
		}
		if r.URL.Query().Get("offset") == "" {
			_, _ = w.Write([]byte(pageJSON("p2", projectJSON("301", "No team", ""))))
			return
		}
		assert.Equal(t, "p2", r.URL.Query().Get("offset"))
		_, _ = w.Write([]byte(pageJSON("", projectJSON("302", "Owned", "200"))))
	})

	categories, _, err := listAsanaRemoteScopes(nil, apiClient, "workspace/100", AsanaRemotePagination{})
	require.NoError(t, err)
	category := categories[len(categories)-1]
	require.Equal(t, "workspace/100/project", category.Id)
	require.Equal(t, "All projects", category.FullName)

	children, next, err := listAsanaRemoteScopes(nil, apiClient, category.Id, AsanaRemotePagination{})
	require.NoError(t, err)
	require.Len(t, children, 1)
	require.Equal(t, "301", children[0].Id)
	require.Equal(t, category.Id, *children[0].ParentId)
	require.NotNil(t, next)

	children, next, err = listAsanaRemoteScopes(nil, apiClient, category.Id, *next)
	require.NoError(t, err)
	require.Len(t, children, 1)
	require.Equal(t, "302", children[0].Id)
	require.Nil(t, next)
}

func TestAsanaErrorsAreReturned(t *testing.T) {
	const jsonBody = `{"errors":[{"message":"project: Not a recognized ID"}]}`
	cases := []struct {
		status, want int
		body         string
		message      string
	}{
		{http.StatusNotFound, http.StatusNotFound, jsonBody, "project: Not a recognized ID"},
		{http.StatusUnauthorized, http.StatusBadRequest, jsonBody, "project: Not a recognized ID"},
		{http.StatusForbidden, http.StatusBadRequest, jsonBody, "project: Not a recognized ID"},
		{http.StatusPaymentRequired, http.StatusPaymentRequired, jsonBody, "project: Not a recognized ID"},
		{http.StatusInternalServerError, http.StatusInternalServerError, "<html>oops</html>", "Internal Server Error"},
	}
	for _, tc := range cases {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			apiClient := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})

			_, _, err := listTeam(apiClient, AsanaRemotePagination{})
			require.Error(t, err)
			require.Equal(t, tc.want, err.GetType().GetHttpCode())
			require.Contains(t, err.Messages().Get(), fmt.Sprintf("Asana API returned %d: %s", tc.status, tc.message))

			output, err := withAsanaErrorCode(nil, err)
			require.Error(t, err)
			require.Equal(t, tc.status, output.Body.(*shared.ApiBody).Code)
		})
	}
}

func TestSearchFindsProjectsAcrossWorkspaces(t *testing.T) {
	apiClient := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/workspaces":
			if r.URL.Query().Get("offset") == "" {
				_, _ = w.Write([]byte(pageJSON("w2", `{"gid":"100","name":"One","resource_type":"workspace"}`)))
				return
			}
			_, _ = w.Write([]byte(pageJSON("", `{"gid":"101","name":"Two","resource_type":"workspace"}`)))
		case "/workspaces/100/typeahead", "/workspaces/101/typeahead":
			query := r.URL.Query()
			assert.Equal(t, "project", query.Get("resource_type"))
			assert.Equal(t, "road", query.Get("query"))
			assert.Equal(t, "100", query.Get("count"))
			assert.Equal(t, asanaProjectFields, query.Get("opt_fields"))
			if r.URL.Path == "/workspaces/100/typeahead" {
				_, _ = w.Write([]byte(`{"data":[` + projectJSON("301", "Roadmap", "200") + `,` + projectJSON("302", "Roadwork", "") + `]}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[` + projectJSON("303", "Roadshow", "") + `]}`))
		default:
			unexpected(t, w, r)
		}
	})

	cases := []struct {
		name string
		page int
		want []string
	}{
		{"first page", 1, []string{"301", "302"}},
		{"second page", 2, []string{"303"}},
		{"past the end", 3, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			found, err := searchAsanaRemoteScopes(apiClient, &dsmodels.DsRemoteApiScopeSearchParams{Search: "road", Page: tc.page, PageSize: 2})
			require.NoError(t, err)
			ids := []string{}
			for _, entry := range found {
				ids = append(ids, entry.Id)
			}
			require.Equal(t, tc.want, ids)
		})
	}
}

func TestSearchSkipsFailingWorkspace(t *testing.T) {
	cases := []struct {
		name    string
		failing map[string]bool
		want    int
		wantErr bool
	}{
		{"one of two fails", map[string]bool{"/workspaces/100/typeahead": true}, 1, false},
		{"both fail", map[string]bool{"/workspaces/100/typeahead": true, "/workspaces/101/typeahead": true}, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			apiClient := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/workspaces":
					_, _ = w.Write([]byte(pageJSON("", `{"gid":"100","name":"One"}`, `{"gid":"101","name":"Two"}`)))
				case tc.failing[r.URL.Path]:
					w.WriteHeader(http.StatusForbidden)
				default:
					_, _ = w.Write([]byte(`{"data":[` + projectJSON("301", "Roadmap", "") + `]}`))
				}
			})

			found, err := searchAsanaRemoteScopes(apiClient, &dsmodels.DsRemoteApiScopeSearchParams{Search: "road", Page: 1, PageSize: 50})
			require.Equal(t, tc.wantErr, err != nil)
			require.Len(t, found, tc.want)
		})
	}
}
