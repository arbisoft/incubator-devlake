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

package project

import (
	"net/http"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/server/api/shared"
	"github.com/apache/incubator-devlake/server/services"

	"github.com/gin-gonic/gin"
)

type PaginatedProjects struct {
	Projects []*models.ApiOutputProject `json:"projects"`
	Count    int64                      `json:"count"`
}

// @Summary Get a project
// @Description Get a project
// @Tags framework/projects
// @Accept application/json
// @Param projectName path string true "project name"
// @Success 200  {object} models.ApiOutputProject
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "No access to the project (code PROJECT_FORBIDDEN)"
// @Router /projects/{projectName} [get]
func GetProject(c *gin.Context) {
	projectName := c.Param("projectName")

	projectOutput, err := services.GetProject(projectName)
	if err != nil {
		shared.ApiOutputError(c, errors.Default.Wrap(err, "error getting project"))
		return
	}
	shared.ApiOutputSuccess(c, projectOutput, http.StatusOK)
}

// @Summary Get project exist check
// @Description Get project exist check
// @Tags framework/projects
// @Accept application/json
// @Param projectName path string true "project name"
// @Success 200  {object} models.ApiOutputProject
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "No access to the project (code PROJECT_FORBIDDEN)"
// @Router /projects/{projectName}/check [get]
func GetProjectCheck(c *gin.Context) {
	projectName := c.Param("projectName")

	projectOutputCheck := &models.ApiProjectCheck{}
	_, err := services.GetProject(projectName)
	if err != nil {
		projectOutputCheck.Exist = false
	} else {
		projectOutputCheck.Exist = true
	}

	shared.ApiOutputSuccess(c, projectOutputCheck, http.StatusOK) // //shared.ApiOutputSuccess(c, projectOutputCheck, http.StatusOK)
}

// @Summary Get list of projects
// @Description GET /projects?page=1&pageSize=10&keyword=search_text&sortBy=createdAt&sortOrder=desc
// @Tags framework/projects
// @Param page query int false "query"
// @Param pageSize query int false "query"
// @Param keyword query string false "case-insensitive match on the project name"
// @Param sortBy query string false "sort column, defaults to createdAt" Enums(name, createdAt, lastRunAt)
// @Param sortOrder query string false "sort direction, defaults to desc" Enums(asc, desc)
// @Param connection query []string false "repeatable plugin:connectionId; matches projects using any of them" collectionFormat(multi)
// @Param lastRunStatus query []string false "repeatable status of the latest pipeline" collectionFormat(multi)
// @Param namesOnly query bool false "return only project rows, sorted by name, without metrics, blueprint or last pipeline"
// @Success 200  {object} PaginatedProjects
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Router /projects [get]
func GetProjects(c *gin.Context) {
	var query services.ProjectQuery
	err := c.ShouldBindQuery(&query)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, shared.BadRequestBody))
		return
	}
	if scope := shared.GetProjectScope(c); !scope.All {
		query.Restricted, query.OnlyNames = true, scope.Names
	}
	projects, count, err := services.GetProjects(&query)
	if err != nil {
		if e, ok := err.(errors.Error); ok && e.GetType() == errors.BadInput {
			shared.ApiOutputError(c, e)
			return
		}
		shared.ApiOutputAbort(c, errors.Default.Wrap(err, "error getting projects"))
		return
	}

	shared.ApiOutputSuccess(c, PaginatedProjects{
		Projects: projects,
		Count:    count,
	}, http.StatusOK)
}

// @Summary Create a new project
// @Description Create a new project
// @Tags framework/projects
// @Accept application/json
// @Param project body models.ApiInputProject true "json"
// @Success 200  {object} models.ApiOutputProject
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "Administrators and API keys only (code ROLE_FORBIDDEN)"
// @Router /projects [post]
func PostProject(c *gin.Context) {
	projectInput := &models.ApiInputProject{}
	err := c.ShouldBind(projectInput)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, shared.BadRequestBody))
		return
	}
	if len(projectInput.BaseProject.Name) > 100 {
		shared.ApiOutputError(c, errors.BadInput.New("Project name is too long."))
		return
	}

	projectOutput, err := services.CreateProject(projectInput)
	if err != nil {
		shared.ApiOutputError(c, err)
		return
	}

	shared.ApiOutputSuccess(c, projectOutput, http.StatusCreated)
}

// @Summary Patch a project
// @Description Patch a project
// @Tags framework/projects
// @Accept application/json
// @Param project body models.ApiInputProject true "json"
// @Success 200  {object} models.ApiOutputProject
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "Administrators and API keys only (code ROLE_FORBIDDEN)"
// @Router /projects/:projectName [patch]
func PatchProject(c *gin.Context) {
	projectName := c.Param("projectName")

	var body map[string]interface{}
	err := c.ShouldBind(&body)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, shared.BadRequestBody))
		return
	}

	projectOutput, err := services.PatchProject(projectName, body)
	if err != nil {
		shared.ApiOutputError(c, errors.Default.Wrap(err, "error patch project"))
		return
	}

	shared.ApiOutputSuccess(c, projectOutput, http.StatusCreated)
}

// @Summary Delete a project
// @Description Delete a project
// @Tags framework/projects
// @Accept application/json
// @Success 200
// @Failure 400  {string} errcode.Error "Bad Request"
// @Failure 500  {string} errcode.Error "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "Administrators and API keys only (code ROLE_FORBIDDEN)"
// @Router /projects/:projectName [delete]
func DeleteProject(c *gin.Context) {
	projectName := c.Param("projectName")
	err := services.DeleteProject(projectName)
	if err != nil {
		shared.ApiOutputError(c, err)
		return
	}
	shared.ApiOutputSuccess(c, nil, http.StatusOK)
}
