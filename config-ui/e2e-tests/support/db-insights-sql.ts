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
import { createHash } from 'crypto';

export const INSIGHTS_PROJECT_PREFIX = 'e2e-overview-';

export interface InsightsSeed {
  project: string;
  repoId: string;
  boardId: string;
  scopeId: string;
}

export interface SeedContext extends InsightsSeed {
  token: string;
  author: string;
  reviewer: string;
}

const SHA_LENGTH = 40;
const PR_SPACING_DAYS = 5;
const FIRST_PR_AGE_DAYS = 3;

export const PR_COUNT = 10;
export const ISSUE_COUNT = 6;
export const DEPLOYED_PRS = 6;
export const DEPLOYMENT_COUNT = 2;
const DEPLOYMENT_SPACING_DAYS = 20;
const FIRST_DEPLOYMENT_AGE_DAYS = 2;

export const insightsSeedOf = (token: string): InsightsSeed => ({
  project: `${INSIGHTS_PROJECT_PREFIX}${token}`,
  repoId: `github:${token}-repo`,
  boardId: `jira:${token}-board`,
  scopeId: `jenkins:${token}-scope`,
});

export const seedContextOf = (token: string): SeedContext => ({
  ...insightsSeedOf(token),
  token,
  author: `github:${token}-author`,
  reviewer: `github:${token}-reviewer`,
});

export const sha = (token: string, kind: string, index: number): string =>
  createHash('sha1').update(`${token}:${kind}:${index}`).digest('hex').slice(0, SHA_LENGTH);

export const ago = (days: number, hours = 0): string =>
  `DATE_SUB(DATE_SUB(NOW(3), INTERVAL ${days} DAY), INTERVAL ${hours} HOUR)`;

export const range = (count: number): number[] => Array.from({ length: count }, (_, index) => index);

export const mergedAge = (index: number): number => FIRST_PR_AGE_DAYS + index * PR_SPACING_DAYS;

export const deploymentOf = (index: number): number => (index < DEPLOYED_PRS / 2 ? 0 : 1);

export const deploymentAge = (deployment: number): number =>
  FIRST_DEPLOYMENT_AGE_DAYS + deployment * DEPLOYMENT_SPACING_DAYS;

export const quoted = (value: string): string => `'${value}'`;

export const insertRows = (table: string, columns: string[], rows: string[][]): string => {
  const values = rows.map((row) => `(${row.join(', ')})`).join(', ');
  return `INSERT INTO ${table} (${columns.join(', ')}) VALUES ${values};`;
};
