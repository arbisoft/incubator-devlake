/*
 * Licensed to the Apache Software Foundation (ASF) under one or more
 * contributor license agreements.  See the NOTICE file distributed with
 * this work for additional information regarding copyright ownership.
 * The ASF licenses this file to You under the Apache License, Version 2.0
 * (the "License"); you may not use this file except in compliance with
 * the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */
import { APIRequestContext } from '@playwright/test';

import { createProject } from './api';
import { runSql } from './db';
import { agingIssueRows, boardIssueRows, boardRows, changelogRows, resolvedIssueRows } from './db-insights-board-rows';
import {
  deploymentCommitRows,
  deploymentRows,
  prMetricRows,
  projectMappingRows,
  scopeRows,
} from './db-insights-cicd-rows';
import {
  accountRows,
  commitRows,
  mergedPullRequestRows,
  openPullRequestRows,
  pullRequestCommitRows,
  repoRows,
  reviewRows,
} from './db-insights-rows';
import { INSIGHTS_PROJECT_PREFIX, insightsSeedOf, seedContextOf, type InsightsSeed } from './db-insights-sql';

const SEED_BUILDERS = [
  repoRows,
  accountRows,
  commitRows,
  mergedPullRequestRows,
  openPullRequestRows,
  pullRequestCommitRows,
  reviewRows,
  scopeRows,
  deploymentRows,
  deploymentCommitRows,
  boardRows,
  resolvedIssueRows,
  agingIssueRows,
  boardIssueRows,
  changelogRows,
  prMetricRows,
  projectMappingRows,
];

// Creates the project through the API and gives it one repo with ten merged PRs over eight weeks, two deployments, and a board with six resolved issues; every id embeds the token.
export async function seedInsightsProject(api: APIRequestContext, token: string): Promise<InsightsSeed> {
  const context = seedContextOf(token);
  await createProject(api, context.project);
  runSql(SEED_BUILDERS.map((build) => build(context)).join('\n'));
  return insightsSeedOf(token);
}

// Removes every row seeded for the token, whether or not the spec that created it passed.
export function deleteInsightsSeed(token: string): void {
  const like = `%${token}%`;
  runSql(`
    DELETE FROM project_mapping WHERE row_id LIKE '${like}';
    DELETE FROM project_pr_metrics WHERE id LIKE '${like}';
    DELETE FROM issue_changelogs WHERE id LIKE '${like}';
    DELETE FROM board_issues WHERE board_id LIKE '${like}';
    DELETE FROM issues WHERE id LIKE '${like}';
    DELETE FROM boards WHERE id LIKE '${like}';
    DELETE FROM cicd_deployment_commits WHERE id LIKE '${like}';
    DELETE FROM cicd_deployments WHERE id LIKE '${like}';
    DELETE FROM cicd_scopes WHERE id LIKE '${like}';
    DELETE FROM pull_request_comments WHERE id LIKE '${like}';
    DELETE FROM pull_request_commits WHERE pull_request_id LIKE '${like}';
    DELETE FROM pull_requests WHERE id LIKE '${like}';
    DELETE FROM commits WHERE author_id LIKE '${like}';
    DELETE FROM accounts WHERE id LIKE '${like}';
    DELETE FROM repos WHERE id LIKE '${like}';
    DELETE FROM user_project_mapping WHERE project_name LIKE '${like}';
    DELETE FROM _tool_insights_daily_values WHERE project_name LIKE '${like}';
    DELETE FROM _tool_insights_project_settings WHERE project_name LIKE '${like}';
  `);
}

// Rows left behind by seeded projects, for a leftovers check.
export function countInsightsLeftovers(): number {
  const like = `${INSIGHTS_PROJECT_PREFIX}%`;
  return Number(
    runSql(
      `SELECT (SELECT COUNT(*) FROM project_mapping WHERE project_name LIKE '${like}') + (SELECT COUNT(*) FROM projects WHERE name LIKE '${like}') + (SELECT COUNT(*) FROM project_pr_metrics WHERE project_name LIKE '${like}');`,
    ).trim(),
  );
}

// A local user has no email, and the project list matches a member's email against user_project_mapping, so the user gets one and a mapping.
export function mapLocalUserToProject(loginName: string, project: string): void {
  const login = loginName.replace(/'/g, "''");
  const email = `${loginName.toLowerCase()}@e2e.test`.replace(/'/g, "''");
  runSql(`
    UPDATE auth_access_users u JOIN auth_local_credentials c ON c.access_user_id = u.id SET u.email = '${email}' WHERE c.login_name = '${login}';
    INSERT INTO user_project_mapping (user_login, project_name) VALUES ('${email}', '${project.replace(/'/g, "''")}');
  `);
}
