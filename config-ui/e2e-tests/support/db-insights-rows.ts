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
import { ago, insertRows, mergedAge, PR_COUNT, quoted, range, sha, type SeedContext } from './db-insights-sql';

const FIRST_REVIEWED_PR = 1;
const REVIEWED_PRS = 3;
const OPEN_PRS = 2;
const OPEN_PR_AGE_DAYS = 5;

export const repoRows = ({ repoId, token }: SeedContext): string =>
  insertRows(
    'repos',
    ['id', 'name', 'url'],
    [[quoted(repoId), quoted(`${token}-repo`), quoted(`https://example.test/${token}/repo`)]],
  );

export const accountRows = ({ author, reviewer, token }: SeedContext): string =>
  insertRows(
    'accounts',
    ['id', 'user_name', 'full_name'],
    [
      [quoted(author), quoted(`${token}-author`), `'E2E Author'`],
      [quoted(reviewer), quoted(`${token}-reviewer`), `'E2E Reviewer'`],
    ],
  );

export const commitRows = ({ author, token }: SeedContext): string =>
  insertRows(
    'commits',
    ['sha', 'additions', 'deletions', 'author_name', 'author_id', 'authored_date', 'committed_date'],
    range(PR_COUNT).map((index) => [
      quoted(sha(token, 'commit', index)),
      '40',
      '10',
      `'E2E Author'`,
      quoted(author),
      ago(mergedAge(index) + 2),
      ago(mergedAge(index) + 2),
    ]),
  );

const MERGED_PR_COLUMNS = [
  'id',
  'base_repo_id',
  'head_repo_id',
  'head_commit_sha',
  'merge_commit_sha',
  'status',
  'title',
  'author_id',
  'author_name',
  'created_date',
  'merged_date',
  'closed_date',
  'additions',
  'deletions',
  'is_draft',
];

export const mergedPullRequestRows = ({ author, repoId, token }: SeedContext): string =>
  insertRows(
    'pull_requests',
    MERGED_PR_COLUMNS,
    range(PR_COUNT).map((index) => [
      quoted(`${repoId}-pr-${index}`),
      quoted(repoId),
      quoted(repoId),
      quoted(sha(token, 'commit', index)),
      quoted(sha(token, 'merge', index)),
      `'MERGED'`,
      quoted(`e2e overview change ${index}`),
      quoted(author),
      `'E2E Author'`,
      ago(mergedAge(index) + 1),
      ago(mergedAge(index)),
      ago(mergedAge(index)),
      '40',
      '10',
      '0',
    ]),
  );

const OPEN_PR_COLUMNS = [
  'id',
  'base_repo_id',
  'head_repo_id',
  'status',
  'title',
  'author_id',
  'author_name',
  'created_date',
  'additions',
  'deletions',
  'is_draft',
];

export const openPullRequestRows = ({ author, repoId }: SeedContext): string =>
  insertRows(
    'pull_requests',
    OPEN_PR_COLUMNS,
    range(OPEN_PRS).map((index) => [
      quoted(`${repoId}-open-${index}`),
      quoted(repoId),
      quoted(repoId),
      `'OPEN'`,
      quoted(`e2e overview open change ${index}`),
      quoted(author),
      `'E2E Author'`,
      ago(OPEN_PR_AGE_DAYS + index),
      '30',
      '5',
      '0',
    ]),
  );

export const pullRequestCommitRows = ({ repoId, token }: SeedContext): string =>
  insertRows(
    'pull_request_commits',
    ['commit_sha', 'pull_request_id', 'commit_author_name', 'commit_authored_date'],
    range(PR_COUNT).map((index) => [
      quoted(sha(token, 'commit', index)),
      quoted(`${repoId}-pr-${index}`),
      `'E2E Author'`,
      ago(mergedAge(index) + 2),
    ]),
  );

export const reviewRows = ({ repoId, reviewer }: SeedContext): string =>
  insertRows(
    'pull_request_comments',
    ['id', 'pull_request_id', 'account_id', 'type', 'status', 'body', 'created_date'],
    range(REVIEWED_PRS).map((offset) => {
      const index = FIRST_REVIEWED_PR + offset;
      return [
        quoted(`${repoId}-review-${index}`),
        quoted(`${repoId}-pr-${index}`),
        quoted(reviewer),
        `'REVIEW'`,
        `'APPROVED'`,
        `'looks good'`,
        ago(mergedAge(index), 12),
      ];
    }),
  );
