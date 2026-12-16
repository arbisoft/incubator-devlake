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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/apache/incubator-devlake/server/api/shared"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/plugins/jira/models"
	"github.com/mitchellh/mapstructure"
)

type JiraTestConnResponse struct {
	shared.ApiBody
	Connection *models.JiraConn
}

func testConnection(ctx context.Context, connection models.JiraConn) (*JiraTestConnResponse, errors.Error) {
	// OAuth2 is plugin-specific and is not in MultiAuth's oneof, so validate it
	// separately. Other auth methods keep the existing StructExcept path.
	if connection.IsOAuth2() {
		if err := connection.ValidateConnection(&connection, vld); err != nil {
			return nil, err
		}
	} else if vld != nil {
		e := vld.StructExcept(connection, "BasicAuth", "AccessToken")
		if e != nil {
			return nil, errors.Convert(e)
		}
	}
	// test connection
	apiClient, err := api.NewApiClientFromConnection(ctx, basicRes, &connection)
	if err != nil {
		return nil, err
	}
	// serverInfo checking
	res, err := apiClient.Get("api/2/serverInfo", nil, nil)
	if err != nil {
		return nil, err
	}
	serverInfoFail := "Failed testing the serverInfo: [ " + res.Request.URL.String() + " ]"
	// check if `/rest/` was missing
	// Skip this hint for Atlassian API Gateway endpoints — they already include /rest/ in the path
	// and a 404 on serverInfo there indicates a wrong Cloud ID, not a missing /rest/ segment.
	isGatewayEndpoint := strings.Contains(connection.Endpoint, "api.atlassian.com")
	if res.StatusCode == http.StatusNotFound && !strings.HasSuffix(connection.Endpoint, "/rest/") && !isGatewayEndpoint {
		endpointUrl, err := url.Parse(connection.Endpoint)
		if err != nil {
			return nil, errors.Convert(err)
		}
		refUrl, err := url.Parse("/rest/")
		if err != nil {
			return nil, errors.Convert(err)
		}
		restUrl := endpointUrl.ResolveReference(refUrl)
		return nil, errors.NotFound.New(fmt.Sprintf("Seems like an invalid Endpoint URL, please try %s", restUrl.String()))
	}
	if err := jiraStatusError(res, connection); err != nil {
		return nil, err
	}

	resBody := &models.JiraServerInfo{}
	err = api.UnmarshalResponse(res, resBody)
	if err != nil {
		return nil, errors.Convert(err)
	}
	// check version
	if resBody.DeploymentType == models.DeploymentServer {
		// only support 8.x.x or higher
		if versions := resBody.VersionNumbers; len(versions) == 3 && versions[0] < 7 {
			return nil, errors.Default.New(fmt.Sprintf("%s Support JIRA Server 7+ only", serverInfoFail))
		}
	}

	// verify credential
	getStatusFail := "an error occurred while making request to `/rest/agile/1.0/board`"
	res, err = apiClient.Get("agile/1.0/board", nil, nil)
	if err != nil {
		return nil, errors.Default.Wrap(err, getStatusFail)
	}
	if err := jiraStatusError(res, connection); err != nil {
		return nil, err
	}
	connection = connection.Sanitize()
	body := JiraTestConnResponse{}
	body.Success = true
	body.Message = "success"
	body.Connection = &connection

	return &body, nil
}

// TestConnection test jira connection
// @Summary test jira connection
// @Description Test Jira Connection
// @Tags plugins/jira
// @Param body body models.JiraConn true "json body"
// @Success 200  {object} JiraTestConnResponse "Success"
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Router /plugins/jira/test [POST]
func TestConnection(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	// decode
	var err errors.Error
	var connection models.JiraConn
	e := mapstructure.Decode(input.Body, &connection)
	if e != nil {
		return nil, errors.Convert(e)
	}
	// test connection
	result, err := testConnection(context.TODO(), connection)
	if err != nil {
		return nil, plugin.WrapTestConnectionErrResp(basicRes, err)
	}
	return &plugin.ApiResourceOutput{Body: result, Status: http.StatusOK}, nil
}

// TestExistingConnection test jira connection
// @Summary test jira connection
// @Description Test Jira Connection
// @Tags plugins/jira
// @Param connectionId path int true "connection ID"
// @Success 200  {object} JiraTestConnResponse "Success"
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Router /plugins/jira/connections/{connectionId}/test [POST]
func TestExistingConnection(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	connection, err := dsHelper.ConnApi.GetMergedConnection(input)
	if err != nil {
		return nil, errors.Convert(err)
	}
	// test connection
	if result, err := testConnection(context.TODO(), connection.JiraConn); err != nil {
		return nil, plugin.WrapTestConnectionErrResp(basicRes, err)
	} else {
		return &plugin.ApiResourceOutput{Body: result, Status: http.StatusOK}, nil
	}
}

// @Summary create jira connection
// @Description Create Jira connection
// @Description projectName is the project that owns the connection. Only admins and API keys may leave it out.
// @Tags plugins/jira
// @Param body body models.JiraConnection{projectName=string} true "json body"
// @Success 200  {object} models.JiraConnection
// @Failure 400  {string} errcode.Error "Bad Request, an unknown projectName, or none from someone who must name one (code CONNECTION_PROJECT_REQUIRED)"
// @Failure 403  {string} errcode.Error "No access to the project (code PROJECT_FORBIDDEN), or a Viewer (code ROLE_FORBIDDEN)"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Router /plugins/jira/connections [POST]
func PostConnections(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	return dsHelper.ConnApi.Post(input)
}

// @Summary patch jira connection
// @Description Patch Jira connection
// @Description projectName changes the project that owns the connection, "" removes it. Signed-in admins only.
// @Tags plugins/jira
// @Param body body models.JiraConnection{projectName=string} true "json body"
// @Success 200  {object} models.JiraConnection
// @Failure 400  {string} errcode.Error "Bad Request, or an unknown projectName"
// @Failure 403  {string} errcode.Error "A Viewer (code ROLE_FORBIDDEN), or someone other than a signed-in admin sent projectName"
// @Failure 404  {string} errcode.Error "No such connection, or one of a project the caller does not reach"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Router /plugins/jira/connections/{connectionId} [PATCH]
func PatchConnection(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	return dsHelper.ConnApi.Patch(input)
}

// @Summary delete a jira connection
// @Description Delete a Jira connection
// @Tags plugins/jira
// @Success 200  {object} models.JiraConnection
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 409  {object} srvhelper.DsRefs "References exist to this connection"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Router /plugins/jira/connections/{connectionId} [DELETE]
func DeleteConnection(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	return dsHelper.ConnApi.Delete(input)
}

// @Summary get all jira connections
// @Description Get all Jira connections
// @Tags plugins/jira
// @Success 200  {object} []models.JiraConnection
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Router /plugins/jira/connections [GET]
func ListConnections(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	return dsHelper.ConnApi.GetAll(input)
}

// @Summary get jira connection detail
// @Description Get Jira connection detail
// @Tags plugins/jira
// @Success 200  {object} models.JiraConnection
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 404  {string} errcode.Error "No such connection, or one of a project the caller does not reach"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Router /plugins/jira/connections/{connectionId} [GET]
func GetConnection(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	return dsHelper.ConnApi.GetDetail(input)
}

// jiraCredentialHint names the credential fields to re-check for the connection's auth method.
func jiraCredentialHint(connection models.JiraConn) string {
	if connection.IsOAuth2() {
		return "Check the client ID, client secret and cloud ID."
	}
	if connection.AuthMethod == plugin.AUTH_METHOD_TOKEN {
		return "Check the personal access token."
	}
	return "Check the email and API token."
}

// logJiraRejection keeps Jira's response detail in the server log, out of the client message.
func logJiraRejection(res *http.Response) {
	basicRes.GetLogger().Warn(nil, "jira test connection: %s returned %d: %s", res.Request.URL.String(), res.StatusCode, jiraHTTPErrorDetail(res))
}

// jiraStatusError maps a non-200 Jira response to a client-safe error, or nil on 200.
func jiraStatusError(res *http.Response, connection models.JiraConn) errors.Error {
	switch res.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		logJiraRejection(res)
		// 400 not 401: Config UI treats HTTP 401 as a DevLake session expiry and navigates to /login.
		return errors.BadInput.New("Jira rejected these credentials (401). " + jiraCredentialHint(connection))
	case http.StatusForbidden:
		logJiraRejection(res)
		return errors.BadInput.New("Jira refused access (403). Check that this account can view Jira boards.")
	default:
		logJiraRejection(res)
		return errors.HttpStatus(res.StatusCode).New(fmt.Sprintf("Jira returned an unexpected status (%d) while testing the connection.", res.StatusCode))
	}
}

// jiraHTTPErrorDetail reads Jira's error payload. Classic REST uses
// errorMessages; the Atlassian OAuth gateway often uses message and/or
// WWW-Authenticate (e.g. insufficient_scope).
func jiraHTTPErrorDetail(res *http.Response) string {
	if res == nil || res.Body == nil {
		return ""
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4096))
	if err != nil {
		return ""
	}
	if parsed := parseJiraErrorBody(strings.TrimSpace(string(raw))); parsed != "" {
		return parsed
	}
	if auth := strings.TrimSpace(res.Header.Get("WWW-Authenticate")); auth != "" {
		return auth
	}
	text := strings.TrimSpace(string(raw))
	if text == "" || strings.HasPrefix(text, "<") {
		return ""
	}
	const maxLen = 500
	if len(text) > maxLen {
		return text[:maxLen] + "..."
	}
	return text
}

func parseJiraErrorBody(text string) string {
	if text == "" || text[0] != '{' {
		return ""
	}
	var payload struct {
		ErrorMessages []string `json:"errorMessages"`
		Message       string   `json:"message"`
	}
	if json.Unmarshal([]byte(text), &payload) != nil {
		return ""
	}
	parts := make([]string, 0, len(payload.ErrorMessages)+1)
	for _, m := range payload.ErrorMessages {
		if m = strings.TrimSpace(m); m != "" {
			parts = append(parts, m)
		}
	}
	if m := strings.TrimSpace(payload.Message); m != "" {
		parts = append(parts, m)
	}
	return strings.Join(parts, "; ")
}
