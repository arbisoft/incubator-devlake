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

export const TRUST_COPY = {
  pill: {
    loading: 'Data Trust',
    unavailable: 'Data Trust: unavailable',
    allOk: (passing: number, total: number) => `Data Trust: ${passing}/${total} OK`,
    checks: (passing: number, total: number) => `Data Trust: ${passing}/${total} checks`,
  },
  eyebrow: (project: string) => `Data Trust · ${project}`,
  title: 'Data Trust and suppressed metrics',
  tabs: { liveness: 'Liveness and integrations', suppressed: 'Suppressed metrics' },
  footer: 'Liveness and integrations always end today, whatever the end date.',
  footerComputed: (days: number, relative: string) =>
    `Liveness and integrations cover the last ${days} days, whatever the end date. Computed ${relative}.`,
  failed: { title: "Couldn't load Data Trust", busy: 'The database is busy. Try again in a moment.', retry: 'Retry' },
  partTimedOut: 'This part timed out.',
  partError: "This part couldn't be computed.",
  copyError: 'Copy error message',
  volumes: {
    commits: 'Commits',
    prs: 'PRs opened',
    ci: 'CI runs',
    deploys: 'Deployments',
    issues: 'Tickets',
    prompts: 'AI prompts',
  },
  volumesLabel: 'Activity volumes',
  integrationHeading: 'Integration health',
  checksLabel: 'Integration checks',
  noChecks: 'No integration checks',
  checkColumns: { check: 'Check', detail: 'Detail', status: 'Status' },
  checkLabel: {
    git_commits_freshness: 'Git commits freshness',
    pull_requests_freshness: 'Pull requests freshness',
    issue_changelogs_present: 'Issue status history',
    pr_deployment_link: 'PR to deployment link',
    claude_identity_join: 'Claude Code identity join',
    ci_queue_time: 'CI queue time populated',
    otel_repo_attribution: 'AI prompts linked to a repo',
    claude_events_landed: 'Claude Code events landed',
    repo_scope_coverage: 'Repo scope coverage',
    sonar_freshness: 'Sonar analysis freshness',
    production_deployments: 'Production deployments',
    ci_on_pr_commits: 'CI on PR commits',
    review_data: 'Review data',
  },
  detail: {
    none: 'none found',
    age: { days: (days: string) => `${days}d`, hours: (hours: string) => `${hours}h` },
    lastCommit: (age: string) => `Last commit ${age} ago`,
    lastPr: (age: string) => `Last PR ${age} ago`,
    lastAnalysis: (age: string) => `Last analysis ${age} ago`,
    lastEvent: (age: string, sample: string) => `Last event ${age} ago · ${sample} events`,
    changelogs: (pct: string, sample: string) => `${pct} of ${sample} issues from the last 90 days have status history`,
    prLink: (pct: string, sample: string) => `${pct} of ${sample} PRs linked`,
    identity: (pct: string, sample: string) => `${pct} of ${sample} matched`,
    queueTime: (pct: string, sample: string) => `${pct} of ${sample} runs report queue time`,
    queueExpected: 'No AWS CI connected, so none expected',
    otelRepo: (pct: string, sample: string) => `${pct} of ${sample} prompts carry a repo`,
    repoScope: (active: string, sample: string) => `${active} of ${sample} mapped repos active`,
    prodDeploys: (count: string) => `${count} in the last 28 days`,
    ciOnPrs: (pct: string, sample: string) => `${pct} of ${sample} merged PRs have a CI run`,
    reviewData: (pct: string, sample: string) => `${pct} of ${sample} merged PRs have review comments`,
  },
  status: {
    ok: 'OK',
    partial: 'Partial',
    stale: 'Stale',
    missing: 'Missing',
    dead: 'Dead',
    notExpected: 'Not expected',
  },
  attribution: {
    heading: 'AI attribution basis',
    byRepo: 'Matched by repo URL',
    byRepoDetail: (matched: string, attributed: string) => `${matched} of ${attributed} attributed prompts`,
    byConnection: 'Matched by connection',
    byConnectionDetail: 'Connections mapped to this project only',
    org: 'Organisation attributed share',
    orgDetail: (attributed: string, prompts: string) => `${attributed} of ${prompts} prompts`,
  },
  protection: {
    heading: 'Branch protection (inferred)',
    directPushes: 'Direct pushes',
    withoutApproval: 'Merged without approval',
    withoutApprovalDetail: (share: string, merged: string) => `${share} of ${merged} merged PRs`,
    approvers: 'Mean approvers per PR',
  },
  suppressed: {
    intro: (n: number, total: number) =>
      `${n} of ${total} metrics aren't scoring. Fix Insufficient and No data first: they reduce axis coverage.`,
    waiting: (k: number) => `Waiting for ${k} axes`,
    failed: (n: number) =>
      n === 1
        ? "1 axis couldn't load, so its metrics aren't listed."
        : `${n} axes couldn't load, so their metrics aren't listed.`,
    none: 'Every metric is scoring.',
    tableLabel: 'Suppressed metrics',
    columns: { metric: 'Metric', axis: 'Axis', state: 'State', reason: 'Reason' },
    state: { timed_out: 'Timed out', error: 'Error', insufficient: 'Insufficient', no_data: 'No data', na: 'N/A' },
    timedOutReason: 'Hit its time limit',
    failedReason: 'Failed',
  },
} as const;
