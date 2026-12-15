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
import {
  ago,
  deploymentAge,
  deploymentOf,
  DEPLOYED_PRS,
  DEPLOYMENT_COUNT,
  insertRows,
  mergedAge,
  quoted,
  range,
  sha,
  type SeedContext,
} from './db-insights-sql';

const DEPLOYMENT_COLUMNS = [
  'id',
  'cicd_scope_id',
  'name',
  'result',
  'status',
  'environment',
  'created_date',
  'started_date',
  'finished_date',
];

export const scopeRows = ({ scopeId, token }: SeedContext): string =>
  insertRows('cicd_scopes', ['id', 'name'], [[quoted(scopeId), quoted(`${token}-scope`)]]);

export const deploymentRows = ({ scopeId }: SeedContext): string =>
  insertRows(
    'cicd_deployments',
    DEPLOYMENT_COLUMNS,
    range(DEPLOYMENT_COUNT).map((index) => [
      quoted(`${scopeId}-deploy-${index}`),
      quoted(scopeId),
      quoted(`deploy ${index}`),
      `'SUCCESS'`,
      `'DONE'`,
      `'PRODUCTION'`,
      ago(deploymentAge(index), 1),
      ago(deploymentAge(index), 1),
      ago(deploymentAge(index)),
    ]),
  );

const DEPLOYMENT_COMMIT_COLUMNS = [
  'id',
  'cicd_scope_id',
  'cicd_deployment_id',
  'name',
  'result',
  'status',
  'environment',
  'created_date',
  'started_date',
  'finished_date',
  'commit_sha',
  'repo_id',
  'repo_url',
];

export const deploymentCommitRows = ({ repoId, scopeId, token }: SeedContext): string =>
  insertRows(
    'cicd_deployment_commits',
    DEPLOYMENT_COMMIT_COLUMNS,
    range(DEPLOYED_PRS).map((index) => {
      const deployment = deploymentOf(index);
      return [
        quoted(`${scopeId}-dc-${index}`),
        quoted(scopeId),
        quoted(`${scopeId}-deploy-${deployment}`),
        quoted(`deploy ${deployment}`),
        `'SUCCESS'`,
        `'DONE'`,
        `'PRODUCTION'`,
        ago(deploymentAge(deployment), 1),
        ago(deploymentAge(deployment), 1),
        ago(deploymentAge(deployment)),
        quoted(sha(token, 'merge', index)),
        quoted(repoId),
        quoted(`https://example.test/${token}/repo`),
      ];
    }),
  );

const PR_METRIC_COLUMNS = [
  'id',
  'project_name',
  'first_commit_sha',
  'first_commit_authored_date',
  'pr_created_date',
  'pr_merged_date',
  'deployment_commit_id',
  'pr_deployed_date',
];

export const prMetricRows = ({ project, repoId, scopeId, token }: SeedContext): string =>
  insertRows(
    'project_pr_metrics',
    PR_METRIC_COLUMNS,
    range(DEPLOYED_PRS).map((index) => [
      quoted(`${repoId}-pr-${index}`),
      quoted(project),
      quoted(sha(token, 'commit', index)),
      ago(mergedAge(index) + 2),
      ago(mergedAge(index) + 1),
      ago(mergedAge(index)),
      quoted(`${scopeId}-dc-${index}`),
      ago(deploymentAge(deploymentOf(index))),
    ]),
  );

export const projectMappingRows = ({ boardId, project, repoId, scopeId }: SeedContext): string =>
  insertRows(
    'project_mapping',
    ['project_name', '`table`', 'row_id'],
    [
      [quoted(project), `'repos'`, quoted(repoId)],
      [quoted(project), `'boards'`, quoted(boardId)],
      [quoted(project), `'cicd_scopes'`, quoted(scopeId)],
    ],
  );
