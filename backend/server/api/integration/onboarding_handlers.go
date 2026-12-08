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

package integration

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/integration/repositories"
	"github.com/apache/incubator-devlake/server/api/integration/services"
	"github.com/apache/incubator-devlake/server/api/shared"
)

const (
	// maxOnboardingBody caps the request body. The largest valid body is three 255-character fields.
	maxOnboardingBody = 16 << 10
	// apiKeySenderPrefix marks an email history sender as an API key.
	apiKeySenderPrefix = "api-key:"
	// maxSenderLength is the size of the email history's sent_by column.
	maxSenderLength = 255
)

// projectAccessGranter is what the handlers need from services.ProjectAccess.
type projectAccessGranter interface {
	Map(projectName, email, name, role, actor string, opts ...repositories.MapOption) (*services.ProjectUserMapping, errors.Error)
}

// inviteQueuer is what the handlers need from services.InviteSender.
type inviteQueuer interface {
	Send(projectName, email, sentBy string) (*services.InviteEmail, errors.Error)
}

var (
	_ projectAccessGranter = (*services.ProjectAccess)(nil)
	_ inviteQueuer         = (*services.InviteSender)(nil)
)

// MapProjectUserRequest is the body of POST /integration/map-project-user.
type MapProjectUserRequest struct {
	ProjectName string `json:"projectName" example:"Payments"`
	Email       string `json:"email" example:"lead@arbisoft.com"`
	// Name is the user's full name from the ERP, optional. It replaces the stored name when they differ; empty leaves
	// the stored name as it is. An invalid name is ignored and reported as nameIgnored.
	Name string `json:"name" example:"Ali Khan"`
}

// SendInviteEmailRequest is the body of POST /integration/send-invite-email.
type SendInviteEmailRequest struct {
	ProjectName string `json:"projectName" example:"Payments"`
	Email       string `json:"email" example:"lead@arbisoft.com"`
}

// OnboardingHandlers serves the endpoints the Integration Service calls to give a user a new project.
type OnboardingHandlers struct {
	access  projectAccessGranter
	invites inviteQueuer
	logger  log.Logger
}

// NewOnboardingHandlers returns the handlers. No dependency may be nil.
func NewOnboardingHandlers(access projectAccessGranter, invites inviteQueuer, logger log.Logger) (*OnboardingHandlers, errors.Error) {
	if access == nil || invites == nil || logger == nil {
		return nil, errors.Default.New("onboarding handlers: nil dependency")
	}
	return &OnboardingHandlers{access: access, invites: invites, logger: logger}, nil
}

// PostMapProjectUser gives a user access to a project.
// @Summary Give a user access to a project
// @Description Creates the user in DevLake's users table, or updates their name when a different one is given, and gives them access to the project, in one transaction. A user who has no DevLake sign-in entry yet gets one with the editor role, which they claim at their first sign-in; a user who already has a role keeps it. A user an administrator disabled or hid cannot be added: the call changes nothing and returns 403 with the code USER_BLOCKED. name is optional: an empty one never replaces a stored name. Calling it again is safe. The flags describe this call's view of what it changed: when calls for the same user run at once, more than one may report created, and only one of their names is kept, so don't decide whether to invite from them. If the users row is removed later (for example by the org plugin's users.csv upload), send-invite-email returns 404 'user not found': call this again. Any email domain is accepted. A name that is too long or has characters a name can't have (only letters, spaces and . ' ’ - are allowed) is ignored: access is still granted, a stored name is kept, and nameIgnored is true. Only a DevLake API key whose allowed path names this route can call it, so a catch-all key such as .* is refused: call /rest/integration/map-project-user.
// @Tags framework/integration
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param body body MapProjectUserRequest true "The project, the user's email and, optionally, full name"
// @Success 201 {object} services.ProjectUserMapping
// @Failure 400 {object} shared.ApiBody "Missing or invalid projectName or email"
// @Failure 401 {object} shared.ApiBody "Not called with a DevLake API key"
// @Failure 403 {object} access.ApiErrorResponse "API key invalid or out of scope, its allowed path does not name this route (a catch-all key), or the user is blocked (code USER_BLOCKED)"
// @Failure 404 {object} shared.ApiBody "Project not found"
// @Failure 409 {object} access.ApiErrorResponse "Another request added the user at the same moment; try again (code USER_ADDED_CONCURRENTLY)"
// @Failure 500 {object} shared.ApiBody "Internal Error"
// @Router /integration/map-project-user [post]
func (h *OnboardingHandlers) PostMapProjectUser(c *gin.Context) {
	var req MapProjectUserRequest
	if !bindBody(c, &req) {
		return
	}
	result, err := h.access.Map(req.ProjectName, req.Email, req.Name, access.RoleEditor, callerName(c))
	if err != nil {
		outputError(c, h.logger, err)
		return
	}
	shared.ApiOutputSuccess(c, result, http.StatusCreated)
}

// PostSendInviteEmail queues a project invite email, unless one was queued recently.
// @Summary Send a project invite email
// @Description Queues an email telling the user their project is ready, with its compliance scorecard: ticketing, version control and AI usage visibility. A user an administrator disabled or hid gets no email: the answer is 403 with the code USER_BLOCKED. The user must have access to the project and a users row from map-project-user; the email greets the name stored there, or says Hi there when it is empty. The email is sent in the background and recorded in the email history, with api-key:<key name> as its sender. Retrying is safe: when an invite to this email for this project was queued in the last 15 minutes, none is queued and that one is returned with 200 and duplicate true, whatever its status. A later call sends a new one. Calls made at the same moment can still both queue. Only a DevLake API key whose allowed path names this route can call it, so a catch-all key such as .* is refused: call /rest/integration/send-invite-email.
// @Tags framework/integration
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param body body SendInviteEmailRequest true "The project and the user's email"
// @Success 200 {object} services.InviteEmail "Duplicate: an invite was queued in the last 15 minutes"
// @Success 202 {object} services.InviteEmail "A new invite was queued"
// @Failure 400 {object} shared.ApiBody "Missing or invalid projectName or email, or the email is outside MAIL_ALLOWED_RECIPIENT_DOMAINS"
// @Failure 401 {object} shared.ApiBody "Not called with a DevLake API key"
// @Failure 403 {object} access.ApiErrorResponse "API key invalid or out of scope, or its allowed path does not name this route (a catch-all key), or an administrator blocked the user (code USER_BLOCKED)"
// @Failure 404 {object} shared.ApiBody "Project, project access or user not found"
// @Failure 500 {object} shared.ApiBody "Internal Error"
// @Failure 503 {object} shared.ApiBody "Mail is disabled"
// @Router /integration/send-invite-email [post]
func (h *OnboardingHandlers) PostSendInviteEmail(c *gin.Context) {
	var req SendInviteEmailRequest
	if !bindBody(c, &req) {
		return
	}
	result, err := h.invites.Send(req.ProjectName, req.Email, callerName(c))
	if err != nil {
		// Mail being off is the one Conflict here. The Integration Service reads any 409 as "already done", which
		// would record a missing invite as sent, so it is answered as 503.
		if err.GetType() == errors.Conflict {
			err = errors.Unavailable.New(shared.SafeErrorMessage(err))
		}
		// outputError keeps the access error code, so the caller can tell a blocked user from any other refusal.
		outputError(c, h.logger, err)
		return
	}
	status := http.StatusAccepted
	if result.Duplicate {
		status = http.StatusOK
	}
	shared.ApiOutputSuccess(c, result, status)
}

// bindBody decodes the JSON body into dst, capped at maxOnboardingBody. It writes a 400 and returns false when the
// body is not valid JSON for dst. The services check the fields.
func bindBody(c *gin.Context, dst interface{}) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxOnboardingBody)
	if err := c.ShouldBindJSON(dst); err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, shared.BadRequestBody))
		return false
	}
	return true
}

// callerName is who to record as the sender: "api-key:" and the key's name, cut to the history column, or empty for
// the system. The key's creator isn't used, so the column doesn't mix people's emails with calls made by a service.
func callerName(c *gin.Context) string {
	key, ok := shared.GetRestAPIKey(c.Request)
	if !ok {
		return ""
	}
	sender := []rune(apiKeySenderPrefix + strings.TrimSpace(key.Name))
	if len(sender) > maxSenderLength {
		sender = sender[:maxSenderLength]
	}
	return string(sender)
}
