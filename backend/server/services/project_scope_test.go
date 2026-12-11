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
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/stretchr/testify/assert"
)

func TestGetProjectsRestrictedToNames(t *testing.T) {
	t.Run("a restricted query keeps only the given names", func(t *testing.T) {
		captured := useCapturingDal(t)
		_, _, err := GetProjects(&ProjectQuery{Restricted: true, OnlyNames: []string{"A", "B"}})
		assert.NoError(t, err)
		wheres := whereExprs(captured.list)
		if assert.Len(t, wheres, 1) {
			assert.Equal(t, "name IN ?", wheres[0].Expr)
			assert.Equal(t, []interface{}{[]string{"A", "B"}}, wheres[0].Params)
		}
	})

	t.Run("a restricted query with no names matches nothing", func(t *testing.T) {
		captured := useCapturingDal(t)
		_, _, err := GetProjects(&ProjectQuery{Restricted: true})
		assert.NoError(t, err)
		wheres := whereExprs(captured.list)
		if assert.Len(t, wheres, 1) {
			assert.Equal(t, "1 = 0", wheres[0].Expr)
		}
	})

	t.Run("an unrestricted query adds no name filter", func(t *testing.T) {
		captured := useCapturingDal(t)
		_, _, err := GetProjects(&ProjectQuery{OnlyNames: []string{"ignored"}})
		assert.NoError(t, err)
		assert.Empty(t, whereExprs(captured.list))
	})
}

func TestGetDbPipelinesRestrictedToProjects(t *testing.T) {
	t.Run("a restricted query keeps pipelines of the given projects' blueprints", func(t *testing.T) {
		captured := useCapturingDal(t)
		_, _, err := GetDbPipelines(&PipelineQuery{Restricted: true, OnlyProjects: []string{"A"}})
		assert.NoError(t, err)
		wheres := whereExprs(captured.list)
		if assert.Len(t, wheres, 1) {
			assert.Equal(t, "blueprint_id IN (SELECT id FROM _devlake_blueprints WHERE project_name IN ?)", wheres[0].Expr)
			assert.Equal(t, []interface{}{[]string{"A"}}, wheres[0].Params)
		}
	})

	t.Run("a restricted query with no projects matches nothing", func(t *testing.T) {
		captured := useCapturingDal(t)
		_, _, err := GetDbPipelines(&PipelineQuery{Restricted: true})
		assert.NoError(t, err)
		wheres := whereExprs(captured.list)
		if assert.Len(t, wheres, 1) {
			assert.Equal(t, "1 = 0", wheres[0].Expr)
		}
	})

	t.Run("the count query is restricted too, so paging stays honest", func(t *testing.T) {
		captured := useCapturingDal(t)
		_, _, err := GetDbPipelines(&PipelineQuery{Restricted: true, OnlyProjects: []string{"A"}})
		assert.NoError(t, err)
		assert.Len(t, whereExprs(captured.count), 1)
	})

	t.Run("an unrestricted query adds no project filter", func(t *testing.T) {
		captured := useCapturingDal(t)
		_, _, err := GetDbPipelines(&PipelineQuery{OnlyProjects: []string{"ignored"}})
		assert.NoError(t, err)
		assert.Empty(t, whereExprs(captured.list))
	})
}

// recordingRepos is a repoReader that records the clauses of each read and finds nothing.
type recordingRepos struct {
	clauses []dal.Clause
	calls   int
}

func (r *recordingRepos) All(_ interface{}, clauses ...dal.Clause) errors.Error {
	r.calls++
	r.clauses = clauses
	return nil
}

func TestGetReposOfProjects(t *testing.T) {
	t.Run("no projects return no repos without a query", func(t *testing.T) {
		db := &recordingRepos{}
		repos, count, err := GetReposOfProjects(db, nil)
		assert.NoError(t, err)
		assert.Empty(t, repos)
		assert.Zero(t, count)
		assert.Zero(t, db.calls)
	})

	t.Run("the named projects' repos are found through project_mapping", func(t *testing.T) {
		db := &recordingRepos{}
		_, _, err := GetReposOfProjects(db, []string{"A", "B"})
		assert.NoError(t, err)
		wheres := whereExprs(db.clauses)
		if assert.Len(t, wheres, 1) {
			assert.Equal(t, "id IN (SELECT pm.row_id FROM project_mapping pm WHERE pm.project_name IN ? AND pm.table = 'repos')", wheres[0].Expr)
			assert.Equal(t, []interface{}{[]string{"A", "B"}}, wheres[0].Params)
		}
	})
}
