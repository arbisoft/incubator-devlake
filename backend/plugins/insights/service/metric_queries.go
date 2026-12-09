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
	"sort"
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"gorm.io/gorm"
)

const toParam = "to"

type Metric struct {
	Key models.MetricKey
	SQL string
}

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
			return nil, errors.Default.New(fmt.Sprintf("metric %s: registered twice", metric.Key))
		}
		if reason := validateSQL(metric.SQL, nil, []string{toParam}); reason != "" {
			return nil, errors.Default.New(fmt.Sprintf("metric %s: %s", metric.Key, reason))
		}
		registry.keys[metric.Key] = struct{}{}
		registry.metrics = append(registry.metrics, metric)
	}
	return registry, nil
}

func (r *MetricRegistry) Metrics() []Metric {
	return append([]Metric(nil), r.metrics...)
}

func DefaultMetrics() []Metric {
	keys := []models.MetricKey{
		models.MetricTestCoveragePct,
		models.MetricDuplicationPct,
		models.MetricTechDebtRatio,
		models.MetricSonarBugDensity,
		models.MetricStaleBranchShare,
	}
	metrics := make([]Metric, 0, len(keys))
	for _, key := range keys {
		metrics = append(metrics, Metric{Key: key, SQL: mustSQL("sql/metrics/" + string(key) + ".sql")})
	}
	return metrics
}

type MetricReader struct {
	reader *gorm.DB
	logger log.Logger
	now    func() time.Time
}

func NewMetricReader(reader *gorm.DB, logger log.Logger, now func() time.Time) (*MetricReader, errors.Error) {
	if reader == nil {
		return nil, errors.Default.New("metric reader needs a database connection")
	}
	if logger == nil {
		return nil, errors.Default.New("metric reader needs a logger")
	}
	if now == nil {
		return nil, errors.Default.New("metric reader needs a clock")
	}
	return &MetricReader{reader: reader, logger: logger, now: now}, nil
}

// Run returns the metric's single row for one project, computed up to the exclusive end time.
func (r *MetricReader) Run(ctx context.Context, metric Metric, project string, to time.Time) (models.MetricRow, errors.Error) {
	if strings.TrimSpace(project) == "" {
		return models.MetricRow{}, errors.BadInput.New("project is required")
	}
	start := r.now()
	row, err := r.run(ctx, metric, project, window)
	r.logger.Info("insights query %s project=%s took=%dms outcome=%s", metric.ID(), project, r.now().Sub(start).Milliseconds(), runOutcome(err))
	return row, err
}

func (r *MetricReader) run(ctx context.Context, metric Metric, project string, window MetricWindow) (models.MetricRow, errors.Error) {
	args := []interface{}{sql.Named(projectsParam, []string{project})}
	for _, match := range namedParamPattern.FindAllStringSubmatch(metric.SQL, -1) {
		if match[1] == toParam {
			args = append(args, sql.Named(toParam, to.UTC()))
			break
		}
	}
	rows, truncated, err := readRows[models.MetricRow](ctx, r.reader, defaultTimeout, metric.SQL, args, 1, func(columns []string) error {
		sorted := append([]string(nil), columns...)
		sort.Strings(sorted)
		if strings.Join(sorted, ",") != "denominator,n,numerator,value" {
			return errors.Default.New(fmt.Sprintf("metric %s returns columns %s; want value, n, numerator, denominator", metric.Key, strings.Join(columns, ", ")))
		}
		return nil
	})
	if err != nil {
		return models.MetricRow{}, err
	}
	if truncated || len(rows) != 1 {
		return models.MetricRow{}, errors.Default.New(fmt.Sprintf("metric %s must return exactly one row", metric.Key))
	}
	return rows[0], nil
}
