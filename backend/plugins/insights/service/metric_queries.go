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

package service

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"gorm.io/gorm"
)

const (
	fromParam        = "from"
	toParam          = "to"
	utcOffsetParam   = "utc_offset_s"
	prodPatternParam = "prod_pattern"

	includePrefix     = "-- include:"
	fragmentDirectory = "sql/metrics/fragments/"
)

// contractColumns are the columns every metric query returns first, in order.
var contractColumns = []string{"value", "n", "numerator", "denominator"}

var (
	extraNamePattern    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	includeLinePattern  = regexp.MustCompile(`^-- include: ([a-z][a-z0-9_]*)$`)
	optionalMetricNames = []string{fromParam, toParam, utcOffsetParam, prodPatternParam}
)

// Metric is one health metric: its query and the definition the scorecard reads.
type Metric struct {
	Key        models.MetricKey
	SQL        string
	Axis       models.Axis
	Label      string
	Unit       string
	Direction  int        // 1 higher is better, -1 lower is better, 0 descriptive
	Anchors    [4]float64 // elite, high, medium, low
	Weight     float64
	WindowDays int
	MinN       int64
	Kind       models.Kind
	Gates      []models.Gate
	Formula    string
	Source     string
	Extras     []string      // extra result columns, after the contract columns
	Timeout    time.Duration // 0 = defaultTimeout
}

func (m Metric) ID() models.QueryID { return models.QueryID("metric." + string(m.Key)) }

// MetricWindow is the half-open window [From, To) a metric is computed for.
type MetricWindow struct{ From, To time.Time }

type MetricRegistry struct {
	metrics []Metric
	keys    map[models.MetricKey]struct{}
}

func NewMetricRegistry(metrics ...Metric) (*MetricRegistry, errors.Error) {
	registry := &MetricRegistry{keys: make(map[models.MetricKey]struct{}, len(metrics))}
	for _, metric := range metrics {
		if metric.Key == "" {
			return nil, errors.Default.New("metric key is empty")
		}
		if _, exists := registry.keys[metric.Key]; exists {
			return nil, errors.Default.New(fmt.Sprintf("metric %s: registered twice", metric.ID()))
		}
		if reason := validateMetric(metric); reason != "" {
			return nil, errors.Default.New(fmt.Sprintf("metric %s: %s", metric.ID(), reason))
		}
		registry.keys[metric.Key] = struct{}{}
		registry.metrics = append(registry.metrics, metric)
	}
	return registry, nil
}

func validateMetric(metric Metric) string {
	if metric.Timeout < 0 {
		return "timeout must not be negative"
	}
	if metric.Timeout > 0 && metric.Timeout < time.Second {
		return "timeout must be 0 (default) or at least 1s"
	}
	if reason := validateSQL(metric.SQL, nil, optionalMetricNames); reason != "" {
		return reason
	}
	if !containsAxis(metric.Axis) {
		return fmt.Sprintf("axis %q is not one of the %d known axes", metric.Axis, len(models.Axes()))
	}
	if reason := validateScoring(metric); reason != "" {
		return reason
	}
	if metric.WindowDays < 0 {
		return "window days must not be negative"
	}
	if metric.MinN < 0 {
		return "min n must not be negative"
	}
	if !containsKind(metric.Kind) {
		return fmt.Sprintf("kind %q is not window, rebuilt or stored", metric.Kind)
	}
	for _, gate := range metric.Gates {
		if !containsGate(gate) {
			return fmt.Sprintf("gate %q is not a known gate", gate)
		}
	}
	if reason := validateExtras(metric.Extras); reason != "" {
		return reason
	}
	for name, text := range map[string]string{"formula": metric.Formula, "source": metric.Source, "label": metric.Label} {
		if strings.TrimSpace(text) == "" {
			return name + " is empty"
		}
	}
	return ""
}

func validateScoring(metric Metric) string {
	if metric.Direction < -1 || metric.Direction > 1 {
		return fmt.Sprintf("direction %d must be -1, 0 or 1", metric.Direction)
	}
	if metric.Weight < 0 {
		return "weight must not be negative"
	}
	if metric.Direction == 0 {
		if metric.Weight != 0 {
			return "weight must be 0 for a descriptive metric"
		}
		return ""
	}
	dir := float64(metric.Direction)
	for i := 0; i < len(metric.Anchors)-1; i++ {
		if dir*metric.Anchors[i] <= dir*metric.Anchors[i+1] {
			return fmt.Sprintf("anchors %v must go from best to worst strictly in direction %d", metric.Anchors, metric.Direction)
		}
	}
	return ""
}

func validateExtras(extras []string) string {
	seen := make(map[string]struct{}, len(extras))
	for _, extra := range extras {
		if !extraNamePattern.MatchString(extra) {
			return fmt.Sprintf("extra %q must match %s", extra, extraNamePattern)
		}
		for _, reserved := range contractColumns {
			if extra == reserved {
				return fmt.Sprintf("extra %q is a contract column", extra)
			}
		}
		if _, dup := seen[extra]; dup {
			return fmt.Sprintf("extra %q is declared twice", extra)
		}
		seen[extra] = struct{}{}
	}
	return ""
}

func containsAxis(axis models.Axis) bool {
	for _, known := range models.Axes() {
		if axis == known {
			return true
		}
	}
	return false
}

func containsKind(kind models.Kind) bool {
	for _, known := range models.Kinds() {
		if kind == known {
			return true
		}
	}
	return false
}

func containsGate(gate models.Gate) bool {
	for _, known := range models.Gates() {
		if gate == known {
			return true
		}
	}
	return false
}

func (r *MetricRegistry) Stored() []Metric {
	stored := make([]Metric, 0, len(r.metrics))
	for _, metric := range r.metrics {
		if metric.Kind == models.KindStored {
			stored = append(stored, metric)
		}
	}
	return stored
}

// ExpandFragments inlines the embedded fragments into a metric's SQL; it panics on a bad include.
func ExpandFragments(sqlText string) string { return expandIncludes(sqlText, sqlFiles) }

func mustMetricSQL(path string) string { return ExpandFragments(mustSQL(path)) }

// expandIncludes replaces each line that is exactly "-- include: <name>" with the fragment's text.
func expandIncludes(sqlText string, fsys fs.FS) string {
	lines := strings.Split(sqlText, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), includePrefix) {
			continue
		}
		match := includeLinePattern.FindStringSubmatch(line)
		if match == nil {
			panic(fmt.Sprintf("insights sql: malformed include line %q", line))
		}
		lines[i] = readFragment(fsys, match[1])
	}
	return strings.Join(lines, "\n")
}

func readFragment(fsys fs.FS, name string) string {
	content, err := fs.ReadFile(fsys, fragmentDirectory+name+".sql")
	if err != nil {
		panic(fmt.Sprintf("insights sql: fragment %q: %v", name, err))
	}
	text := strings.TrimRight(string(content), " \t\r\n")
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), includePrefix) {
			panic(fmt.Sprintf("insights sql: fragment %q includes another fragment", name))
		}
	}
	if strings.HasSuffix(text, ",") {
		panic(fmt.Sprintf("insights sql: fragment %q ends with a comma", name))
	}
	return text
}

func DefaultMetrics() []Metric {
	definitions := append(storedDefinitions(), windowDefinitions()...)
	metrics := make([]Metric, 0, len(definitions))
	for _, metric := range definitions {
		metric.SQL = mustMetricSQL("sql/metrics/" + string(metric.Key) + ".sql")
		metrics = append(metrics, metric)
	}
	return metrics
}

// ProjectSettingsReader is the part of the settings store the metric reader uses.
type ProjectSettingsReader interface {
	Get(project string) (StoredSettings, errors.Error)
}

type MetricReader struct {
	reader   *gorm.DB
	logger   log.Logger
	now      func() time.Time
	settings ProjectSettingsReader
}

func NewMetricReader(reader *gorm.DB, logger log.Logger, now func() time.Time, settings ProjectSettingsReader) (*MetricReader, errors.Error) {
	if reader == nil {
		return nil, errors.Default.New("metric reader needs a database connection")
	}
	if logger == nil {
		return nil, errors.Default.New("metric reader needs a logger")
	}
	if now == nil {
		return nil, errors.Default.New("metric reader needs a clock")
	}
	if settings == nil {
		return nil, errors.Default.New("metric reader needs a project settings store")
	}
	return &MetricReader{reader: reader, logger: logger, now: now, settings: settings}, nil
}

// Run returns the metric's single row for one project.
func (r *MetricReader) Run(ctx context.Context, metric Metric, project string, window MetricWindow) (models.MetricRow, errors.Error) {
	if strings.TrimSpace(project) == "" {
		return models.MetricRow{}, errors.BadInput.New("project is required")
	}
	start := r.now()
	row, err := r.run(ctx, metric, project, window)
	r.logger.Info("insights query %s project=%s took=%dms outcome=%s", metric.ID(), project, r.now().Sub(start).Milliseconds(), runOutcome(err))
	return row, err
}

func (r *MetricReader) run(ctx context.Context, metric Metric, project string, window MetricWindow) (models.MetricRow, errors.Error) {
	args, bindErr := r.bindArgs(metric, project, window)
	if bindErr != nil {
		return models.MetricRow{}, bindErr
	}
	limit := metric.Timeout
	if limit == 0 {
		limit = defaultTimeout
	}
	var rows []models.MetricRow
	err := ReadOnlyTx(ctx, r.reader, TxLimits{Acquire: defaultAcquireWait, Statement: limit}, func(tx *gorm.DB) error {
		cursor, err := tx.Raw(metric.SQL, args...).Rows()
		if err != nil {
			return err
		}
		defer cursor.Close()
		columns, err := cursor.Columns()
		if err != nil {
			return err
		}
		if colErr := checkColumns(metric, columns); colErr != nil {
			return colErr
		}
		for cursor.Next() {
			row, scanErr := scanMetricRow(metric, cursor)
			if scanErr != nil {
				return scanErr
			}
			rows = append(rows, row)
		}
		return cursor.Err()
	})
	if err != nil {
		return models.MetricRow{}, err
	}
	switch len(rows) {
	case 0:
		return models.MetricRow{}, nil
	case 1:
		return rows[0], nil
	}
	return models.MetricRow{}, errors.Default.New(fmt.Sprintf("metric %s: query must return one row", metric.ID()))
}

// bindArgs binds the named parameters the SQL uses; settings are read only when it needs them.
func (r *MetricReader) bindArgs(metric Metric, project string, window MetricWindow) ([]interface{}, errors.Error) {
	args := []interface{}{sql.Named(projectsParam, []string{project})}
	used := make(map[string]struct{})
	for _, match := range namedParamPattern.FindAllStringSubmatch(metric.SQL, -1) {
		used[match[1]] = struct{}{}
	}
	if _, ok := used[fromParam]; ok {
		args = append(args, sql.Named(fromParam, window.From.UTC()))
	}
	if _, ok := used[toParam]; ok {
		args = append(args, sql.Named(toParam, window.To.UTC()))
	}
	_, needsOffset := used[utcOffsetParam]
	_, needsPattern := used[prodPatternParam]
	if !needsOffset && !needsPattern {
		return args, nil
	}
	stored, err := r.settings.Get(project)
	if err != nil {
		return nil, err
	}
	if needsOffset {
		args = append(args, sql.Named(utcOffsetParam, r.utcOffset(project, stored.Settings.Timezone, window.To)))
	}
	if needsPattern {
		args = append(args, sql.Named(prodPatternParam, ProductionPattern(stored.Settings.ProductionEnvironments)))
	}
	return args, nil
}

func (r *MetricReader) utcOffset(project, zone string, at time.Time) int {
	offset, err := UTCOffsetSeconds(zone, at)
	if err == nil {
		return offset
	}
	r.logger.Warn(err, "insights project=%s has an unusable timezone %q; using %s", project, zone, DefaultTimezone)
	fallback, fallbackErr := UTCOffsetSeconds(DefaultTimezone, at)
	if fallbackErr != nil {
		return 0
	}
	return fallback
}

func checkColumns(metric Metric, got []string) error {
	want := append(append([]string{}, contractColumns...), metric.Extras...)
	if len(got) == len(want) {
		same := true
		for i := range want {
			if got[i] != want[i] {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}
	return errors.Default.New(fmt.Sprintf("metric %s: query returned columns %s, want %s", metric.ID(), strings.Join(got, ","), strings.Join(want, ",")))
}

func scanMetricRow(metric Metric, cursor *sql.Rows) (models.MetricRow, error) {
	var value, numerator, denominator sql.NullFloat64
	var n sql.NullInt64
	extras := make([]sql.NullFloat64, len(metric.Extras))
	dest := []interface{}{&value, &n, &numerator, &denominator}
	for i := range extras {
		dest = append(dest, &extras[i])
	}
	if err := cursor.Scan(dest...); err != nil {
		return models.MetricRow{}, err
	}
	if !n.Valid {
		return models.MetricRow{}, errors.Default.New(fmt.Sprintf("metric %s: n must not be NULL", metric.ID()))
	}
	row := models.MetricRow{Value: nullableFloat(value), N: n.Int64, Numerator: nullableFloat(numerator), Denominator: nullableFloat(denominator)}
	if len(extras) > 0 {
		row.Extras = make(map[string]*float64, len(extras))
		for i, name := range metric.Extras {
			row.Extras[name] = nullableFloat(extras[i])
		}
	}
	return row, nil
}

func nullableFloat(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	return &v.Float64
}

func storedDefinitions() []Metric {
	return []Metric{
		{
			Key: models.MetricTestCoveragePct, Axis: models.AxisQuality, Label: "Test coverage", Unit: "percent",
			Direction: 1, Anchors: [4]float64{85, 70, 50, 30}, Weight: 0.75, MinN: 1, Kind: models.KindStored,
			Formula: "The share of coverable lines that tests cover, across the project's Sonar projects.",
			Source:  "cq_file_metrics, project_mapping",
		},
		{
			Key: models.MetricDuplicationPct, Axis: models.AxisQuality, Label: "Code duplication", Unit: "percent",
			Direction: -1, Anchors: [4]float64{1, 3, 5, 10}, Weight: 0.5, MinN: 1, Kind: models.KindStored,
			Formula: "The share of lines that are duplicated, across the project's Sonar projects.",
			Source:  "cq_file_metrics, project_mapping",
		},
		{
			Key: models.MetricTechDebtRatio, Axis: models.AxisQuality, Label: "Technical debt ratio", Unit: "percent",
			Direction: -1, Anchors: [4]float64{5, 10, 20, 40}, Weight: 0.75, MinN: 1, Kind: models.KindStored,
			Formula: "The estimated cost to fix the code smells as a share of the cost to rewrite the code.",
			Source:  "cq_file_metrics, project_mapping",
		},
		{
			Key: models.MetricSonarBugDensity, Axis: models.AxisQuality, Label: "Bug density", Unit: "bugs/1k lines",
			Direction: -1, Anchors: [4]float64{0.5, 1.5, 4, 10}, Weight: 0.5, MinN: 1, Kind: models.KindStored,
			Formula: "Sonar bugs per thousand lines of code.",
			Source:  "cq_file_metrics, project_mapping",
		},
		{
			Key: models.MetricStaleBranchShare, Axis: models.AxisFlow, Label: "Stale branch share", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.10, 0.25, 0.45, 0.70}, Weight: 0.5, MinN: 1, Kind: models.KindStored,
			Formula: "The share of non-default branches whose last commit is older than 30 days.",
			Source:  "refs, commits, project_mapping",
		},
	}
}

func windowDefinitions() []Metric {
	return []Metric{
		{
			Key: models.MetricDeployFreqPerDay, Axis: models.AxisThroughput, Label: "Deployment frequency", Unit: "deploys/day",
			Direction: 1, Anchors: [4]float64{1.0, 0.142, 0.033, 0.0055}, Weight: 1.0, WindowDays: 28, MinN: 0, Kind: models.KindWindow,
			Formula: "Successful production deployments in the window divided by its days; a repeat success of the same commit within an hour counts once. It is empty when the project has no deployment data at all.",
			Source:  "cicd_deployment_commits, project_mapping",
		},
		{
			Key: models.MetricLeadTimeHP50, Axis: models.AxisThroughput, Label: "Lead time for changes", Unit: "hours",
			Direction: -1, Anchors: [4]float64{24, 168, 720, 4320}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Extras:  []string{"p85_h", "to_merge_p50_h"},
			Formula: "The median hours from a pull request's first commit to its production deployment, for pull requests deployed in the window.",
			Source:  "project_pr_metrics, cicd_deployment_commits, project_mapping",
		},
		{
			Key: models.MetricDeployBatchLocP50, Axis: models.AxisThroughput, Label: "Deploy batch size", Unit: "lines/deploy",
			Direction: -1, Anchors: [4]float64{200, 600, 1500, 4000}, Weight: 0.5, WindowDays: 28, MinN: 5, Kind: models.KindWindow,
			Gates:   []models.Gate{models.GateBatch},
			Formula: "The median lines changed by the pull requests shipped in each production deployment.",
			Source:  "cicd_deployment_commits, project_pr_metrics, pull_requests, project_mapping",
		},
		{
			Key: models.MetricPrSizeLocP50, Axis: models.AxisThroughput, Label: "Pull request size", Unit: "lines",
			Direction: -1, Anchors: [4]float64{200, 400, 800, 2000}, Weight: 0.75, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The median lines added plus deleted by pull requests merged in the window.",
			Source:  "pull_requests, project_mapping",
		},
		{
			Key: models.MetricChangeFailureRate, Axis: models.AxisStability, Label: "Change failure rate", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.05, 0.10, 0.15, 0.40}, Weight: 1.0, WindowDays: 90, MinN: 5, Kind: models.KindWindow,
			Formula: "Every failed production run that was not cancelled counts as a failure, and only a successful re-run of the same commit and environment within an hour is merged into the first. A success followed within 7 days by a revert or hotfix pull request also counts, divided by all production runs; projects with linked incidents count the successes that have one instead.",
			Source:  "cicd_deployment_commits, pull_requests, project_incident_deployment_relationships, project_mapping",
		},
		{
			Key: models.MetricRecoveryHP50, Axis: models.AxisStability, Label: "Time to recover", Unit: "hours",
			Direction: -1, Anchors: [4]float64{1, 24, 168, 720}, Weight: 1.0, WindowDays: 90, MinN: 3, Kind: models.KindWindow,
			Formula: "The median hours from a failed production deployment to the next successful one, or from a linked incident's creation to its resolution.",
			Source:  "cicd_deployment_commits, incidents, project_incident_deployment_relationships, project_mapping",
		},
		{
			Key: models.MetricRollbackRate, Axis: models.AxisStability, Label: "Rollback rate", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.01, 0.03, 0.07, 0.15}, Weight: 0.75, WindowDays: 90, MinN: 5, Kind: models.KindWindow,
			Formula: "The share of successful production deployments that went back to a commit already deployed there.",
			Source:  "cicd_deployment_commits, project_mapping",
		},
		{
			Key: models.MetricEscapedDefectRate, Axis: models.AxisQuality, Label: "Escaped defect rate", Unit: "per 100 PRs",
			Direction: -1, Anchors: [4]float64{5, 15, 30, 50}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "Production bugs created within 14 days of a production deployment, per 100 pull requests merged in the window.",
			Source:  "issues, issue_labels, board_issues, cicd_deployment_commits, pull_requests, project_mapping",
		},
		{
			Key: models.MetricReworkRate, Axis: models.AxisQuality, Label: "Rework rate", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.05, 0.12, 0.25, 0.40}, Weight: 1.0, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Formula: "The share of commits on reviewed pull requests that were authored after the first human review.",
			Source:  "pull_requests, pull_request_comments, pull_request_commits, accounts, project_mapping",
		},
		{
			Key: models.MetricCriticalVulnOpen, Axis: models.AxisQuality, Label: "Open critical vulnerabilities", Unit: "count",
			Direction: -1, Anchors: [4]float64{0, 2, 6, 15}, Weight: 1.0, MinN: 1, Kind: models.KindRebuilt,
			Formula: "Blocker and critical Sonar vulnerabilities that were open at the end of the window.",
			Source:  "cq_issues, project_mapping",
		},
		{
			Key: models.MetricVulnAgeP90Days, Axis: models.AxisQuality, Label: "Vulnerability age", Unit: "days",
			Direction: -1, Anchors: [4]float64{7, 30, 90, 180}, Weight: 0.5, MinN: 1, Kind: models.KindRebuilt,
			Formula: "The 90th percentile age in days of the Sonar vulnerabilities open at the end of the window.",
			Source:  "cq_issues, project_mapping",
		},
		{
			Key: models.MetricReopenRate, Axis: models.AxisQuality, Label: "Reopen rate", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.02, 0.05, 0.12, 0.25}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "Issues moved from a done status back to an open one in the window, divided by the issues resolved in it.",
			Source:  "issue_changelogs, issues, board_issues, project_mapping",
		},
		{
			Key: models.MetricCiPassRate, Axis: models.AxisCIHealth, Label: "CI pass rate", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{0.95, 0.90, 0.80, 0.60}, Weight: 1.0, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Formula: "The share of pipeline runs finished in the window that succeeded, leaving out cancelled and child runs.",
			Source:  "cicd_pipelines, project_mapping",
		},
		{
			Key: models.MetricPipelineDurP75Min, Axis: models.AxisCIHealth, Label: "Pipeline duration", Unit: "minutes",
			Direction: -1, Anchors: [4]float64{10, 20, 45, 90}, Weight: 0.75, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Formula: "The 75th percentile duration in minutes of the successful pipeline runs finished in the window.",
			Source:  "cicd_pipelines, project_mapping",
		},
		{
			Key: models.MetricCiQueueP75Min, Axis: models.AxisCIHealth, Label: "CI queue time", Unit: "minutes",
			Direction: -1, Anchors: [4]float64{1, 5, 15, 45}, Weight: 0.5, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Formula: "The 75th percentile minutes pipeline runs waited in the queue; empty unless at least half of the runs report a queue time.",
			Source:  "cicd_pipelines, project_mapping",
		},
		{
			Key: models.MetricCiRerunRate, Axis: models.AxisCIHealth, Label: "CI rerun rate", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.02, 0.07, 0.15, 0.30}, Weight: 0.75, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Formula: "The share of pipeline and commit pairs finished in the window that ran more than once.",
			Source:  "cicd_pipelines, cicd_pipeline_commits, project_mapping",
		},
		{
			Key: models.MetricCiCostPerPr, Axis: models.AxisCIHealth, Label: "CI cost per pull request", Unit: "USD",
			Direction: -1, Anchors: [4]float64{2, 6, 15, 40}, Weight: 0.75, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Gates:   []models.Gate{models.GateAWSOnly},
			Formula: "The estimated cost of the AWS CodeBuild builds and pipeline actions that started in the window, divided by the pull requests merged in it.",
			Source:  "_tool_aws_action_executions, _tool_aws_codebuild_builds, pull_requests, project_mapping",
		},
		{
			Key: models.MetricCiBeforeMergeShare, Axis: models.AxisCIHealth, Label: "Green CI before merge", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{0.99, 0.95, 0.85, 0.60}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The share of pull requests merged in the window whose last commit had a successful pipeline run finished before the merge.",
			Source:  "pull_requests, cicd_pipelines, cicd_pipeline_commits, project_mapping",
		},
		{
			Key: models.MetricUnreviewedMergeRate, Axis: models.AxisCIHealth, Label: "Unreviewed merge rate", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.01, 0.03, 0.08, 0.20}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The share of pull requests merged in the window that no person other than the author reviewed.",
			Source:  "pull_requests, pull_request_comments, accounts, project_mapping",
		},
		{
			Key: models.MetricDirectPushShare, Axis: models.AxisCIHealth, Label: "Direct push share", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.01, 0.05, 0.15, 0.35}, Weight: 1.0, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Formula: "The share of commits authored in the window, by people rather than bots, that are in no pull request and are not a pull request merge commit.",
			Source:  "commits, repo_commits, pull_requests, pull_request_commits, project_mapping",
		},
		{
			Key: models.MetricRubberStampRate, Axis: models.AxisCIHealth, Label: "Rubber-stamp rate", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.02, 0.08, 0.20, 0.40}, Weight: 0.75, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "Of the pull requests over 300 changed lines merged in the window, the share approved by someone other than the author with no review comments at all.",
			Source:  "pull_requests, pull_request_comments, accounts, project_mapping",
		},
		{
			Key: models.MetricFlowEfficiencyPct, Axis: models.AxisFlow, Label: "Flow efficiency", Unit: "percent",
			Direction: 1, Anchors: [4]float64{60, 40, 25, 15}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The average share of a merged pull request's cycle, from first commit to merge, spent coding or under review rather than waiting.",
			Source:  "pull_requests, project_pr_metrics, pull_request_comments, accounts, project_mapping",
		},
		{
			Key: models.MetricPickupTimeHP50, Axis: models.AxisFlow, Label: "Review pickup time", Unit: "hours",
			Direction: -1, Anchors: [4]float64{2, 8, 24, 72}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The median hours from a pull request being opened to its first comment from a person other than the author.",
			Source:  "pull_requests, pull_request_comments, accounts, project_mapping",
		},
		{
			Key: models.MetricWipPerDev, Axis: models.AxisFlow, Label: "Work in progress per developer", Unit: "items",
			Direction: -1, Anchors: [4]float64{1.5, 3.0, 5.0, 8.0}, Weight: 0.75, MinN: 10, Kind: models.KindRebuilt,
			Formula: "The issues in progress at the end of the window divided by the people assigned to them.",
			Source:  "issues, issue_changelogs, board_issues, project_mapping",
		},
		{
			Key: models.MetricAgingWipShare, Axis: models.AxisFlow, Label: "Aging work in progress", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.05, 0.15, 0.30, 0.50}, Weight: 1.0, MinN: 10, Kind: models.KindRebuilt,
			Formula: "The share of issues in progress at the end of the window that are older than 85% of the issues their board resolved in the previous 180 days.",
			Source:  "issues, issue_changelogs, board_issues, project_mapping",
		},
		{
			Key: models.MetricNetFlowRatio, Axis: models.AxisFlow, Label: "Net flow ratio", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.95, 1.05, 1.20, 1.50}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The issues created in the window divided by the issues resolved in it.",
			Source:  "issues, board_issues, project_mapping",
		},
		{
			Key: models.MetricStgToProdLagH, Axis: models.AxisFlow, Label: "Staging to production lag", Unit: "hours",
			Direction: -1, Anchors: [4]float64{4, 24, 72, 240}, Weight: 0.75, WindowDays: 28, MinN: 5, Kind: models.KindWindow,
			Formula: "The median hours from a commit's first successful staging deployment to its first successful production deployment in the window.",
			Source:  "cicd_deployment_commits, project_mapping",
		},
		{
			Key: models.MetricReviewRoundsP50, Axis: models.AxisFlow, Label: "Review rounds", Unit: "count",
			Direction: -1, Anchors: [4]float64{1.0, 2.0, 3.5, 5.0}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The median review rounds of pull requests merged in the window: one plus the changes-requested reviews from people.",
			Source:  "pull_requests, pull_request_comments, accounts, project_mapping",
		},
	}
}
