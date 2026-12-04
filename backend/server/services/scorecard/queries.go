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
	"time"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
)

// Each query returns one row per project: project_name and last_seen, the newest data date of the category.
// They are scoped through project_mapping, and group by project, so all projects are read in one query.
// The AI query reads JSON from _raw_data_params, like compliance_scorecard.sql, so the queries target MySQL.
const (
	sonarSeenSQL = `
SELECT pm.project_name AS project_name, MAX(cp.last_analysis_date) AS last_seen
FROM project_mapping pm
JOIN cq_projects cp ON cp.id = pm.row_id
WHERE pm.table = 'cq_projects'
GROUP BY pm.project_name`

	pmSeenSQL = `
SELECT pm.project_name AS project_name, MAX(COALESCE(i.updated_date, i.created_date)) AS last_seen
FROM project_mapping pm
JOIN board_issues bi ON bi.board_id = pm.row_id
JOIN issues i ON i.id = bi.issue_id
WHERE pm.table = 'boards'
GROUP BY pm.project_name`

	vcsSeenSQL = `
SELECT seen.project_name AS project_name, MAX(seen.seen_at) AS last_seen
FROM (
    SELECT pm.project_name AS project_name, pr.created_date AS seen_at
    FROM project_mapping pm
    JOIN pull_requests pr ON pr.base_repo_id = pm.row_id
    WHERE pm.table = 'repos'
    UNION ALL
    SELECT pm.project_name AS project_name, c.committed_date AS seen_at
    FROM project_mapping pm
    JOIN repo_commits rc ON rc.repo_id = pm.row_id
    JOIN commits c ON c.sha = rc.commit_sha
    WHERE pm.table = 'repos'
) seen
GROUP BY seen.project_name`

	// The two joins are the ones in compliance_scorecard.sql's ai_sources: Claude OTel through its connection's
	// projects, and every other provider through the blueprint scope named in the row's _raw_data_params.
	aiSeenSQL = `
WITH ai_rows AS (
    SELECT provider, source_type, source_connection_id, MAX(date) AS seen_at,
        CASE WHEN JSON_VALID(_raw_data_params) THEN COALESCE(
            JSON_UNQUOTE(JSON_EXTRACT(_raw_data_params, '$.connectionId')),
            JSON_UNQUOTE(JSON_EXTRACT(_raw_data_params, '$.ConnectionId'))) END AS conn_id,
        CASE WHEN JSON_VALID(_raw_data_params) THEN COALESCE(
            JSON_UNQUOTE(JSON_EXTRACT(_raw_data_params, '$.scopeId')),
            JSON_UNQUOTE(JSON_EXTRACT(_raw_data_params, '$.ScopeId'))) END AS scope_id
    FROM ai_activities
    GROUP BY provider, source_type, source_connection_id, _raw_data_params
)
SELECT seen.project_name AS project_name, MAX(seen.seen_at) AS last_seen
FROM (
    SELECT cp.project_name AS project_name, s.seen_at AS seen_at
    FROM ai_rows s
    JOIN _tool_claude_code_otel_connection_projects cp ON cp.connection_id = s.source_connection_id
    WHERE s.source_type = 'otel'
    UNION ALL
    SELECT b.project_name AS project_name, s.seen_at AS seen_at
    FROM ai_rows s
    JOIN _devlake_blueprint_scopes bs
      ON bs.plugin_name = s.provider
     AND bs.connection_id = s.conn_id
     AND bs.scope_id = s.scope_id
    JOIN _devlake_blueprints b ON b.id = bs.blueprint_id
    WHERE COALESCE(s.source_type, '') <> 'otel'
) seen
GROUP BY seen.project_name`

	devopsSeenSQL = `
SELECT seen.project_name AS project_name, MAX(seen.seen_at) AS last_seen
FROM (
    SELECT pm.project_name AS project_name, p.finished_date AS seen_at
    FROM project_mapping pm
    JOIN cicd_pipelines p ON p.cicd_scope_id = pm.row_id
    WHERE pm.table = 'cicd_scopes'
    UNION ALL
    SELECT pm.project_name AS project_name, d.finished_date AS seen_at
    FROM project_mapping pm
    JOIN cicd_deployments d ON d.cicd_scope_id = pm.row_id
    WHERE pm.table = 'cicd_scopes'
) seen
GROUP BY seen.project_name`
)

// categoryQueries pairs each category with its query, in display order.
var categoryQueries = []struct {
	category Category
	sql      string
}{
	{CategorySonar, sonarSeenSQL},
	{CategoryPM, pmSeenSQL},
	{CategoryVCS, vcsSeenSQL},
	{CategoryAI, aiSeenSQL},
	{CategoryDevOps, devopsSeenSQL},
}

type seenRow struct {
	ProjectName string
	LastSeen    *time.Time
}

// allReader is the one DAL method the readers need. dal.Dal satisfies it.
type allReader interface {
	All(dst interface{}, clauses ...dal.Clause) errors.Error
}

var _ allReader = (dal.Dal)(nil)

// SeenReader reads the newest data date of every category for every project.
type SeenReader struct {
	db allReader
}

// NewSeenReader returns a reader over db, which must not be nil.
func NewSeenReader(db allReader) (*SeenReader, errors.Error) {
	if db == nil {
		return nil, errors.Default.New("scorecard seen reader: nil dependency")
	}
	return &SeenReader{db: db}, nil
}

// LastSeen runs the five category queries once and returns each project's LastSeen. A project with no data in
// a category has no entry for it. Projects with no data at all are absent from the result.
func (r *SeenReader) LastSeen() (map[string]LastSeen, errors.Error) {
	result := make(map[string]LastSeen)
	for _, q := range categoryQueries {
		var rows []seenRow
		// The newlines keep a trailing -- comment in the SQL from swallowing the closing parenthesis.
		err := r.db.All(&rows,
			dal.Select("q.project_name, q.last_seen"),
			dal.From("(\n"+q.sql+"\n) q"),
		)
		if err != nil {
			return nil, errors.Default.Wrap(err, "read the newest "+string(q.category)+" data date of every project")
		}
		for _, row := range rows {
			if row.LastSeen == nil {
				continue
			}
			if result[row.ProjectName] == nil {
				result[row.ProjectName] = LastSeen{}
			}
			result[row.ProjectName][q.category] = *row.LastSeen
		}
	}
	return result, nil
}
