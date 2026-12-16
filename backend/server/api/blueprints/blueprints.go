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

package blueprints

import (
	"net/http"
	"strconv"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/server/api/shared"
	"github.com/apache/incubator-devlake/server/services"

	"github.com/gin-gonic/gin"
)

type PaginatedBlueprint struct {
	Blueprints []*models.Blueprint `json:"blueprints"`
	Count      int64               `json:"count"`
}

// bindNewBlueprint binds the request body into a new blueprint. It ignores the id in the body: a POST always creates.
// An id would make the save update that blueprint instead, and rewrite its labels and connections without any of the
// checks that a patch goes through.
func bindNewBlueprint(c *gin.Context) (*models.Blueprint, error) {
	blueprint := &models.Blueprint{}
	if err := c.ShouldBind(blueprint); err != nil {
		return nil, err
	}
	blueprint.ID = 0
	return blueprint, nil
}

// @Summary post blueprints
// @Description post blueprints
// @Tags framework/blueprints
// @Accept application/json
// @Param blueprint body models.Blueprint true "json"
// @Success 200  {object} models.Blueprint
// @Failure 400  {object} shared.ApiBody "Bad Request"
// @Failure 500  {object} shared.ApiBody "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "No access to the project (code PROJECT_FORBIDDEN), a Viewer (code ROLE_FORBIDDEN), an Editor sending an ADVANCED blueprint (code ADVANCED_BLUEPRINT_ADMIN_ONLY) or a plan (code PLAN_ADMIN_ONLY), a connection the project does not own (code CONNECTION_NOT_IN_PROJECT), or a data scope another project collects (code SCOPE_IN_OTHER_PROJECT)"
// @Router /blueprints [post]
func Post(c *gin.Context) {
	blueprint, err := bindNewBlueprint(c)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, shared.BadRequestBody))
		return
	}
	err = services.CreateBlueprint(blueprint)
	if err != nil {
		shared.ApiOutputError(c, errors.Default.Wrap(err, "error creating blueprint"))
		return
	}
	shared.ApiOutputSuccess(c, blueprint, http.StatusCreated)
}

// @Summary get blueprints
// @Description get blueprints
// @Tags framework/blueprints
// @Param enable query bool false "enable"
// @Param isManual query bool false "isManual"
// @Param page query int false "page"
// @Param pageSize query int false "pageSize"
// @Param label query string false "label"
// @Param keyword query string false "case-insensitive match on the blueprint or project name"
// @Param sortBy query string false "sort column, defaults to creation order" Enums(name, createdAt)
// @Param sortOrder query string false "sort direction, defaults to desc" Enums(asc, desc)
// @Param connection query []string false "repeatable plugin:connectionId; matches blueprints using any of them" collectionFormat(multi)
// @Param projectName query []string false "repeatable project name" collectionFormat(multi)
// @Param type query []string false "repeatable blueprint type" Enums(ALL, MANUAL, DAILY, WEEKLY, MONTHLY, CUSTOM) collectionFormat(multi)
// @Success 200  {object} PaginatedBlueprint
// @Failure 400  {object} shared.ApiBody "Bad Request"
// @Failure 500  {object} shared.ApiBody "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Router /blueprints [get]
func Index(c *gin.Context) {
	var query services.BlueprintQuery
	err := c.ShouldBindQuery(&query)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, shared.BadRequestBody))
		return
	}
	names, none := shared.GetProjectScope(c).Restrict(query.ProjectName)
	if none {
		shared.ApiOutputSuccess(c, PaginatedBlueprint{Blueprints: []*models.Blueprint{}}, http.StatusOK)
		return
	}
	query.ProjectName = names
	blueprints, count, err := services.GetBlueprints(&query, true)
	if err != nil {
		if e, ok := err.(errors.Error); ok && e.GetType() == errors.BadInput {
			shared.ApiOutputError(c, e)
			return
		}
		shared.ApiOutputAbort(c, errors.Default.Wrap(err, "error getting blueprints"))
		return
	}
	shared.ApiOutputSuccess(c, PaginatedBlueprint{Blueprints: blueprints, Count: count}, http.StatusOK)
}

// @Summary get blueprints
// @Description get blueprints
// @Tags framework/blueprints
// @Accept application/json
// @Param blueprintId path int true "blueprint id"
// @Success 200  {object} models.Blueprint
// @Failure 400  {object} shared.ApiBody "Bad Request"
// @Failure 500  {object} shared.ApiBody "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "No access to the project (code PROJECT_FORBIDDEN)"
// @Router /blueprints/{blueprintId} [get]
func Get(c *gin.Context) {
	blueprintId := c.Param("blueprintId")
	id, err := strconv.ParseUint(blueprintId, 10, 64)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, "bad blueprintId format supplied"))
		return
	}
	blueprint, err := services.GetBlueprint(id, true)
	if err != nil {
		shared.ApiOutputError(c, errors.Default.Wrap(err, "error getting blueprint"))
		return
	}
	shared.ApiOutputSuccess(c, blueprint, http.StatusOK)
}

// // @Summary delete blueprints
// // @Description Delete BluePrints
// // @Tags framework/blueprints
// // @Param blueprintId path string true "blueprintId"
// // @Success 200
// // @Failure 400  {object} shared.ApiBody "Bad Request"
// // @Failure 500  {object} shared.ApiBody "Internal Error"
// // @Router /blueprints/{blueprintId} [delete]
// func Delete(c *gin.Context) {
// 	pipelineId := c.Param("blueprintId")
// 	id, err := strconv.ParseUint(pipelineId, 10, 64)
// 	if err != nil {
// 		shared.ApiOutputError(c, errors.BadInput.Wrap(err, "bad blueprintID format supplied"))
// 		return
// 	}
// 	err = services.DeleteBlueprint(id)
// 	if err != nil {
// 		shared.ApiOutputError(c, errors.Default.Wrap(err, "error deleting blueprint"))
// 	}
// }

// @Summary patch blueprints
// @Description patch blueprints. When the body has updatedAt, it must be that of the stored blueprint: an older copy is refused with 409. Leave it out to skip the check.
// @Tags framework/blueprints
// @Accept application/json
// @Param blueprintId path string true "blueprintId"
// @Success 200  {object} models.Blueprint
// @Failure 400  {object} shared.ApiBody "Bad Request, or an Editor sent a body that is not JSON, or JSON with keys that differ only in case"
// @Failure 500  {object} shared.ApiBody "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "No access to the project (code PROJECT_FORBIDDEN), a Viewer (code ROLE_FORBIDDEN), or an Editor changing an ADVANCED blueprint (code ADVANCED_BLUEPRINT_ADMIN_ONLY) or its plans (code PLAN_ADMIN_ONLY), adding a connection the project does not own (code CONNECTION_NOT_IN_PROJECT), or adding a data scope another project collects (code SCOPE_IN_OTHER_PROJECT)"
// @Failure 409  {object} shared.ApiBody "The blueprint was changed since the updatedAt in the body"
// @Router /blueprints/{blueprintId} [Patch]
func Patch(c *gin.Context) {
	blueprintId := c.Param("blueprintId")
	id, err := strconv.ParseUint(blueprintId, 10, 64)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, "bad pipeline ID format supplied"))
		return
	}
	var body map[string]interface{}
	err = c.ShouldBind(&body)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, shared.BadRequestBody))
		return
	}
	blueprint, err := services.PatchBlueprint(id, body)
	if err != nil {
		shared.ApiOutputError(c, errors.Default.Wrap(err, "error patching the blueprint"))
		return
	}
	shared.ApiOutputSuccess(c, blueprint, http.StatusOK)
}

// @Summary trigger blueprint
// @Description trigger a blueprint immediately
// @Tags framework/blueprints
// @Accept application/json
// @Param blueprintId path string true "blueprintId"
// @Param skipCollectors body models.TriggerSyncPolicy false "json"
// @Param fullSync body models.TriggerSyncPolicy false "json"
// @Success 200 {object} models.Pipeline
// @Failure 400 {object} shared.ApiBody "Bad Request"
// @Failure 500 {object} shared.ApiBody "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "No access to the project (code PROJECT_FORBIDDEN), or a Viewer (code ROLE_FORBIDDEN)"
// @Router /blueprints/{blueprintId}/trigger [Post]
func Trigger(c *gin.Context) {
	blueprintId := c.Param("blueprintId")
	id, err := strconv.ParseUint(blueprintId, 10, 64)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, "bad blueprintID format supplied"))
		return
	}

	triggerSyncPolicy := &models.TriggerSyncPolicy{}
	if c.Request.Body == nil || c.Request.ContentLength == 0 {
		triggerSyncPolicy.SkipCollectors = false
		triggerSyncPolicy.FullSync = false
	} else {
		err = c.ShouldBindJSON(triggerSyncPolicy)
		if err != nil {
			shared.ApiOutputError(c, errors.BadInput.Wrap(err, "error binding request body"))
			return
		}
	}
	pipeline, err := services.TriggerBlueprint(id, triggerSyncPolicy, true)
	if err != nil {
		shared.ApiOutputError(c, errors.Default.Wrap(err, "error triggering blueprint"))
		return
	}
	shared.ApiOutputSuccess(c, pipeline, http.StatusOK)
}

// @Summary get pipelines by blueprint id
// @Description get pipelines by blueprint id
// @Tags framework/blueprints
// @Accept application/json
// @Param blueprintId path int true "blueprint id"
// @Param sortBy query string false "sort column, defaults to id" Enums(id, beganAt, finishedAt)
// @Param sortOrder query string false "sort direction, defaults to desc" Enums(asc, desc)
// @Success 200  {object} shared.ResponsePipelines
// @Failure 400  {object} shared.ApiBody "Bad Request"
// @Failure 500  {object} shared.ApiBody "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "No access to the project (code PROJECT_FORBIDDEN)"
// @Router /blueprints/{blueprintId}/pipelines [get]
func GetBlueprintPipelines(c *gin.Context) {
	var query services.PipelineQuery
	err := c.ShouldBindQuery(&query)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, shared.BadRequestBody))
		return
	}
	err = c.ShouldBindUri(&query)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, "bad request URI format"))
		return
	}
	pipelines, count, err := services.GetPipelines(&query, true)
	if err != nil {
		if e, ok := err.(errors.Error); ok && e.GetType() == errors.BadInput {
			shared.ApiOutputError(c, e)
			return
		}
		shared.ApiOutputError(c, errors.Default.Wrap(err, "error getting pipelines"))
		return
	}
	shared.ApiOutputSuccess(c, shared.ResponsePipelines{Pipelines: pipelines, Count: count}, http.StatusOK)
}

// @Summary delete blueprint by id
// @Description delete blueprint by id
// @Tags framework/blueprints
// @Accept application/json
// @Param blueprintId path int true "blueprint id"
// @Success 200
// @Failure 400  {object} shared.ApiBody "Bad Request"
// @Failure 500  {object} shared.ApiBody "Internal Error"
// @Failure 401  {object} shared.ApiBody "Not signed in"
// @Failure 403  {object} shared.ApiBody "Administrators and API keys only (code ROLE_FORBIDDEN)"
// @Router /blueprints/{blueprintId} [delete]
func Delete(c *gin.Context) {
	blueprintId := c.Param("blueprintId")
	id, err := strconv.ParseUint(blueprintId, 10, 64)
	if err != nil {
		shared.ApiOutputError(c, errors.BadInput.Wrap(err, "bad blueprintId format supplied"))
		return
	}
	err = services.DeleteBlueprint(id)
	if err != nil {
		shared.ApiOutputError(c, errors.Default.Wrap(err, "error deleting blueprint"))
		return
	}
	shared.ApiOutputSuccess(c, nil, http.StatusOK)
}
