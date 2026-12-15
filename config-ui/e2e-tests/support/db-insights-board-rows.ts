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
import { ago, insertRows, ISSUE_COUNT, mergedAge, quoted, range, type SeedContext } from './db-insights-sql';

const AGING_ISSUES = 2;
const AGING_ISSUE_AGE_DAYS = 40;

export const boardRows = ({ boardId, token }: SeedContext): string =>
  insertRows('boards', ['id', 'name'], [[quoted(boardId), quoted(`${token}-board`)]]);

const RESOLVED_ISSUE_COLUMNS = [
  'id',
  'issue_key',
  'title',
  'type',
  'status',
  'original_status',
  'created_date',
  'resolution_date',
  'updated_date',
  'assignee_id',
];

export const resolvedIssueRows = ({ author, boardId }: SeedContext): string =>
  insertRows(
    'issues',
    RESOLVED_ISSUE_COLUMNS,
    range(ISSUE_COUNT).map((index) => [
      quoted(`${boardId}-issue-${index}`),
      quoted(`E2E-${index}`),
      quoted(`e2e overview ticket ${index}`),
      `'TASK'`,
      `'DONE'`,
      `'Done'`,
      ago(mergedAge(index) + 6),
      ago(mergedAge(index) + 1),
      ago(mergedAge(index) + 1),
      quoted(author),
    ]),
  );

const AGING_ISSUE_COLUMNS = [
  'id',
  'issue_key',
  'title',
  'type',
  'status',
  'original_status',
  'created_date',
  'updated_date',
  'assignee_id',
  'assignee_name',
];

export const agingIssueRows = ({ author, boardId }: SeedContext): string =>
  insertRows(
    'issues',
    AGING_ISSUE_COLUMNS,
    range(AGING_ISSUES).map((index) => [
      quoted(`${boardId}-aging-${index}`),
      quoted(`E2E-A${index}`),
      quoted(`e2e overview aging ticket ${index}`),
      `'TASK'`,
      `'IN_PROGRESS'`,
      `'In Progress'`,
      ago(AGING_ISSUE_AGE_DAYS + index),
      ago(AGING_ISSUE_AGE_DAYS + index),
      quoted(author),
      `'E2E Author'`,
    ]),
  );

export const boardIssueRows = ({ boardId }: SeedContext): string =>
  insertRows(
    'board_issues',
    ['board_id', 'issue_id'],
    [
      ...range(ISSUE_COUNT).map((index) => [quoted(boardId), quoted(`${boardId}-issue-${index}`)]),
      ...range(AGING_ISSUES).map((index) => [quoted(boardId), quoted(`${boardId}-aging-${index}`)]),
    ],
  );

const CHANGELOG_COLUMNS = [
  'id',
  'issue_id',
  'field_name',
  'original_from_value',
  'original_to_value',
  'from_value',
  'to_value',
  'created_date',
];

export const changelogRows = ({ boardId }: SeedContext): string =>
  insertRows(
    'issue_changelogs',
    CHANGELOG_COLUMNS,
    range(ISSUE_COUNT).flatMap((index) => [
      [
        quoted(`${boardId}-cl-${index}-a`),
        quoted(`${boardId}-issue-${index}`),
        `'status'`,
        `'To Do'`,
        `'In Progress'`,
        `'TODO'`,
        `'IN_PROGRESS'`,
        ago(mergedAge(index) + 5),
      ],
      [
        quoted(`${boardId}-cl-${index}-b`),
        quoted(`${boardId}-issue-${index}`),
        `'status'`,
        `'In Progress'`,
        `'Done'`,
        `'IN_PROGRESS'`,
        `'DONE'`,
        ago(mergedAge(index) + 1),
      ],
    ]),
  );
