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
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"gorm.io/gorm"
)

const (
	fromParam = "from"
	toParam   = "to"
)

type Metric struct {
	Key     models.MetricKey
	SQL     string
	Stored  bool          // written once a day by the pipeline step
	Timeout time.Duration // 0 = defaultTimeout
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
		if metric.Timeout < 0 {
			return nil, errors.Default.New(fmt.Sprintf("metric %s: timeout must not be negative", metric.ID()))
		}
		if metric.Timeout > 0 && metric.Timeout < time.Second {
			return nil, errors.Default.New(fmt.Sprintf("metric %s: timeout must be 0 (default) or at least 1s", metric.ID()))
		}
		if reason := validateSQL(metric.SQL, nil, []string{fromParam, toParam}); reason != "" {
			return nil, errors.Default.New(fmt.Sprintf("metric %s: %s", metric.ID(), reason))
		}
		registry.keys[metric.Key] = struct{}{}
		registry.metrics = append(registry.metrics, metric)
	}
	return registry, nil
}

func (r *MetricRegistry) Stored() []Metric {
	stored := make([]Metric, 0, len(r.metrics))
	for _, metric := range r.metrics {
		if metric.Stored {
			stored = append(stored, metric)
		}
	}
	return stored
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
		metrics = append(metrics, Metric{Key: key, SQL: mustSQL("sql/metrics/" + string(key) + ".sql"), Stored: true})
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
		for cursor.Next() {
			var row models.MetricRow
			if err := tx.ScanRows(cursor, &row); err != nil {
				return err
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
	return models.MetricRow{}, errors.Default.New("metric query must return one row")
}
