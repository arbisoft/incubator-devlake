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

package services

import (
	"encoding/json"
	"fmt"
	"strings"

	"golang.org/x/exp/slices"
	"golang.org/x/sync/errgroup"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/domainlayer/crossdomain"
	"github.com/apache/incubator-devlake/core/plugin"
	helper "github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/helpers/pluginhelper/services"
)

type ProjectService interface {
	RenameProject(db dal.Transaction, oldProjectName, newProjectName string) errors.Error
}

var projectService ProjectService

// ProjectQuery used to query projects as the api project input
type ProjectQuery struct {
	Pagination
	SortQuery
	Keyword       *string  `json:"keyword" form:"keyword"`
	Connection    []string `json:"connection" form:"connection"`       // repeatable "plugin:connectionId"
	LastRunStatus []string `json:"lastRunStatus" form:"lastRunStatus"` // repeatable pipeline status
	NamesOnly     bool     `json:"namesOnly" form:"namesOnly"`         // project rows sorted by name, no per-project lookups
}

// otelConnectionProjectTable mirrors the claude_otel table name; server/ must not import plugins/
const otelConnectionProjectTable = "_tool_claude_code_otel_connection_projects"

// otelPluginName is the claude_otel plugin name used in connection filters
const otelPluginName = "claude_otel"

// insightsPluginName must match the insights plugin; it is always on for every project.
const insightsPluginName = "insights"

// projectBlueprintID is the blueprint makeProjectOutput shows, the lowest id of the project
const projectBlueprintID = "(SELECT MIN(pb.id) FROM _devlake_blueprints pb WHERE pb.project_name = projects.name)"

const projectLastRunJoin = "LEFT JOIN (SELECT b.project_name, MAX(p.finished_at) last_run_at " +
	"FROM _devlake_blueprints b JOIN _devlake_pipelines p ON p.blueprint_id = b.id " +
	"GROUP BY b.project_name) lr ON lr.project_name = projects.name"

const projectSortLastRunAt = "lastRunAt"

const projectNamesOrder = "projects.name ASC"

var projectSortSpec = sortSpec{
	columns: map[string]string{
		"name":               "projects.name",
		"createdAt":          "projects.created_at",
		projectSortLastRunAt: "lr.last_run_at",
	},
	defaultColumn: "projects.created_at",
	tieBreaker:    "projects.name",
	nullsLastKeys: map[string]bool{projectSortLastRunAt: true},
}

func (query *ProjectQuery) GetKeyword() string {
	if query != nil && query.Keyword != nil {
		return strings.ToLower(*query.Keyword)
	}
	return ""
}

// projectFilterClauses builds the FROM and every filter clause shared by the count and the page
func projectFilterClauses(query *ProjectQuery) ([]dal.Clause, errors.Error) {
	connections, err := parseConnectionFilters(query.Connection)
	if err != nil {
		return nil, err
	}
	for _, status := range query.LastRunStatus {
		if status != models.TASK_RESUME && !slices.Contains(models.PendingTaskStatus, status) && !slices.Contains(models.FinishedTaskStatus, status) {
			return nil, errors.BadInput.New("invalid last run status filter")
		}
	}
	clauses := []dal.Clause{
		dal.From(&models.Project{}),
	}
	if query.Keyword != nil {
		clauses = append(clauses, dal.Where("LOWER(name) LIKE ?", "%"+query.GetKeyword()+"%"))
	}
	if len(connections) > 0 {
		clauses = append(clauses, projectConnectionClause(connections))
	}
	if len(query.LastRunStatus) > 0 {
		clauses = append(clauses, dal.Where(
			"(SELECT lp.status FROM _devlake_pipelines lp WHERE lp.blueprint_id = "+projectBlueprintID+" ORDER BY lp.id DESC LIMIT 1) IN ?",
			query.LastRunStatus,
		))
	}
	return clauses, nil
}

// projectConnectionClause ORs every connection value into one clause
func projectConnectionClause(connections []services.BlueprintConnectionFilter) dal.Clause {
	var pairConds []string
	var pairParams []interface{}
	var otelIds []uint64
	for _, conn := range connections {
		if conn.PluginName == otelPluginName {
			otelIds = append(otelIds, conn.ConnectionId)
			continue
		}
		pairConds = append(pairConds, "(fbc.plugin_name = ? AND fbc.connection_id = ?)")
		pairParams = append(pairParams, conn.PluginName, conn.ConnectionId)
	}
	if len(otelIds) > 0 && !db.HasTable(otelConnectionProjectTable) {
		otelIds = nil
	}
	var branches []string
	var params []interface{}
	if len(pairConds) > 0 {
		branches = append(branches, "EXISTS (SELECT 1 FROM _devlake_blueprint_connections fbc WHERE fbc.blueprint_id = "+
			projectBlueprintID+" AND ("+strings.Join(pairConds, " OR ")+"))")
		params = append(params, pairParams...)
	}
	if len(otelIds) > 0 {
		branches = append(branches, "projects.name IN (SELECT project_name FROM "+otelConnectionProjectTable+" WHERE connection_id IN ?)")
		params = append(params, otelIds)
	}
	if len(branches) == 0 {
		return dal.Where("1 = 0")
	}
	return dal.Where("("+strings.Join(branches, " OR ")+")", params...)
}

// GetProjects returns a paginated list of Projects based on `query`
func GetProjects(query *ProjectQuery) ([]*models.ApiOutputProject, int64, errors.Error) {
	// verify input
	if err := VerifyStruct(query); err != nil {
		return nil, 0, err
	}
	orderBy := projectNamesOrder
	if !query.NamesOnly {
		var err errors.Error
		if orderBy, err = query.orderBy(projectSortSpec); err != nil {
			return nil, 0, err
		}
	}
	clauses, err := projectFilterClauses(query)
	if err != nil {
		return nil, 0, err
	}

	count, err := db.Count(clauses...)
	if err != nil {
		return nil, 0, errors.Default.Wrap(err, "error getting DB count of project")
	}

	if !query.NamesOnly && query.SortBy == projectSortLastRunAt {
		clauses = append(clauses, dal.Select("projects.*"), dal.Join(projectLastRunJoin))
	}
	clauses = append(clauses,
		dal.Orderby(orderBy),
		dal.Offset(query.GetSkip()),
		dal.Limit(query.GetPageSize()),
	)
	projects := make([]*models.Project, count)
	err = db.All(&projects, clauses...)
	if err != nil {
		return nil, 0, errors.Default.Wrap(err, "error finding DB project")
	}
	apiOutProjects := make([]*models.ApiOutputProject, len(projects))
	if query.NamesOnly {
		for idx, project := range projects {
			apiOutProjects[idx] = &models.ApiOutputProject{Project: *project}
		}
		return apiOutProjects, count, nil
	}
	g := new(errgroup.Group)
	for idx, project := range projects {
		tmpProject := *project
		tmpIdx := idx
		g.Go(func() error {
			apiOutputProject, err := makeProjectOutput(&tmpProject, true)
			if err != nil {
				logger.Error(err, "makeProjectOutput, name: %s", tmpProject.Name)
				return errors.Default.Wrap(err, "error making project output")
			}
			apiOutProjects[tmpIdx] = apiOutputProject
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, 0, errors.Convert(err)
	}
	return apiOutProjects, count, nil
}

// CreateProject accepts a project instance and insert it to database
func CreateProject(projectInput *models.ApiInputProject) (*models.ApiOutputProject, errors.Error) {
	// verify input
	if err := VerifyStruct(projectInput); err != nil {
		return nil, err
	}

	// create transaction to update multiple tables
	var err errors.Error
	tx := db.Begin()
	defer func() {
		if r := recover(); r != nil || err != nil {
			err = tx.Rollback()
			if err != nil {
				logger.Error(err, "PatchProject: failed to rollback")
			}
		}
	}()

	// create project first
	project := &models.Project{}
	project.BaseProject = projectInput.BaseProject
	err = db.Create(project)
	if err != nil {
		if db.IsDuplicationError(err) {
			return nil, errors.Conflict.New(fmt.Sprintf("A project named \"%s\" already exists.", project.Name))
		}
		return nil, errors.Default.Wrap(err, "error creating DB project")
	}

	projectInput.Metrics = withInsightsMetric(projectInput.Metrics, insightsLoaded())
	// check if we need flush the Metrics
	if len(projectInput.Metrics) > 0 {
		err = refreshProjectMetrics(tx, projectInput)
		if err != nil {
			return nil, err
		}
	}

	// create blueprint
	blueprint := newDefaultProjectBlueprint(project.Name)
	if projectInput.Blueprint != nil {
		blueprint = projectInput.Blueprint
	}
	err = tx.Create(blueprint)
	if err != nil {
		return nil, errors.Default.Wrap(err, "error creating DB blueprint")
	}

	// all good, commit transaction
	err = tx.Commit()
	if err != nil {
		return nil, err
	}

	// reload schedule
	err = reloadBlueprint(blueprint)
	if err != nil {
		return nil, err
	}

	return makeProjectOutput(project, false)
}

// newDefaultProjectBlueprint returns a Blueprint with no TimeAfter set, so data
// collection starts from the full available history. Callers that need a cutoff
// must set TimeAfter explicitly.
func newDefaultProjectBlueprint(projectName string) *models.Blueprint {
	return &models.Blueprint{
		Name:        projectName + "-Blueprint",
		ProjectName: projectName,
		Mode:        "NORMAL",
		Enable:      true,
		CronConfig:  "0 0 * * *",
		IsManual:    false,
		Connections: nil,
	}
}

// GetProject returns a Project
func GetProject(name string) (*models.ApiOutputProject, errors.Error) {
	// verify input
	if name == "" {
		return nil, errors.BadInput.New("project name is missing")
	}
	// load project
	project, err := getProjectByName(db, name)
	if err != nil {
		return nil, err
	}
	// convert to api output
	return makeProjectOutput(project, false)
}

// PatchProject FIXME ...
func PatchProject(name string, body map[string]interface{}) (*models.ApiOutputProject, errors.Error) {
	projectInput := &models.ApiInputProject{}

	// load input
	err := helper.DecodeMapStruct(body, projectInput, true)
	if err != nil {
		return nil, err
	}

	// wrap all operation inside a transaction
	tx := db.Begin()
	defer func() {
		if r := recover(); r != nil || err != nil {
			err = tx.Rollback()
			if err != nil {
				logger.Error(err, "PatchProject: failed to rollback")
			}
		}
	}()

	project, err := getProjectByName(tx, name, dal.Lock(true, false))
	if err != nil {
		return nil, err
	}

	// allowed to changed the name
	if projectInput.Name == "" {
		projectInput.Name = name
	}
	project.BaseProject = projectInput.BaseProject

	// name changed, updates the related entities as well
	if name != project.Name {
		// lock order: project row, then plugin rows such as OTel connections (by id), then core tables; hooks never take in-process lifecycle locks
		err = runProjectRenameHooks(tx, name, project.Name)
		if err != nil {
			return nil, err
		}
		// ProjectMetric
		err = tx.UpdateColumn(
			&models.ProjectMetricSetting{},
			"project_name", project.Name,
			dal.Where("project_name = ?", name),
		)
		if err != nil {
			return nil, err
		}

		// ProjectPrMetric
		err = tx.UpdateColumn(
			&crossdomain.ProjectPrMetric{},
			"project_name", project.Name,
			dal.Where("project_name = ?", name),
		)
		if err != nil {
			return nil, err
		}

		// ProjectIncidentDeploymentRelationship
		err = tx.UpdateColumn(
			&crossdomain.ProjectIncidentDeploymentRelationship{},
			"project_name", project.Name,
			dal.Where("project_name = ?", name),
		)
		if err != nil {
			return nil, err
		}

		// ProjectMapping
		err = tx.UpdateColumn(
			&crossdomain.ProjectMapping{},
			"project_name", project.Name,
			dal.Where("project_name = ?", name),
		)
		if err != nil {
			return nil, err
		}

		// Blueprint
		err = tx.UpdateColumn(
			&models.Blueprint{},
			"project_name", project.Name,
			dal.Where("project_name = ?", name),
		)
		if err != nil {
			return nil, err
		}

		// UserProjectMapping
		err = tx.UpdateColumn(
			&models.UserProjectMapping{},
			"project_name", project.Name,
			dal.Where("project_name = ?", name),
		)
		if err != nil {
			return nil, err
		}
		if projectService != nil {
			if err := projectService.RenameProject(tx, name, project.Name); err != nil {
				return nil, err
			}
		}
		// rename project
		err = tx.UpdateColumn(
			&models.Project{},
			"name", project.Name,
			dal.Where("name = ?", name),
		)
		if err != nil {
			return nil, err
		}
	}

	// Blueprint
	// err = tx.UpdateColumn(
	// 	&models.Blueprint{},
	// 	"enable", projectInput.Enable,
	// 	dal.Where("project_name = ?", name),
	// )
	// if err != nil {
	// 	return nil, err
	// }

	// refresh project metrics if needed
	if len(projectInput.Metrics) > 0 {
		projectInput.Metrics = withInsightsMetric(projectInput.Metrics, insightsLoaded())
		err = refreshProjectMetrics(tx, projectInput)
		if err != nil {
			return nil, err
		}
	}

	// update project itself
	err = tx.Update(project)
	if err != nil {
		return nil, err
	}

	// commit the transaction
	err = tx.Commit()
	if err != nil {
		return nil, err
	}

	// all good, render output
	return makeProjectOutput(project, false)
}

func thereAreUnfinishedPipelinesUnderProject(projectName string) (bool, errors.Error) {
	blueprint, err := GetBlueprintByProjectName(projectName)
	if err != nil {
		return false, err
	}
	if blueprint == nil {
		return false, nil
	}
	return thereAreUnfinishedPipelinesUnderBlueprint(blueprint.ID)
}

func thereAreUnfinishedPipelinesUnderBlueprint(blueprintID uint64) (bool, errors.Error) {
	// get the first page
	dbPipelines, count, err := GetDbPipelines(&PipelineQuery{BlueprintId: blueprintID})
	if err != nil {
		return false, err
	}
	if count <= 0 {
		return false, nil
	}
	for _, pipeline := range dbPipelines {
		if !slices.Contains(models.FinishedTaskStatus, pipeline.Status) {
			return true, nil
		}
	}
	return false, nil
}

// DeleteProject FIXME ...
func DeleteProject(name string) errors.Error {
	// verify input
	if name == "" {
		return errors.BadInput.New("project name is missing")
	}
	// verify exists
	_, err := getProjectByName(db, name)
	if err != nil {
		return err
	}
	// make sure there is no running pipelines in current projects
	pipelinesAreUnfinished, err := thereAreUnfinishedPipelinesUnderProject(name)
	if err != nil {
		return err
	}
	if pipelinesAreUnfinished {
		return errors.Conflict.New("There are unfinished pipelines in the current project. It cannot be deleted at this time.")
	}
	tx := db.Begin()
	defer func() {
		if r := recover(); r != nil || err != nil {
			err = tx.Rollback()
			if err != nil {
				logger.Error(err, "DeleteProject: failed to rollback")
			}
		}
	}()
	// lock order: project row, then plugin rows such as OTel connections (by id), then core tables; hooks never take in-process lifecycle locks
	if _, err = getProjectByName(tx, name, dal.Lock(true, false)); err != nil {
		return err
	}
	if err = runProjectDeleteHooks(tx, name); err != nil {
		return err
	}
	err = deleteProjectBlueprint(tx, name)
	if err != nil {
		return err
	}
	err = tx.Delete(&models.Project{}, dal.Where("name = ?", name))
	if err != nil {
		return errors.Default.Wrap(err, "error deleting project")
	}
	err = tx.Delete(&crossdomain.ProjectMapping{}, dal.Where("project_name = ?", name))
	if err != nil {
		return errors.Default.Wrap(err, "error deleting project")
	}
	err = tx.Delete(&models.ProjectMetricSetting{}, dal.Where("project_name = ?", name))
	if err != nil {
		return errors.Default.Wrap(err, "error deleting project metric setting")
	}
	err = tx.Delete(&crossdomain.ProjectPrMetric{}, dal.Where("project_name = ?", name))
	if err != nil {
		return errors.Default.Wrap(err, "error deleting project PR metric")
	}
	err = tx.Delete(&crossdomain.ProjectIncidentDeploymentRelationship{}, dal.Where("project_name = ?", name))
	if err != nil {
		return errors.Default.Wrap(err, "error deleting project Issue metric")
	}
	// UserProjectMapping keys Grafana visibility by project name, not a
	// generated ID. Without this, a later project recreated under the same
	// name silently inherits every stale mapping left by the deleted one,
	// handing its old viewers access to the new project's data.
	err = tx.Delete(&models.UserProjectMapping{}, dal.Where("project_name = ?", name))
	if err != nil {
		return errors.Default.Wrap(err, "error deleting user project mapping")
	}
	err = tx.Commit()
	return err
}

func runProjectDeleteHooks(tx dal.Transaction, projectName string) errors.Error {
	return plugin.TraversalPlugin(func(name string, pluginInst plugin.PluginMeta) errors.Error {
		if hook, ok := pluginInst.(plugin.ProjectDeleteHook); ok {
			// returned unwrapped: the hook's own message is the reason the
			// user sees for the rejected delete
			if err := hook.BeforeDeleteProject(tx, projectName); err != nil {
				return err
			}
		}
		return nil
	})
}

func runProjectRenameHooks(tx dal.Transaction, oldName string, newName string) errors.Error {
	return plugin.TraversalPlugin(func(name string, pluginInst plugin.PluginMeta) errors.Error {
		if hook, ok := pluginInst.(plugin.ProjectRenameHook); ok {
			// returned unwrapped: the hook's own message is the reason the
			// user sees for the rejected rename
			if err := hook.BeforeRenameProject(tx, oldName, newName); err != nil {
				return err
			}
		}
		return nil
	})
}

func deleteProjectBlueprint(tx dal.Transaction, projectName string) errors.Error {
	bp := &models.Blueprint{}
	err := tx.First(bp, dal.Where("project_name = ?", projectName))
	if err != nil {
		if !tx.IsErrorNotFound(err) {
			return errors.Default.Wrap(err, fmt.Sprintf("error finding blueprint associated with project %s", projectName))
		}
		return nil
	}
	err = bpManager.DeleteBlueprintInTransaction(tx, bp.ID)
	if err != nil {
		return errors.Default.Wrap(err, fmt.Sprintf("error deleting blueprint associated with project %s", projectName))
	}
	return nil
}

func getProjectByName(tx dal.Dal, name string, additionalClauses ...dal.Clause) (*models.Project, errors.Error) {
	project := &models.Project{}
	err := tx.First(project, append([]dal.Clause{dal.Where("name = ?", name)}, additionalClauses...)...)
	if err != nil {
		if tx.IsErrorNotFound(err) {
			return nil, errors.NotFound.Wrap(err, fmt.Sprintf("could not find project [%s] in DB", name))
		}
		return nil, errors.Default.Wrap(err, "error getting project from DB")
	}
	return project, nil
}

func refreshProjectMetrics(tx dal.Transaction, projectInput *models.ApiInputProject) errors.Error {
	err := tx.Delete(&models.ProjectMetricSetting{}, dal.Where("project_name = ?", projectInput.Name))
	if err != nil {
		return err
	}

	for _, baseMetric := range projectInput.Metrics {
		err = tx.Create(&models.ProjectMetricSetting{
			BaseProjectMetricSetting: models.BaseProjectMetricSetting{
				ProjectName: projectInput.Name,
				BaseMetric:  *baseMetric,
			},
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func makeProjectOutput(project *models.Project, withLastPipeline bool) (*models.ApiOutputProject, errors.Error) {
	projectOutput := &models.ApiOutputProject{}
	projectOutput.Project = *project
	// load project metrics
	projectMetrics := make([]models.ProjectMetricSetting, 0)
	err := db.All(&projectMetrics, dal.Where("project_name = ?", projectOutput.Name))
	if err != nil {
		return nil, errors.Default.Wrap(err, "failed to load project metrics")
	}
	// convert metric to api output
	if len(projectMetrics) > 0 {
		baseMetrics := make([]*models.BaseMetric, len(projectMetrics))
		for i, projectMetric := range projectMetrics {
			baseMetric := projectMetric.BaseMetric
			baseMetrics[i] = &baseMetric
		}
		projectOutput.Metrics = baseMetrics
	}

	// load blueprint
	projectOutput.Blueprint, err = GetBlueprintByProjectName(projectOutput.Name)
	if err != nil {
		return nil, errors.Default.Wrap(err, "Error to get blueprint by project")
	}
	if projectOutput.Blueprint != nil {
		if err := SanitizeBlueprint(projectOutput.Blueprint); err != nil {
			return nil, errors.Convert(err)
		}
	}
	if withLastPipeline {
		if projectOutput.Blueprint == nil {
			logger.Warn(fmt.Errorf("blueprint is nil"), "want to get latest pipeline, but blueprint is nil")
		} else {
			pipelines, pipelinesCount, err := GetPipelines(&PipelineQuery{
				BlueprintId: projectOutput.Blueprint.ID,
				Pagination: Pagination{
					PageSize: 1,
					Page:     1,
				},
			}, true)
			if err != nil {
				logger.Error(err, "GetPipelines, blueprint id: %d", projectOutput.Blueprint.ID)
				return nil, errors.Default.Wrap(err, "Error to get pipeline by blueprint id")
			}
			if pipelinesCount > 0 {
				projectOutput.LastPipeline = pipelines[0]
			}
		}
	}
	return projectOutput, err
}

// withInsightsMetric adds the always-on insights metric when the plugin is loaded and the payload leaves it out.
func withInsightsMetric(metrics []*models.BaseMetric, insightsLoaded bool) []*models.BaseMetric {
	if !insightsLoaded {
		return metrics
	}
	for _, metric := range metrics {
		if metric.PluginName == insightsPluginName {
			return metrics
		}
	}
	withInsights := make([]*models.BaseMetric, 0, len(metrics)+1)
	withInsights = append(withInsights, metrics...)
	return append(withInsights, &models.BaseMetric{PluginName: insightsPluginName, PluginOption: json.RawMessage("{}"), Enable: true})
}

func insightsLoaded() bool {
	_, err := plugin.GetPlugin(insightsPluginName)
	return err == nil
}
