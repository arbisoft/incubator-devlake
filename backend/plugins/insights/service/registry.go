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
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type ParamKind string

const (
	ParamTime ParamKind = "time"
	ParamEnum ParamKind = "enum"
	ParamInt  ParamKind = "int"
)

type Param struct {
	Name     string
	Kind     ParamKind
	Allowed  []string // enum values
	Min, Max int64    // int bounds, inclusive
}

func TimeParam(name string) Param { return Param{Name: name, Kind: ParamTime} }

func EnumParam(name string, allowed ...string) Param {
	return Param{Name: name, Kind: ParamEnum, Allowed: allowed}
}

func IntParam(name string, min, max int64) Param {
	return Param{Name: name, Kind: ParamInt, Min: min, Max: max}
}

const (
	projectsParam  = "projects"
	queryParam     = "query"
	defaultTimeout = 10 * time.Second
)

// paramTerminators are the characters gorm accepts after a named parameter.
const paramTerminators = " ,)\"'`\r\n;"

// serverParamNames are bound by the server, so landing SQL may use them without declaring them.
var serverParamNames = []string{nowParam, prodPatternParam, utcOffsetParam}

var namedParamPattern = regexp.MustCompile(`@([A-Za-z_][A-Za-z0-9_]*)`)

// RangeRule moves a range's start back to the start of its bucket and caps the span; an empty Bucket skips the move.
type RangeRule struct {
	From, To, Bucket string
	MaxSpan          time.Duration
}

type Spec struct {
	ID       models.QueryID
	SQL      string
	Params   []Param
	CacheTTL time.Duration // 0 = not cached
	MaxRows  int
	Timeout  time.Duration // 0 = defaultTimeout
	Range    *RangeRule
	Related  []models.MetricKey

	// PresentWindow, when above 0, binds @from and @to to the window ending at the server clock.
	PresentWindow time.Duration

	// Internal queries run only inside the plugin; the query endpoint answers them as unknown.
	Internal bool
}

type Response interface {
	ResultMeta() models.Meta
	WithMeta(meta models.Meta) Response
}

type Result[Row any] struct {
	Rows []Row       `json:"rows"`
	Meta models.Meta `json:"meta"`
}

func (r Result[Row]) ResultMeta() models.Meta { return r.Meta }

func (r Result[Row]) WithMeta(meta models.Meta) Response {
	r.Meta = meta
	return r
}

type Runner interface {
	Spec() Spec
	Empty() Response
	Columns() []string
	Run(ctx context.Context, reader *gorm.DB, sqlText string, maxRows int, args BoundArgs) (Response, errors.Error)
}

type queryRunner[Row any] struct{ spec Spec }

func DefineQuery[Row any](spec Spec) Runner { return queryRunner[Row]{spec: spec} }

func (q queryRunner[Row]) Spec() Spec { return q.spec }

func (q queryRunner[Row]) Columns() []string {
	parsed, err := schema.Parse(new(Row), &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		return []string{}
	}
	columns := make([]string, 0, len(parsed.Fields))
	for _, field := range parsed.Fields {
		if field.DBName != "" {
			columns = append(columns, field.DBName)
		}
	}
	return columns
}

func (q queryRunner[Row]) Empty() Response { return Result[Row]{Rows: []Row{}} }

// readRows scans up to limit rows inside a read-only transaction; truncated reports a further row.
func readRows[Row any](ctx context.Context, reader *gorm.DB, statement time.Duration, sqlText string, args []interface{}, limit int, checkColumns func([]string) error) (rows []Row, truncated bool, err errors.Error) {
	rows = make([]Row, 0)
	err = ReadOnlyTx(ctx, reader, TxLimits{Acquire: defaultAcquireWait, Statement: statement}, func(tx *gorm.DB) error {
		cursor, queryErr := tx.Raw(sqlText, args...).Rows()
		if queryErr != nil {
			return queryErr
		}
		defer cursor.Close()
		if checkColumns != nil {
			columns, columnsErr := cursor.Columns()
			if columnsErr != nil {
				return columnsErr
			}
			if checkErr := checkColumns(columns); checkErr != nil {
				return checkErr
			}
		}
		for cursor.Next() {
			if len(rows) == limit {
				truncated = true
				break
			}
			var row Row
			if scanErr := tx.ScanRows(cursor, &row); scanErr != nil {
				return scanErr
			}
			rows = append(rows, row)
		}
		return cursor.Err()
	})
	return rows, truncated, err
}

func (q queryRunner[Row]) Run(ctx context.Context, reader *gorm.DB, sqlText string, maxRows int, args BoundArgs) (Response, errors.Error) {
	statement := q.spec.Timeout
	if statement == 0 {
		statement = defaultTimeout
	}
	rows, truncated, err := readRows[Row](ctx, reader, statement, sqlText, args.Named(), maxRows, nil)
	if err != nil {
		return nil, err
	}
	return Result[Row]{Rows: rows, Meta: models.Meta{Truncated: truncated}}, nil
}

type Registry struct {
	runners map[models.QueryID]Runner
}

func NewRegistry(runners ...Runner) (*Registry, errors.Error) {
	registry := &Registry{runners: make(map[models.QueryID]Runner, len(runners))}
	for _, runner := range runners {
		spec := runner.Spec()
		if reason := validateSpec(spec); reason != "" {
			return nil, errors.Default.New(fmt.Sprintf("query %s: %s", spec.ID, reason))
		}
		if _, exists := registry.runners[spec.ID]; exists {
			return nil, errors.Default.New(fmt.Sprintf("query %s: registered twice", spec.ID))
		}
		registry.runners[spec.ID] = runner
	}
	return registry, nil
}

// CheckRelated rejects the first related metric that is not in known, checking queries in id order.
func (r *Registry) CheckRelated(known []models.MetricKey) errors.Error {
	have := make(map[models.MetricKey]struct{}, len(known))
	for _, key := range known {
		have[key] = struct{}{}
	}
	ids := make([]string, 0, len(r.runners))
	for id := range r.runners {
		ids = append(ids, string(id))
	}
	sort.Strings(ids)
	for _, id := range ids {
		for _, key := range r.runners[models.QueryID(id)].Spec().Related {
			if _, ok := have[key]; !ok {
				return errors.Default.New(fmt.Sprintf("query %s: unknown related metric %s", id, key))
			}
		}
	}
	return nil
}

func (r *Registry) Get(id models.QueryID) (Runner, bool) {
	runner, ok := r.runners[id]
	return runner, ok
}

func validateSpec(spec Spec) string {
	if spec.ID == "" {
		return "id is empty"
	}
	if spec.MaxRows <= 0 {
		return "max rows must be positive"
	}
	if spec.Timeout < 0 || spec.CacheTTL < 0 {
		return "timeout and cache ttl must not be negative"
	}
	if spec.Timeout > 0 && spec.Timeout < time.Second {
		return "timeout must be 0 (default) or at least 1s"
	}
	if spec.Range != nil {
		if reason := validateRange(spec.Range, spec.Params); reason != "" {
			return reason
		}
	}
	optional := serverParamNames
	if spec.PresentWindow < 0 {
		return "present window must not be negative"
	}
	if spec.PresentWindow > 0 {
		if spec.Range != nil {
			return "a present window and a range cannot be combined"
		}
		for _, param := range spec.Params {
			if param.Name == fromParam || param.Name == toParam {
				return fmt.Sprintf("parameter name %s is reserved", param.Name)
			}
		}
		optional = append(append([]string{}, serverParamNames...), fromParam, toParam)
	}
	return validateSQL(spec.SQL, spec.Params, optional)
}

func validateRange(rule *RangeRule, params []Param) string {
	byName := make(map[string]Param, len(params))
	for _, param := range params {
		byName[param.Name] = param
	}
	for _, name := range []string{rule.From, rule.To} {
		if param, ok := byName[name]; !ok || param.Kind != ParamTime {
			return fmt.Sprintf("range parameter %s must be a declared time parameter", name)
		}
	}
	if rule.Bucket != "" {
		bucket, ok := byName[rule.Bucket]
		if !ok || bucket.Kind != ParamEnum {
			return fmt.Sprintf("range bucket %s must be a declared enum parameter", rule.Bucket)
		}
		for _, value := range bucket.Allowed {
			if value != string(models.BucketWeek) && value != string(models.BucketMonth) {
				return fmt.Sprintf("range bucket %s allows %q; only week and month are supported", rule.Bucket, value)
			}
		}
	}
	if rule.MaxSpan <= 0 {
		return "range max span must be positive"
	}
	return ""
}

func validateSQL(sqlText string, params []Param, optional []string) string {
	head := strings.ToUpper(strings.TrimSpace(sqlText))
	if !strings.HasPrefix(head, "SELECT") && !strings.HasPrefix(head, "WITH") {
		return "sql must start with SELECT or WITH"
	}
	if strings.Contains(sqlText, ";") {
		return "sql must not contain a semicolon"
	}
	if strings.Contains(sqlText, "?") {
		return "sql must not contain a question mark; it would be bound as a placeholder"
	}
	if strings.Contains(sqlText, "/*+") {
		return "sql must not contain an optimizer hint"
	}
	declared, reason := declaredNames(params)
	if reason != "" {
		return reason
	}
	used := usedParams(sqlText)
	declared[projectsParam] = struct{}{}
	allowed := make(map[string]struct{}, len(optional))
	for _, name := range optional {
		allowed[name] = struct{}{}
	}
	for name := range used {
		if _, ok := declared[name]; ok {
			continue
		}
		if _, ok := allowed[name]; !ok {
			return fmt.Sprintf("sql uses undeclared parameter @%s", name)
		}
	}
	for name := range declared {
		if _, ok := used[name]; !ok {
			return fmt.Sprintf("sql never uses parameter @%s", name)
		}
	}
	for _, loc := range namedParamPattern.FindAllStringSubmatchIndex(sqlText, -1) {
		if end := loc[1]; end < len(sqlText) && !strings.ContainsRune(paramTerminators, rune(sqlText[end])) {
			return fmt.Sprintf("parameter @%s must be followed by a space, comma, closing bracket or line break", sqlText[loc[2]:loc[3]])
		}
	}
	return ""
}

func isServerParam(name string) bool {
	for _, server := range serverParamNames {
		if name == server {
			return true
		}
	}
	return false
}

func declaredNames(params []Param) (map[string]struct{}, string) {
	names := make(map[string]struct{}, len(params)+1)
	for _, param := range params {
		if param.Name == projectsParam || param.Name == queryParam || isServerParam(param.Name) {
			return nil, fmt.Sprintf("parameter name %s is reserved", param.Name)
		}
		if _, dup := names[param.Name]; dup {
			return nil, fmt.Sprintf("parameter %s is declared twice", param.Name)
		}
		names[param.Name] = struct{}{}
		if param.Kind == ParamEnum && len(param.Allowed) == 0 {
			return nil, fmt.Sprintf("enum parameter %s has no allowed values", param.Name)
		}
		if param.Kind == ParamInt && param.Min > param.Max {
			return nil, fmt.Sprintf("int parameter %s has min above max", param.Name)
		}
	}
	return names, ""
}
