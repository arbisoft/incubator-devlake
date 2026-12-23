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
	nowParam         = "now"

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

func (m Metric) ID() models.QueryID {
	if m.Kind == models.KindFact {
		return models.QueryID("fact." + string(m.Key))
	}
	return models.QueryID("metric." + string(m.Key))
}

// MetricWindow is the half-open window [From, To) a metric is computed for.
type MetricWindow struct{ From, To time.Time }

type MetricRegistry struct {
	metrics []Metric
	ids     map[models.QueryID]struct{}
}

func NewMetricRegistry(metrics ...Metric) (*MetricRegistry, errors.Error) {
	registry := &MetricRegistry{ids: make(map[models.QueryID]struct{}, len(metrics))}
	for _, metric := range metrics {
		if metric.Key == "" {
			return nil, errors.Default.New("metric key is empty")
		}
		if _, exists := registry.ids[metric.ID()]; exists {
			return nil, errors.Default.New(fmt.Sprintf("metric %s: registered twice", metric.ID()))
		}
		if reason := validateMetric(metric); reason != "" {
			return nil, errors.Default.New(fmt.Sprintf("metric %s: %s", metric.ID(), reason))
		}
		registry.ids[metric.ID()] = struct{}{}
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
	if metric.Kind == models.KindFact {
		return validateFact(metric)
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
	return validateText(metric)
}

// validateFact checks what a fact must not carry: it is not scored.
func validateFact(fact Metric) string {
	switch {
	case fact.Axis != "":
		return "a fact has no axis"
	case fact.Direction != 0:
		return "a fact has no direction"
	case fact.Weight != 0:
		return "a fact has no weight"
	case fact.Anchors != [4]float64{}:
		return "a fact has no anchors"
	case len(fact.Gates) > 0:
		return "a fact has no gates"
	case fact.MinN != 0:
		return "a fact has no min n"
	case fact.WindowDays < 0:
		return "window days must not be negative"
	}
	if reason := validateExtras(fact.Extras); reason != "" {
		return reason
	}
	return validateText(fact)
}

func validateText(metric Metric) string {
	for _, field := range []struct{ name, text string }{{"formula", metric.Formula}, {"source", metric.Source}, {"label", metric.Label}} {
		if strings.TrimSpace(field.text) == "" {
			return field.name + " is empty"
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

// DefaultFacts are the unscored gate facts; keep them out of DefaultMetrics.
func DefaultFacts() []Metric {
	definitions := factDefinitions()
	facts := make([]Metric, 0, len(definitions))
	for _, fact := range definitions {
		fact.SQL = mustMetricSQL("sql/facts/" + string(fact.Key) + ".sql")
		facts = append(facts, fact)
	}
	return facts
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
	used := usedParams(metric.SQL)
	if _, ok := used[fromParam]; ok {
		args = append(args, sql.Named(fromParam, window.From.UTC()))
	}
	if _, ok := used[toParam]; ok {
		args = append(args, sql.Named(toParam, window.To.UTC()))
	}
	if !usesSettings(used) {
		return args, nil
	}
	stored, err := r.settings.Get(project)
	if err != nil {
		return nil, err
	}
	return append(args, settingArgs(r.logger, project, stored.Settings, window.To, used)...), nil
}

// usedParams returns the named parameters the SQL uses.
func usedParams(sqlText string) map[string]struct{} {
	used := make(map[string]struct{})
	for _, match := range namedParamPattern.FindAllStringSubmatch(sqlText, -1) {
		used[match[1]] = struct{}{}
	}
	return used
}

// usesSettings reports whether the SQL reads project settings.
func usesSettings(used map[string]struct{}) bool {
	_, needsOffset := used[utcOffsetParam]
	_, needsPattern := used[prodPatternParam]
	return needsOffset || needsPattern
}

// settingArgs binds @utc_offset_s and @prod_pattern when used; offsets fall back to DefaultTimezone with a warning.
func settingArgs(logger log.Logger, project string, settings ProjectSettings, at time.Time, used map[string]struct{}) []interface{} {
	args := make([]interface{}, 0, 2)
	if _, ok := used[utcOffsetParam]; ok {
		args = append(args, sql.Named(utcOffsetParam, utcOffset(logger, project, settings.Timezone, at)))
	}
	if _, ok := used[prodPatternParam]; ok {
		args = append(args, sql.Named(prodPatternParam, ProductionPattern(settings.ProductionEnvironments)))
	}
	return args
}

func utcOffset(logger log.Logger, project, zone string, at time.Time) int {
	offset, err := UTCOffsetSeconds(zone, at)
	if err == nil {
		return offset
	}
	logger.Warn(err, "insights project=%s has an unusable timezone %q; using %s", project, zone, DefaultTimezone)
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
			Formula: "Every failed production run that was not cancelled counts as a failure, and a failed or successful re-run of the same commit and environment within an hour of the previous one is merged into the first. A revert or hotfix pull request also marks the latest production deployment of the same repository in the 7 days before it as a failure, divided by all production runs; projects with linked incidents count the successes that have one instead.",
			Source:  "cicd_deployment_commits, pull_requests, project_incident_deployment_relationships, project_mapping",
		},
		{
			Key: models.MetricRecoveryHP50, Axis: models.AxisStability, Label: "Time to recover", Unit: "hours",
			Direction: -1, Anchors: [4]float64{1, 24, 168, 720}, Weight: 1.0, WindowDays: 90, MinN: 3, Kind: models.KindWindow,
			Formula: "The median hours from a failed production deployment, counting repeat failures of one commit within an hour once, to the next successful one, or from a linked incident's creation to its resolution.",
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
			Formula: "Production bugs created within 14 days of a production deployment, per 100 pull requests merged in the window. Empty when the project has no production deployments in the window or the 14 days before it, or no boards with issues created before the window end.",
			Source:  "issues, issue_labels, board_issues, cicd_deployment_commits, pull_requests, project_mapping",
		},
		{
			Key: models.MetricReworkRate, Axis: models.AxisQuality, Label: "Rework rate", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.05, 0.12, 0.25, 0.40}, Weight: 1.0, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Formula: "The share of human commits on reviewed pull requests that were authored after the first human review. Commits by bots are left out.",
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
			Formula: "The 75th percentile minutes pipeline runs waited in the queue; runs with a 0-second queue count as not reporting, and the value is empty unless at least half of the runs report a queue time.",
			Source:  "cicd_pipelines, project_mapping",
		},
		{
			Key: models.MetricCiRerunRate, Axis: models.AxisCIHealth, Label: "CI rerun rate", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.02, 0.07, 0.15, 0.30}, Weight: 0.75, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Formula: "The share of scope, pipeline name and commit groups finished in the window that ran more than once; pipelines named by their own id are left out.",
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
			Formula: "The share of pull requests merged in the window whose last commit had a successful pipeline run finished before the merge. It is empty when the project has no CI runs in the window, and a pull request without a recorded head commit uses its latest commit.",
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
			Formula: "The share of commits authored in the window, by people rather than bots, that are in no pull request, even rebased, and are not a pull request merge or squash commit.",
			Source:  "commits, repo_commits, pull_requests, pull_request_commits, _tool_gitlab_merge_requests, project_mapping",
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
			Formula: "The assigned issues in progress at the end of the window divided by the people assigned to them.",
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
			Formula: "The mean review rounds of pull requests merged in the window that got a review comment from someone other than the author: one plus each review comment followed by a new commit before the next comment or the merge.",
			Source:  "pull_requests, pull_request_comments, pull_request_commits, accounts, project_mapping",
		},
		{
			Key: models.MetricGuardrailCoverage, Axis: models.AxisCIHealth, Label: "Guardrail coverage", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{1.0, 0.75, 0.50, 0.25}, Weight: 0.75, MinN: 1, Kind: models.KindRebuilt,
			Gates:   []models.Gate{models.GateAWSOnly},
			Formula: "The share of the project's AWS pipelines that deploy, by a Deploy action or a production deployment recorded on them, and have both a test action and an approval action. It reads the current pipeline definitions and does not check the order of the actions.",
			Source:  "_tool_aws_pipeline_actions, cicd_deployment_commits, project_mapping",
		},
		{
			Key: models.MetricSprintCompletionPct, Axis: models.AxisPredictability, Label: "Sprint completion", Unit: "percent",
			Direction: 1, Anchors: [4]float64{95, 85, 70, 50}, Weight: 1.0, WindowDays: 90, MinN: 3, Kind: models.KindWindow,
			Gates:   []models.Gate{models.GateScrumOnly},
			Formula: "Of the issues in each sprint when it started, rebuilt from the sprint changes, the share resolved by the sprint's end, summed over the sprints that ended in the window.",
			Source:  "sprints, board_sprints, sprint_issues, issue_changelogs, issues, project_mapping",
		},
		{
			Key: models.MetricThroughputStability, Axis: models.AxisPredictability, Label: "Throughput stability", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{0.85, 0.70, 0.50, 0.30}, Weight: 1.0, WindowDays: 56, MinN: 6, Kind: models.KindWindow,
			Formula: "One minus the spread of issues resolved per week over the last eight weeks, as a share of their mean; weeks with none count as zero.",
			Source:  "issues, board_issues, project_mapping",
		},
		{
			Key: models.MetricVelocityStability, Axis: models.AxisPredictability, Label: "Velocity stability", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{0.85, 0.70, 0.50, 0.30}, Weight: 0.5, WindowDays: 90, MinN: 3, Kind: models.KindWindow,
			Gates:   []models.Gate{models.GateScrumOnly},
			Formula: "One minus the spread of issues completed per sprint as a share of their mean, over the sprints that ended in the window.",
			Source:  "sprints, board_sprints, sprint_issues, issues, project_mapping",
		},
		{
			Key: models.MetricScopeChurn, Axis: models.AxisPredictability, Label: "Scope churn", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.05, 0.15, 0.30, 0.50}, Weight: 0.75, WindowDays: 90, MinN: 3, Kind: models.KindWindow,
			Gates:   []models.Gate{models.GateScrumOnly},
			Formula: "The issues added to or removed from a sprint after it started, divided by the issues it started with, over the sprints that ended in the window.",
			Source:  "sprints, board_sprints, sprint_issues, issues, issue_changelogs, project_mapping",
		},
		{
			Key: models.MetricSleAttainment, Axis: models.AxisPredictability, Label: "Service level attainment", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{0.85, 0.75, 0.60, 0.40}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The share of issues resolved in the window whose lead time is within the 85th percentile of at least 20 issues resolved in the 180 days before it.",
			Source:  "issues, board_issues, project_mapping",
		},
		{
			Key: models.MetricDueDateHitRate, Axis: models.AxisPredictability, Label: "Due date hit rate", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{0.90, 0.80, 0.65, 0.45}, Weight: 0.75, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The share of issues with a due date, resolved in the window, that were resolved no later than one day after the due date.",
			Source:  "issues, board_issues, project_mapping",
		},
		{
			Key: models.MetricCycleTimeSpread, Axis: models.AxisPredictability, Label: "Cycle time spread", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{2.0, 3.0, 5.0, 8.0}, Weight: 1.0, WindowDays: 90, MinN: 20, Kind: models.KindWindow,
			Formula: "The 85th percentile lead time of the issues resolved in the window divided by their median.",
			Source:  "issues, board_issues, project_mapping",
		},
		{
			Key: models.MetricKnowledgeConcentration, Axis: models.AxisSustainability, Label: "Knowledge concentration", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.15, 0.30, 0.50, 0.70}, Weight: 1.0, WindowDays: 180, MinN: 3, Kind: models.KindWindow,
			Gates:   []models.Gate{models.GateTeamSize},
			Formula: "The share of repositories with commits in the window where one author, not a bot, made more than half of them.",
			Source:  "commits, repo_commits, project_mapping",
		},
		{
			Key: models.MetricAfterhoursShare, Axis: models.AxisSustainability, Label: "After-hours commits", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.05, 0.12, 0.25, 0.40}, Weight: 1.0, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Formula: "The share of commits in the window made outside 9:00 to 17:59 on a weekday, in the project's time zone.",
			Source:  "commits, repo_commits, project_mapping",
		},
		{
			Key: models.MetricCommitSpreadShare, Axis: models.AxisSustainability, Label: "Commit spread", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{0.35, 0.25, 0.15, 0.08}, Weight: 1.0, WindowDays: 90, MinN: 20, Kind: models.KindWindow,
			Gates:   []models.Gate{models.GateTeamSize},
			Formula: "The fewest authors who made half of the commits in the window, divided by all active authors; bots are left out.",
			Source:  "commits, repo_commits, project_mapping",
		},
		{
			Key: models.MetricReviewSpreadShare, Axis: models.AxisSustainability, Label: "Review spread", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{0.35, 0.25, 0.15, 0.08}, Weight: 0.75, WindowDays: 90, MinN: 20, Kind: models.KindWindow,
			Gates:   []models.Gate{models.GateTeamSize},
			Formula: "The fewest reviewers who made half of the reviews in the window, divided by all active reviewers; bots are left out.",
			Source:  "pull_request_comments, pull_requests, accounts, project_mapping",
		},
		{
			Key: models.MetricAiPrShare, Axis: models.AxisAILeverage, Label: "AI pull request share", Unit: "ratio",
			Anchors: [4]float64{}, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The share of pull requests merged in the window that contain a commit reported by an AI coding session.",
			Source:  "pull_requests, pull_request_commits, ai_commits, project_mapping",
		},
		{
			Key: models.MetricAiAdoptionPct, Axis: models.AxisAILeverage, Label: "AI adoption", Unit: "percent",
			Anchors: [4]float64{}, WindowDays: 28, MinN: 5, Kind: models.KindWindow,
			Formula: "The share of people who authored commits on pull requests merged in the window, bots left out, who also had an AI prompt in the window.",
			Source:  "pull_requests, pull_request_commits, ai_prompts, project_mapping",
		},
		{
			Key: models.MetricAiEditAcceptRate, Axis: models.AxisAILeverage, Label: "AI edit acceptance", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{0.85, 0.70, 0.55, 0.40}, Weight: 1.0, WindowDays: 28, MinN: 50, Kind: models.KindWindow,
			Formula: "The edits, writes and multi-edits people accepted divided by those they accepted or rejected, over the project's AI prompts in the window.",
			Source:  "ai_prompts, ai_prompt_tools, repos, project_mapping",
		},
		{
			Key: models.MetricAiCostPerMergedPr, Axis: models.AxisAILeverage, Label: "AI cost per merged pull request", Unit: "USD",
			Direction: -1, Anchors: [4]float64{5, 15, 40, 100}, Weight: 0.75, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The estimated cost of the project's AI prompts in the window divided by the pull requests merged in it.",
			Source:  "ai_prompts, pull_requests, repos, project_mapping",
		},
		{
			Key: models.MetricAiCacheHitRatio, Axis: models.AxisAILeverage, Label: "AI cache hit ratio", Unit: "ratio",
			Direction: 1, Anchors: [4]float64{0.97, 0.93, 0.85, 0.70}, Weight: 0.5, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Formula: "The cached tokens read divided by all input, cached and cache-creation tokens of the project's AI prompts in the window; the sample is the sessions.",
			Source:  "ai_prompts, repos, project_mapping",
		},
		{
			Key: models.MetricAiUnmappedRepoShare, Axis: models.AxisAILeverage, Label: "AI prompts outside known repositories", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.05, 0.15, 0.30, 0.50}, Weight: 0.75, WindowDays: 28, MinN: 20, Kind: models.KindWindow,
			Gates:   []models.Gate{models.GateNeedsRepoURL},
			Formula: "The share of the project's AI prompts with a repository URL in the window whose repository is not one of the project's repositories.",
			Source:  "ai_prompts, repos, project_mapping",
		},
		{
			Key: models.MetricMcpErrorRate, Axis: models.AxisAILeverage, Label: "MCP error rate", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.01, 0.03, 0.08, 0.20}, Weight: 0.5, WindowDays: 28, MinN: 50, Kind: models.KindWindow,
			Formula: "The failed calls divided by all calls to MCP servers, over the project's AI prompts in the window.",
			Source:  "ai_prompts, ai_prompt_tools, repos, project_mapping",
		},
		{
			Key: models.MetricAiLeadTimeRatio, Axis: models.AxisAILeverage, Label: "AI lead time ratio", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.80, 1.00, 1.20, 1.50}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The median hours from first commit to merge of AI pull requests divided by the same for the other pull requests merged in the window.",
			Source:  "pull_requests, pull_request_commits, ai_commits, project_pr_metrics, project_mapping",
		},
		{
			Key: models.MetricAiDefectRatio, Axis: models.AxisAILeverage, Label: "AI defect ratio", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{0.80, 1.00, 1.25, 1.60}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "How often AI pull requests merged in the window shipped in a failed production deployment or were later reverted, where a revert or hotfix pull request marks the latest production deployment of the same repository in the 7 days before it, divided by the same rate for the other pull requests.",
			Source:  "pull_requests, pull_request_commits, ai_commits, project_pr_metrics, cicd_deployment_commits, project_mapping",
		},
		{
			Key: models.MetricAiQualityDelta, Axis: models.AxisAILeverage, Label: "AI rework ratio", Unit: "ratio",
			Direction: -1, Anchors: [4]float64{1.0, 1.25, 1.6, 2.2}, Weight: 1.0, WindowDays: 28, MinN: 10, Kind: models.KindWindow,
			Formula: "The rework rate of AI pull requests divided by the rework rate of the other pull requests merged in the window.",
			Source:  "pull_requests, pull_request_commits, pull_request_comments, ai_commits, accounts, project_mapping",
		},
	}
}

func factDefinitions() []Metric {
	return []Metric{
		{
			Key: models.FactContributors, Label: "Contributors", Unit: "people", WindowDays: 90, Kind: models.KindFact,
			Formula: "The distinct commit authors in the project's repositories in the window, bots left out.",
			Source:  "commits, repo_commits, project_mapping",
		},
		{
			Key: models.FactSprintsPresent, Label: "Sprints present", Unit: "sprints", WindowDays: 90, Kind: models.KindFact,
			Formula: "The sprints on the project's boards that started in the window.",
			Source:  "sprints, board_sprints, project_mapping",
		},
		{
			Key: models.FactPrsPerDeploy, Label: "Pull requests per deployment", Unit: "ratio", WindowDays: 28, Kind: models.KindFact,
			Formula: "The pull requests merged in the window divided by the successful production deployments in it.",
			Source:  "pull_requests, cicd_deployment_commits, project_mapping",
		},
		{
			Key: models.FactActivity, Label: "Activity", Unit: "events", WindowDays: 28, Kind: models.KindFact,
			// runs at every window end, and its commit count can take over 10 s on a cold cache
			Timeout: 30 * time.Second,
			Extras:  []string{"commits", "prs", "ci", "deploys", "issues", "prompts"},
			Formula: "The commits, pull requests created, pipeline runs, production deployments, issues updated and AI prompts in the window, and their sum.",
			Source:  "commits, pull_requests, cicd_pipelines, cicd_deployment_commits, issues, ai_prompts, project_mapping",
		},
		{
			Key: models.FactCiOnAws, Label: "CI on AWS", Unit: "flag", Kind: models.KindFact,
			Formula: "One when any of the project's CI scopes is an AWS pipeline, otherwise zero.",
			Source:  "project_mapping",
		},
		{
			Key: models.FactPromptsWithRepoURL, Label: "Prompts with a repository URL", Unit: "ratio", WindowDays: 28, Kind: models.KindFact,
			Formula: "The share of the project's AI prompts in the window that report a repository URL.",
			Source:  "ai_prompts, repos, project_mapping",
		},
	}
}
