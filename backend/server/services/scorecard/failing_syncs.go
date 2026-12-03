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

package scorecard

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/plugin"
)

const (
	// failureLookback bounds how far back a failure streak is followed. A longer streak shows this far back.
	failureLookback = 60 * 24 * time.Hour
	failureDateFmt  = "2006-01-02"
)

// pluginLabels names the plugins a team's tasks run, with the same labels as compliance_scorecard.sql's
// source_names, plus the CI and code quality plugins. A plugin that is not listed shows under its own name.
var pluginLabels = map[string]string{
	"jira":             "Jira",
	"github":           "GitHub",
	"gitlab":           "GitLab",
	"bitbucket":        "Bitbucket",
	"bitbucket_server": "Bitbucket Server",
	"azuredevops":      "Azure DevOps",
	"azuredevops_go":   "Azure DevOps",
	"gitee":            "Gitee",
	"tapd":             "TAPD",
	"zentao":           "ZenTao",
	"teambition":       "Teambition",
	"trello":           "Trello",
	"asana":            "Asana",
	"plane":            "Plane",
	"taiga":            "Taiga",
	"claude":           "Claude",
	"claude_otel":      "Claude Code (OTel)",
	"gh-copilot":       "GitHub Copilot",
	"cursor":           "Cursor",
	"codex":            "Codex",
	"sonarqube":        "SonarQube",
	"jenkins":          "Jenkins",
	"circleci":         "CircleCI",
	"bamboo":           "Bamboo",
	"argocd":           "ArgoCD",
	"aws":              "AWS",
	"webhook":          "Webhook",
}

// pipelineRun is one finished pipeline of a blueprint.
type pipelineRun struct {
	ID uint64
	At time.Time
}

// failedTask is one task that failed in a pipeline.
type failedTask struct {
	Plugin       string
	ConnectionID uint64 // 0 when the task has no connection
}

// failingSyncs describes the tasks that failed in the newest run, each with the first day of its unbroken run
// of failures. runs must be sorted newest first, and failures maps a pipeline id to its failed tasks. name
// returns the connection's name, or "" when it has none. It returns "" when the newest run has no failure.
func failingSyncs(runs []pipelineRun, failures map[uint64][]failedTask, name func(failedTask) string) string {
	if len(runs) == 0 {
		return ""
	}
	entries := make([]string, 0, len(failures[runs[0].ID]))
	seen := make(map[failedTask]bool)
	for _, task := range failures[runs[0].ID] {
		if seen[task] {
			continue
		}
		seen[task] = true
		since := runs[0].At
		for _, run := range runs[1:] {
			if !containsTask(failures[run.ID], task) {
				break
			}
			since = run.At
		}
		entries = append(entries, describeFailure(task, name(task), since))
	}
	sort.Strings(entries)
	return strings.Join(entries, "; ")
}

func containsTask(tasks []failedTask, want failedTask) bool {
	for _, t := range tasks {
		if t == want {
			return true
		}
	}
	return false
}

func describeFailure(task failedTask, connectionName string, since time.Time) string {
	label, ok := pluginLabels[task.Plugin]
	if !ok {
		label = task.Plugin
	}
	switch {
	case connectionName != "":
		return fmt.Sprintf("%s (connection %q) failing since %s", label, connectionName, since.UTC().Format(failureDateFmt))
	case task.ConnectionID != 0:
		return fmt.Sprintf("%s (connection #%d) failing since %s", label, task.ConnectionID, since.UTC().Format(failureDateFmt))
	default:
		return fmt.Sprintf("%s failing since %s", label, since.UTC().Format(failureDateFmt))
	}
}

// connectionIDOf reads the connection id a task was started with. JSON numbers arrive as float64.
func connectionIDOf(options map[string]interface{}) uint64 {
	switch v := options["connectionId"].(type) {
	case float64:
		if v > 0 {
			return uint64(v)
		}
	case uint64:
		return v
	case int:
		if v > 0 {
			return uint64(v)
		}
	case int64:
		if v > 0 {
			return uint64(v)
		}
	}
	return 0
}

type blueprintRow struct {
	ID          uint64
	ProjectName string
}

type pipelineRow struct {
	ID          uint64
	BlueprintID uint64
	BeganAt     *time.Time
	FinishedAt  *time.Time
}

// connectionTables says which table holds a plugin's connections.
type connectionTables func(pluginName string) (table string, ok bool)

// RegisteredConnectionTable finds the connection table of a loaded plugin.
func RegisteredConnectionTable(pluginName string) (string, bool) {
	meta, err := plugin.GetPlugin(pluginName)
	if err != nil {
		return "", false
	}
	source, ok := meta.(plugin.PluginSource)
	if !ok {
		return "", false
	}
	return source.Connection().TableName(), true
}

// SyncReader finds, for every project, which of its syncs failed in the newest run of its blueprint.
type SyncReader struct {
	db     allReader
	tables connectionTables
	logger log.Logger
}

// NewSyncReader returns a reader over db. tables says where each plugin keeps its connections. None may be nil.
func NewSyncReader(db allReader, tables connectionTables, logger log.Logger) (*SyncReader, errors.Error) {
	if db == nil || tables == nil || logger == nil {
		return nil, errors.Default.New("scorecard sync reader: nil dependency")
	}
	return &SyncReader{db: db, tables: tables, logger: logger}, nil
}

// FailingSyncs returns a readable list per project name, for the projects whose newest finished blueprint run
// had a failed task. Healthy projects are absent. Failed syncs are shown only; they never change a level.
func (r *SyncReader) FailingSyncs(now time.Time) (map[string]string, errors.Error) {
	projectOf, err := r.projectsByBlueprint()
	if err != nil {
		return nil, err
	}
	if len(projectOf) == 0 {
		return map[string]string{}, nil
	}
	runsOf, err := r.recentRuns(projectOf, now)
	if err != nil {
		return nil, err
	}
	if len(runsOf) == 0 {
		return map[string]string{}, nil
	}
	failures, err := r.failedTasks(runsOf)
	if err != nil {
		return nil, err
	}
	names := newConnectionNames(r.db, r.tables, r.logger)
	result := make(map[string]string)
	for blueprintID, runs := range runsOf {
		text := failingSyncs(runs, failures, names.lookup)
		if text == "" {
			continue
		}
		project := projectOf[blueprintID]
		if existing := result[project]; existing != "" {
			text = existing + "; " + text
		}
		result[project] = text
	}
	return result, nil
}

// projectsByBlueprint maps each blueprint that belongs to a project to that project's name.
func (r *SyncReader) projectsByBlueprint() (map[uint64]string, errors.Error) {
	var blueprints []blueprintRow
	err := r.db.All(&blueprints,
		dal.Select("id, project_name"),
		dal.From("_devlake_blueprints"),
		dal.Where("project_name <> ''"),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "read the blueprints of every project")
	}
	projectOf := make(map[uint64]string, len(blueprints))
	for _, b := range blueprints {
		projectOf[b.ID] = b.ProjectName
	}
	return projectOf, nil
}

// recentRuns lists each blueprint's finished pipelines of the last failureLookback, newest first.
func (r *SyncReader) recentRuns(projectOf map[uint64]string, now time.Time) (map[uint64][]pipelineRun, errors.Error) {
	blueprintIDs := make([]uint64, 0, len(projectOf))
	for id := range projectOf {
		blueprintIDs = append(blueprintIDs, id)
	}
	var pipelines []pipelineRow
	err := r.db.All(&pipelines,
		dal.Select("id, blueprint_id, began_at, finished_at"),
		dal.From("_devlake_pipelines"),
		dal.Where("blueprint_id IN ? AND finished_at IS NOT NULL AND finished_at >= ?", blueprintIDs, now.Add(-failureLookback)),
		dal.Orderby("id DESC"),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "read the recent pipelines of every blueprint")
	}
	runsOf := make(map[uint64][]pipelineRun)
	for _, p := range pipelines {
		at := *p.FinishedAt
		if p.BeganAt != nil {
			at = *p.BeganAt
		}
		runsOf[p.BlueprintID] = append(runsOf[p.BlueprintID], pipelineRun{ID: p.ID, At: at})
	}
	return runsOf, nil
}

// failedTasks lists the failed tasks of every run, by pipeline id.
func (r *SyncReader) failedTasks(runsOf map[uint64][]pipelineRun) (map[uint64][]failedTask, errors.Error) {
	var pipelineIDs []uint64
	for _, runs := range runsOf {
		for _, run := range runs {
			pipelineIDs = append(pipelineIDs, run.ID)
		}
	}
	var tasks []models.Task
	err := r.db.All(&tasks,
		dal.Select("pipeline_id, plugin, options"),
		dal.Where("pipeline_id IN ? AND status = ?", pipelineIDs, models.TASK_FAILED),
	)
	if err != nil {
		return nil, errors.Default.Wrap(err, "read the failed tasks of the recent pipelines")
	}
	failures := make(map[uint64][]failedTask)
	for _, t := range tasks {
		failures[t.PipelineId] = append(failures[t.PipelineId], failedTask{Plugin: t.Plugin, ConnectionID: connectionIDOf(t.Options)})
	}
	return failures, nil
}

// connectionNames looks up connection names, once per connection.
type connectionNames struct {
	db     allReader
	tables connectionTables
	logger log.Logger
	cache  map[failedTask]string
}

func newConnectionNames(db allReader, tables connectionTables, logger log.Logger) *connectionNames {
	return &connectionNames{db: db, tables: tables, logger: logger, cache: make(map[failedTask]string)}
}

// lookup returns the connection's name, or "" when it can't be found. A missing name is never an error:
// the list then shows the connection id.
func (c *connectionNames) lookup(task failedTask) string {
	if task.ConnectionID == 0 {
		return ""
	}
	if name, ok := c.cache[task]; ok {
		return name
	}
	name := ""
	if table, ok := c.tables(task.Plugin); ok {
		var rows []struct{ Name string }
		err := c.db.All(&rows, dal.Select("name"), dal.From(table), dal.Where("id = ?", task.ConnectionID))
		switch {
		case err != nil:
			c.logger.Warn(err, "scorecard: read the name of connection %d of plugin %s", task.ConnectionID, task.Plugin)
		case len(rows) > 0:
			name = rows[0].Name
		}
	}
	c.cache[task] = name
	return name
}
