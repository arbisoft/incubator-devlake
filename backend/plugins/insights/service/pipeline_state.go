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
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"gorm.io/gorm"
)

var pipelineStateSQL = mustSQL("sql/health/pipeline_state.sql")

const pipelineStateStatementLimit = 5 * time.Second

// PipelineState says whether a project's pipelines are running and how the last one ended.
type PipelineState struct {
	Running        bool
	LastFinishedAt *time.Time
	LastStatus     string
	DataFinishedAt *time.Time // the newest finish of the project or of a project sharing a scope
}

type PipelineStateReader interface {
	Get(ctx context.Context, project string) (PipelineState, errors.Error)
}

// DBPipelineState reads the pipeline state on the reader pool, without a health slot.
type DBPipelineState struct{ reader *gorm.DB }

func NewPipelineStateReader(reader *gorm.DB) *DBPipelineState {
	return &DBPipelineState{reader: reader}
}

type pipelineStateRow struct {
	Running        int64      `gorm:"column:running"`
	LastFinishedAt *time.Time `gorm:"column:last_finished_at"`
	LastStatus     *string    `gorm:"column:last_status"`
	DataFinishedAt *time.Time `gorm:"column:data_finished_at"`
}

func (r *DBPipelineState) Get(ctx context.Context, project string) (PipelineState, errors.Error) {
	var row pipelineStateRow
	limits := TxLimits{Acquire: defaultAcquireWait, Statement: pipelineStateStatementLimit}
	err := ReadOnlyTx(ctx, r.reader, limits, func(tx *gorm.DB) error {
		return tx.Raw(pipelineStateSQL, sql.Named("project", project)).Scan(&row).Error
	})
	if err != nil {
		return PipelineState{}, err
	}
	state := PipelineState{Running: row.Running > 0, LastFinishedAt: row.LastFinishedAt, DataFinishedAt: row.DataFinishedAt}
	if row.LastStatus != nil {
		state.LastStatus = *row.LastStatus
	}
	return state, nil
}
