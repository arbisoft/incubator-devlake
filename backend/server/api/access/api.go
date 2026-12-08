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

package access

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/impls/logruslog"
	"github.com/apache/incubator-devlake/server/api/shared"
)

type currentResponse struct {
	Role string `json:"role"`
}

// outputError keeps access-directory validation messages useful without exposing
// stack traces when local development enables them globally.
func outputError(c *gin.Context, err errors.Error) {
	status := err.GetType().GetHttpCode()
	message := "unable to process access request"
	code := accessErrorCode(err)
	if safeAccessError(status, code) {
		if safeMessage := err.Messages().Get(); safeMessage != "" {
			message = strings.TrimSuffix(safeMessage, fmt.Sprintf(" (%d)", status))
		}
	} else {
		code = ""
	}
	logruslog.Global.Error(err, "HTTP %d access API error", status)
	c.JSON(status, &ApiErrorResponse{Success: false, Message: message, Code: code})
}

func accessErrorCode(err errors.Error) string {
	if errData := err.GetData(); errData != nil {
		if code, ok := errData.(string); ok {
			return code
		}
	}
	return ""
}

func safeAccessError(status int, code string) bool {
	if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
		return true
	}
	return status == http.StatusServiceUnavailable && code == ErrCodeProviderBlocked
}

// GetCurrent returns the role of the signed-in user.
// @Summary Get the signed-in user's role
// @Description Returns the role of the user who calls it: customer_admin, editor or viewer. The UI uses it to show or hide what the role may do.
// @Tags framework/access
// @Produce json
// @Success 200 {object} currentResponse
// @Failure 401 {object} ApiErrorResponse "Not signed in, or the account is disabled or not allowed"
// @Failure 500 {object} ApiErrorResponse "Internal Error"
// @Failure 503 {object} ApiErrorResponse "Access management is not initialized"
// @Router /access/me [get]
func GetCurrent(c *gin.Context) {
	principal, err := Default().CurrentPrincipal(c)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, currentResponse{Role: principal.Role}, http.StatusOK)
}

func GetGrafanaLogin(c *gin.Context) {
	service := Default()
	fallbackURL := "/grafana/"
	if service != nil && service.cfg.GrafanaPublicURL != "" {
		fallbackURL = service.cfg.GrafanaPublicURL + "/login"
	}
	fallbackRedirect := func() {
		c.Redirect(http.StatusFound, fallbackURL)
	}
	if service == nil {
		fallbackRedirect()
		return
	}
	identity, ok := GetIdentity(c)
	if !ok {
		fallbackRedirect()
		return
	}
	response, err := service.GrafanaLoginURL(identity)
	if err != nil {
		fallbackRedirect()
		return
	}
	c.Redirect(http.StatusFound, response.URL)
}

func ListLinkableOIDCProviders(c *gin.Context) {
	service := Default()
	principal, ok := GetPrincipal(c)
	if !ok {
		outputError(c, errors.Unauthorized.New("native authentication is required"))
		return
	}
	providers, err := service.LinkableOIDCProviders(principal.UserID)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, providers, http.StatusOK)
}

// @Summary List access users
// @Description GET /access/users?page=1&pageSize=10&keyword=search_text&status=active
// @Tags framework/access
// @Param page query int false "page"
// @Param pageSize query int false "pageSize (10, 25 or 50)"
// @Param keyword query string false "case-insensitive match on email or display name"
// @Param status query string false "filter by status (active or disabled)"
// @Success 200  {object} PaginatedUsers
// @Failure 400  {object} ApiErrorResponse "Bad Request"
// @Router /access/users [get]
func ListUsers(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	query, ok := userListQuery(c)
	if !ok {
		return
	}
	users, err := Default().ListUsers(query)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, users, http.StatusOK)
}

func PostUser(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	input := CreateUserInput{}
	if err := c.ShouldBindJSON(&input); err != nil {
		outputError(c, errors.BadInput.Wrap(err, "invalid access user", errors.WithData(ErrCodeInvalidUser)))
		return
	}
	user, err := Default().CreateUser(actorLabel(c), input.Email, input.Role)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, user, http.StatusCreated)
}

func PostLocalUser(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	input := CreateLocalUserInput{}
	if err := c.ShouldBindJSON(&input); err != nil {
		outputError(c, errors.BadInput.Wrap(err, "invalid local access user", errors.WithData(ErrCodeInvalidUser)))
		return
	}
	response, err := Default().CreateLocalUser(actorLabel(c), input)
	if err != nil {
		outputError(c, err)
		return
	}
	outputLocalCredential(c, response, http.StatusCreated)
}

func ListDomains(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	query, ok := listQuery(c)
	if !ok {
		return
	}
	domains, err := Default().ListDomains(query)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, domains, http.StatusOK)
}

func ListAuditEvents(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	events, err := Default().ListAuditEvents()
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, events, http.StatusOK)
}

func PostDomain(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	input := CreateDomainInput{}
	if err := c.ShouldBindJSON(&input); err != nil {
		outputError(c, errors.BadInput.Wrap(err, "invalid access domain", errors.WithData(ErrCodeInvalidDomain)))
		return
	}
	domain, err := Default().CreateDomain(actorLabel(c), AccessDomain{Domain: input.Domain, DefaultRole: input.DefaultRole})
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, domain, http.StatusCreated)
}

func PatchDomain(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	id, ok := accessID(c, "domain")
	if !ok {
		return
	}
	input := UpdateDomainInput{}
	if err := c.ShouldBindJSON(&input); err != nil {
		outputError(c, errors.BadInput.Wrap(err, "invalid access domain update", errors.WithData(ErrCodeInvalidDomain)))
		return
	}
	domain, err := Default().UpdateDomain(actorLabel(c), id, input.DefaultRole, input.Status)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, domain, http.StatusOK)
}

func HideDomain(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	id, ok := accessID(c, "domain")
	if !ok {
		return
	}
	domain, err := Default().HideDomain(actorLabel(c), id)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, domain, http.StatusOK)
}

func PatchUser(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	id, ok := accessID(c, "user")
	if !ok {
		return
	}
	input := UpdateUserInput{}
	if err := c.ShouldBindJSON(&input); err != nil {
		outputError(c, errors.BadInput.Wrap(err, "invalid access user update", errors.WithData(ErrCodeInvalidUser)))
		return
	}
	user, err := Default().UpdateUser(actorLabel(c), id, input.Role, input.Status)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, user, http.StatusOK)
}

func HideUser(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	id, ok := accessID(c, "user")
	if !ok {
		return
	}
	user, err := Default().HideUser(actorLabel(c), id)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, user, http.StatusOK)
}

func PostLocalCredential(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	id, ok := accessID(c, "user")
	if !ok {
		return
	}
	input := LocalCredentialInput{}
	if err := c.ShouldBindJSON(&input); err != nil {
		outputError(c, errors.BadInput.Wrap(err, "invalid local credential", errors.WithData(ErrCodeInvalidUser)))
		return
	}
	response, err := Default().AddLocalCredential(actorLabel(c), id, input.LoginName)
	if err != nil {
		outputError(c, err)
		return
	}
	outputLocalCredential(c, response, http.StatusCreated)
}

func ResetLocalCredential(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	id, ok := accessID(c, "user")
	if !ok {
		return
	}
	response, err := Default().ResetLocalCredential(actorLabel(c), id)
	if err != nil {
		outputError(c, err)
		return
	}
	outputLocalCredential(c, response, http.StatusOK)
}

func DeleteLocalCredential(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	id, ok := accessID(c, "user")
	if !ok {
		return
	}
	user, err := Default().RemoveLocalCredential(actorLabel(c), id)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, user, http.StatusOK)
}

func RegisterRoutes(r *gin.Engine) {
	r.GET("/access/me", GetCurrent)
	r.GET("/access/grafana-login", GetGrafanaLogin)
	r.GET("/access/oidc-providers/linkable", ListLinkableOIDCProviders)
	r.GET("/access/users", ListUsers)
	r.POST("/access/users", PostUser)
	r.POST("/access/local-users", PostLocalUser)
	r.PATCH("/access/users/:id", PatchUser)
	r.POST("/access/users/:id/hide", HideUser)
	r.POST("/access/users/:id/local-credential", PostLocalCredential)
	r.POST("/access/users/:id/local-credential/reset", ResetLocalCredential)
	r.DELETE("/access/users/:id/local-credential", DeleteLocalCredential)
	r.GET("/access/domains", ListDomains)
	r.POST("/access/domains", PostDomain)
	r.PATCH("/access/domains/:id", PatchDomain)
	r.POST("/access/domains/:id/hide", HideDomain)
	r.GET("/access/audit-events", ListAuditEvents)
	r.GET("/access/oidc-providers/callbacks", GetOIDCProviderCallbacks)
	r.GET("/access/oidc-providers", ListOIDCProviders)
	r.POST("/access/oidc-providers/validate", ValidateOIDCProvider)
	r.POST("/access/oidc-providers", SaveOIDCProvider)
	r.POST("/access/oidc-providers/:providerKey/activate", ActivateOIDCProviderByKey)
	r.POST("/access/oidc-providers/:providerKey/enable", EnableOIDCProviderByKey)
	r.POST("/access/oidc-providers/:providerKey/disable", DisableOIDCProviderByKey)
	r.DELETE("/access/oidc-providers/:providerKey", RetireOIDCProviderByKey)
	r.POST("/access/oidc-providers/:providerKey/grafana/retry", RetryGrafanaOIDCProviderSyncByKey)
	r.POST("/access/oidc-providers/:providerKey/grafana/select-generic", SelectGenericOIDCProvider)
}

func ListOIDCProviders(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	providers, err := Default().GetOIDCProviders()
	if err != nil {
		outputError(c, err)
		return
	}
	for _, provider := range providers {
		Default().decorateOIDCProviderResponse(provider)
	}
	shared.ApiOutputSuccess(c, providers, http.StatusOK)
}

func GetOIDCProviderCallbacks(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	callbacks, err := Default().OIDCProviderCallbacks()
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, callbacks, http.StatusOK)
}

func ValidateOIDCProvider(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	input, ok := oidcProviderInput(c)
	if !ok {
		return
	}
	if err := Default().ValidateOIDCProvider(c.Request.Context(), input); err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, nil, http.StatusNoContent)
}

func SaveOIDCProvider(c *gin.Context) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	input, ok := oidcProviderInput(c)
	if !ok {
		return
	}
	provider, err := Default().SaveOIDCProvider(c.Request.Context(), actorLabel(c), input)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, Default().decorateOIDCProviderResponse(provider), http.StatusOK)
}

type oidcProviderAction func(context.Context, string, string) (*OIDCProviderResponse, errors.Error)

func ActivateOIDCProviderByKey(c *gin.Context) {
	runOIDCProviderAction(c, Default().ActivateOIDCProvider)
}

func EnableOIDCProviderByKey(c *gin.Context) {
	runOIDCProviderAction(c, Default().EnableOIDCProvider)
}

func DisableOIDCProviderByKey(c *gin.Context) {
	runOIDCProviderAction(c, Default().DisableOIDCProvider)
}

func RetireOIDCProviderByKey(c *gin.Context) {
	runOIDCProviderAction(c, Default().RetireOIDCProvider)
}

func RetryGrafanaOIDCProviderSyncByKey(c *gin.Context) {
	runOIDCProviderAction(c, Default().RetryGrafanaOIDCProviderSync)
}

func SelectGenericOIDCProvider(c *gin.Context) {
	runOIDCProviderAction(c, Default().SelectGenericOIDCProvider)
}

func runOIDCProviderAction(c *gin.Context, action oidcProviderAction) {
	if _, ok := requireAdmin(c); !ok {
		return
	}
	providerKey, ok := pathProviderKey(c)
	if !ok {
		return
	}
	provider, err := action(c.Request.Context(), actorLabel(c), providerKey)
	if err != nil {
		outputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, Default().decorateOIDCProviderResponse(provider), http.StatusOK)
}

func pathProviderKey(c *gin.Context) (string, bool) {
	providerKey, err := normalizeOIDCProviderKey(c.Param("providerKey"))
	if err != nil {
		outputError(c, err)
		return "", false
	}
	return providerKey, true
}

func oidcProviderInput(c *gin.Context) (OIDCProviderInput, bool) {
	input := OIDCProviderInput{}
	if err := c.ShouldBindJSON(&input); err != nil {
		outputError(c, errors.BadInput.Wrap(err, "invalid OIDC provider settings", errors.WithData(ErrCodeInvalidProvider)))
		return OIDCProviderInput{}, false
	}
	return input, true
}

func requireAdmin(c *gin.Context) (*Principal, bool) {
	principal, err := Default().RequireAdmin(c)
	if err != nil {
		outputError(c, err)
		return nil, false
	}
	return principal, true
}

func actorLabel(c *gin.Context) string {
	if identity, ok := GetIdentity(c); ok {
		return identity.Email
	}
	if principal, ok := GetPrincipal(c); ok {
		return localActorLabel(principal.UserID)
	}
	return ""
}

// outputLocalCredential marks the one-time password response as uncacheable at
// browser and intermediary layers. The plaintext must not survive the response.
func outputLocalCredential(c *gin.Context, response *LocalCredentialResponse, status int) {
	c.Header("Cache-Control", "no-store")
	shared.ApiOutputSuccess(c, response, status)
}

func listQuery(c *gin.Context) (PageQuery, bool) {
	query := PageQuery{}
	if err := c.ShouldBindQuery(&query); err != nil {
		outputError(c, errors.BadInput.Wrap(err, "invalid access list query"))
		return PageQuery{}, false
	}
	query, valid := query.Normalize()
	if !valid {
		outputError(c, errors.BadInput.New(invalidPageSizeMessage))
		return PageQuery{}, false
	}
	return query, true
}

func userListQuery(c *gin.Context) (UserListQuery, bool) {
	query := UserListQuery{}
	if err := c.ShouldBindQuery(&query); err != nil {
		outputError(c, errors.BadInput.Wrap(err, "invalid access list query"))
		return UserListQuery{}, false
	}
	query, err := query.Normalize()
	if err != nil {
		outputError(c, err)
		return UserListQuery{}, false
	}
	return query, true
}

func accessID(c *gin.Context, resource string) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		outputError(c, errors.BadInput.New("invalid access "+resource+" id"))
		return 0, false
	}
	return id, true
}
