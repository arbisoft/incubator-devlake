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

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/server/api/access"
	"github.com/apache/incubator-devlake/server/api/integration/repositories"
	"github.com/apache/incubator-devlake/server/api/integration/services"
	"github.com/apache/incubator-devlake/server/api/shared"
)

// ProjectNameParam is the URL parameter that holds the project name on the project user routes.
const ProjectNameParam = "projectName"

// roleLookup finds the access role of a user. repositories.Onboarding satisfies it.
type roleLookup interface {
	AccessRole(email string) (role string, found, blocked bool, err errors.Error)
}

var _ roleLookup = (*repositories.Onboarding)(nil)

// AddProjectUserRequest is the body of POST /projects/{projectName}/users.
type AddProjectUserRequest struct {
	Email string `json:"email" example:"viewer@arbisoft.com"`
	// Name is the person's full name, optional. It greets them in the invite email.
	Name string `json:"name" example:"Sara Ahmed"`
}

// LookupUserRoleRequest is the body of POST /projects/{projectName}/users/role.
type LookupUserRoleRequest struct {
	Email string `json:"email" example:"viewer@arbisoft.com"`
}

// ProjectUserRole is the answer of POST /projects/{projectName}/users/role.
type ProjectUserRole struct {
	Email string `json:"email" example:"viewer@arbisoft.com"`
	// Exists is true when the person already has a DevLake sign-in entry.
	Exists bool `json:"exists"`
	// Role is the person's role when they exist and are not blocked. Adding them to a project does not change it. It
	// is empty for an administrator unless the caller is one too.
	Role string `json:"role,omitempty" example:"editor"`
	// Blocked is true when an administrator disabled or hid the person. They cannot be added to a project.
	Blocked bool `json:"blocked"`
}

// AddedProjectUser is the answer of POST /projects/{projectName}/users.
type AddedProjectUser struct {
	Mapping *services.ProjectUserMapping `json:"mapping"`
	// InviteQueued is false when the user was added but no invite email could be queued, for example because mail is
	// off. The user can still sign in and open the project.
	InviteQueued bool `json:"inviteQueued"`
}

// ProjectUserHandlers serves the endpoints an Editor uses to add people to their own project.
type ProjectUserHandlers struct {
	users   projectAccessGranter
	invites inviteQueuer
	roles   roleLookup
	logger  log.Logger
}

// NewProjectUserHandlers returns the handlers. No dependency may be nil.
func NewProjectUserHandlers(users projectAccessGranter, invites inviteQueuer, roles roleLookup, logger log.Logger) (*ProjectUserHandlers, errors.Error) {
	if users == nil || invites == nil || roles == nil || logger == nil {
		return nil, errors.Default.New("project user handlers: nil dependency")
	}
	return &ProjectUserHandlers{users: users, invites: invites, roles: roles, logger: logger}, nil
}

// LookupUserRole says what role a person has, so the add-user screen can show it before the person is added. The
// email comes in the body, not the URL, so it stays out of access logs. Only an administrator is told that a person is
// an administrator: anyone else sees that the person exists, without the role.
// @Summary Look up the role of a person before adding them to a project
// @Description Tells whether the person already has a DevLake sign-in entry, and what role it gives them. Adding someone to a project never changes their role: a new person becomes a Viewer, an existing person keeps their role. The role of an administrator is shown to administrators only. Needs an Editor or an administrator who can reach the project.
// @Tags framework/projects
// @Accept json
// @Produce json
// @Param projectName path string true "project name"
// @Param body body LookupUserRoleRequest true "The person's email"
// @Success 200 {object} ProjectUserRole
// @Failure 400 {object} access.ApiErrorResponse "The body is not valid JSON, or the email is missing or invalid"
// @Failure 401 {object} access.ApiErrorResponse "Not signed in"
// @Failure 403 {object} access.ApiErrorResponse "Called with an API key, no access to the project (code PROJECT_FORBIDDEN) or role not allowed (code ROLE_FORBIDDEN)"
// @Failure 500 {object} access.ApiErrorResponse "Internal Error"
// @Router /projects/{projectName}/users/role [post]
func (h *ProjectUserHandlers) LookupUserRole(c *gin.Context) {
	principal, ok := access.GetPrincipal(c)
	if !ok {
		shared.ApiOutputError(c, errors.Forbidden.New("only a signed-in user can look up a person's role"))
		return
	}
	var req LookupUserRoleRequest
	if !bindBody(c, &req) {
		return
	}
	// the same check as adding the person, so an address the lookup accepts can be added
	email, err := services.NormalizeEmail(req.Email)
	if err != nil {
		shared.ApiOutputError(c, err)
		return
	}
	role, found, blocked, lookupErr := h.roles.AccessRole(email)
	if lookupErr != nil {
		outputError(c, h.logger, lookupErr)
		return
	}
	if role == access.RoleCustomerAdmin && !principal.IsAdmin() {
		role = ""
	}
	shared.ApiOutputSuccess(c, ProjectUserRole{Email: email, Exists: found, Role: role, Blocked: blocked}, http.StatusOK)
}

// PostUser adds a person to the project, as a Viewer when they are new, and emails them.
// @Summary Add a person to a project
// @Description Gives the person access to the project and queues their invite email. A person with no DevLake sign-in entry gets one with the viewer role; a person who has a role keeps it. A person an administrator disabled or hid cannot be added: nothing changes and the answer is 403 with the code USER_BLOCKED. Needs an Editor or an administrator who can reach the project.
// @Tags framework/projects
// @Accept json
// @Produce json
// @Param projectName path string true "project name"
// @Param body body AddProjectUserRequest true "The person's email and, optionally, full name"
// @Success 201 {object} AddedProjectUser
// @Failure 400 {object} access.ApiErrorResponse "The body is not valid JSON, or the email is missing or invalid"
// @Failure 401 {object} access.ApiErrorResponse "Not signed in"
// @Failure 403 {object} access.ApiErrorResponse "Called with an API key, no access to the project (code PROJECT_FORBIDDEN), role not allowed (code ROLE_FORBIDDEN), or the person is blocked (code USER_BLOCKED)"
// @Failure 404 {object} access.ApiErrorResponse "Project not found"
// @Failure 409 {object} access.ApiErrorResponse "Another request added the person at the same moment; try again (code USER_ADDED_CONCURRENTLY)"
// @Failure 500 {object} access.ApiErrorResponse "Internal Error"
// @Router /projects/{projectName}/users [post]
func (h *ProjectUserHandlers) PostUser(c *gin.Context) {
	principal, ok := access.GetPrincipal(c)
	if !ok {
		shared.ApiOutputError(c, errors.Forbidden.New("only a signed-in user can add people to a project"))
		return
	}
	var req AddProjectUserRequest
	if !bindBody(c, &req) {
		return
	}
	projectName := c.Param(ProjectNameParam)
	// The users row is shared by every project, so an Editor names only a person who is new.
	mapping, err := h.users.Map(projectName, req.Email, req.Name, access.RoleViewer, principal.Email, repositories.KeepExistingName())
	if err != nil {
		outputError(c, h.logger, err)
		return
	}
	added := AddedProjectUser{Mapping: mapping}
	if _, inviteErr := h.invites.Send(mapping.ProjectName, mapping.Email, principal.Email); inviteErr != nil {
		// The person has access already; a failed email must not undo that.
		h.logger.Warn(inviteErr, "project user invite was not queued project=%s", mapping.ProjectName)
	} else {
		added.InviteQueued = true
	}
	shared.ApiOutputSuccess(c, added, http.StatusCreated)
}

// outputError writes err as shared.ApiOutputError does, and adds the access error code, when the error has one, so a
// client can tell a blocked user from any other refusal.
func outputError(c *gin.Context, logger log.Logger, err errors.Error) {
	code, _ := err.GetData().(string)
	if code == "" {
		shared.ApiOutputError(c, err)
		return
	}
	logger.Error(err, "HTTP %d error code=%s", err.GetType().GetHttpCode(), code)
	c.JSON(err.GetType().GetHttpCode(), gin.H{"success": false, "message": shared.SafeErrorMessage(err), "code": code})
}
