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

import { CADENCE, DEFECT_MODE, DORA_METRIC, MODEL_FAMILY, TOKEN_MODE } from './dora-constants';

export const DORA_COPY = {
  card: {
    title: 'DORA vs AI token usage and escaped defects',
    waiting: 'Loads after the health scores.',
    metricLabel: 'DORA metric',
    tokenLabel: 'Token bars',
    cadenceLabel: 'Cadence',
    defectLabel: 'Escaped defect lines',
    metrics: {
      [DORA_METRIC.LEAD_TIME]: 'Lead time for changes (hours)',
      [DORA_METRIC.CHANGE_FAILURE]: 'Change failure rate (%)',
      [DORA_METRIC.DEPLOY_FREQ]: 'Deployment frequency (deploys/week)',
      [DORA_METRIC.RECOVERY]: 'Time to recover (hours)',
    },
    shortMetrics: {
      [DORA_METRIC.LEAD_TIME]: 'Lead time (h)',
      [DORA_METRIC.CHANGE_FAILURE]: 'Change failure (%)',
      [DORA_METRIC.DEPLOY_FREQ]: 'Deploys / week',
      [DORA_METRIC.RECOVERY]: 'Recovery (h)',
    },
    shortDefects: {
      [DEFECT_MODE.BOTH]: 'Defects: prod + staging',
      [DEFECT_MODE.PROD]: 'Defects: prod only',
      [DEFECT_MODE.OFF]: 'Defects: off',
    },
    legendDefects: { production: 'Defects · prod', staging: 'Defects · staging' },
    tokens: { [TOKEN_MODE.BY_MODEL]: 'By model', [TOKEN_MODE.TOTAL]: 'Total' },
    cadences: { [CADENCE.WEEKS_4]: '4 weeks', [CADENCE.WEEKS_8]: '8 weeks', [CADENCE.MONTHS_4]: '4 months' },
    defects: {
      [DEFECT_MODE.BOTH]: 'Defects: production and staging',
      [DEFECT_MODE.PROD]: 'Defects: production only',
      [DEFECT_MODE.OFF]: 'Defects: off',
    },
    families: {
      [MODEL_FAMILY.OPUS]: 'Opus',
      [MODEL_FAMILY.SONNET]: 'Sonnet',
      [MODEL_FAMILY.HAIKU]: 'Haiku',
      [MODEL_FAMILY.MIXED]: 'Mixed',
      [MODEL_FAMILY.OTHER]: 'Other',
    },
    tokensAxis: 'AI tokens',
    tokensTotal: 'AI tokens (total)',
    defectsAxis: 'Escaped defects per 100 PRs',
    production: 'production',
    staging: 'staging',
    dormantChip: 'Dormant',
    dormantTitle: 'No activity in this window',
    dormantText: 'No commits, PRs, deployments or AI usage were found, so the chart is hidden.',
    suppressed: 'Suppressed',
    empty: 'No deployments or AI usage in this range',
    failedDora: "DORA and defect data couldn't load.",
    failedTokens: "AI token usage couldn't load.",
    failedChart: "Couldn't load the chart",
    busy: 'The database is busy. Try again in a moment.',
    retry: 'Retry',
    caption: "Click a model in the legend to hide it. Click a column for that period's PRs and model mix.",
    chartLabel: 'DORA metric, AI tokens and escaped defects by period',
    keyboardLabel: 'Open a period',
    viewAsTable: 'View as table',
    viewAsChart: 'View as chart',
    tableLabel: 'DORA, AI tokens and escaped defects by period',
    emptyTable: 'No periods to show',
    partialTick: '*',
    partial: (end: string) => `Partial: up to ${end}`,
    clickHint: 'Click a column for details',
    escaped: (kind: string) => `Escaped per 100 PRs · ${kind}`,
    prsTokens: 'PRs merged · tokens per PR',
    costLine: 'AI cost · cost per PR',
    costChange: (change: string) => `${change} vs previous`,
    openWeek: (label: string) => `Open week of ${label}`,
    openMonth: (label: string) => `Open ${label}`,
    columns: {
      period: 'Period',
      prs: 'PRs merged',
      cost: 'AI cost',
      prod: 'Defects (production)',
      staging: 'Defects (staging)',
    },
  },
  period: {
    eyebrow: (project: string) => `Period details · ${project}`,
    week: (label: string) => `Week of ${label}`,
    previous: '← Previous',
    next: 'Next →',
    source: 'Source: landing.period_prs',
    inspect: 'Inspect 4-stage lead time →',
    tiles: {
      tokens: 'AI tokens',
      prs: 'PRs merged',
      escaped: 'Escaped (production)',
      cost: 'AI cost',
      perPr: (value: string) => `${value} per PR`,
      deployments: (count: string) => `Deployments: ${count}`,
      staging: (value: string) => `Staging: ${value}`,
      costPerPr: (value: string, change: string) => (change ? `${value} per PR (${change})` : `${value} per PR`),
      escapedValue: (rate: string, count: string) => `${rate} (${count})`,
    },
    mix: {
      heading: 'AI model token mix',
      tableLabel: 'Model mix',
      empty: 'No AI usage in this period',
      columns: { model: 'Model', tokens: 'Tokens', share: 'Share', perPr: 'Tokens per PR' },
      expand: (name: string) => `Show models in ${name}`,
    },
    prs: {
      heading: (total: number) => `Pull requests merged (${total})`,
      tableLabel: 'Pull requests in this period',
      columns: { pr: 'PR', title: 'Title and model', leadTime: 'Lead time', outcome: 'Outcome' },
      detail: (repo: string, ai: boolean, model: string) => {
        const origin = ai ? `AI-assisted · ${model}` : 'Not AI-assisted';
        return `${repo} · ${origin}`;
      },
      empty: 'No pull requests merged in this period.',
      failed: "Couldn't load pull requests",
      retry: 'Retry',
      showing: (from: number, to: number, total: number) => `Showing ${from}–${to} of ${total}`,
      outcomes: {
        failed_deployment: 'Shipped in a failed deployment',
        reworked: 'Reworked',
        not_deployed: 'Not deployed yet',
        clean: 'Merged clean',
      },
    },
  },
  drawer: {
    eyebrow: (project: string) => `DORA and lead time · ${project}`,
    title: 'DORA and 4-stage lead time',
    source: 'Source: landing.dora_stages, landing.cycle_time_histogram, landing.recovery_summary',
    inspect: 'Inspect Throughput axis →',
    five: 'The five DORA metrics',
    noScore: 'no data',
    score: (score: string) => `score ${score}`,
    metrics: {
      lead_time_h_p50: 'Change lead time',
      deploy_freq_per_day: 'Deployment frequency',
      recovery_h_p50: 'Time to recover',
      change_failure_rate: 'Change failure rate',
      rollback_rate: 'Rollback rate',
    },
    timedOut: 'Timed out',
    error: 'Error',
    stages: {
      heading: '4-stage PR lead time',
      current: 'Current',
      previous: 'Previous',
      noData: 'No stage data',
      names: { coding: 'Coding', pickup: 'Pickup (wait)', review: 'Review', deploy: 'Deploy (wait)' },
      total: (hours: string) => hours,
      chartLabel: '4-stage PR lead time, current and previous window',
      key: (name: string, hours: string) => `${name} ${hours}`,
      queueTag: (share: string) => `Queue share ${share}%`,
      queueText: (share: string) => `Pickup and deploy waits are ${share}% of total cycle time.`,
      bottleneckTag: 'Queue, not speed',
      bottleneckText: (coding: string, total: string) =>
        `Coding fell ${coding}% yet total lead time rose +${total}%. Reviewers are the bottleneck.`,
      gainTag: 'Real gain',
      gainText: (coding: string, total: string) =>
        `Coding fell ${coding}% and total lead time followed, down ${total}%.`,
    },
    histogram: {
      heading: 'Cycle-time distribution (why p85 matters)',
      chartLabel: 'Cycle-time distribution of merged PRs',
      buckets: {
        lt_1h: '<1h',
        '1h_8h': '1–8h',
        '8h_24h': '8–24h',
        '1d_7d': '1–7d',
        '1w_4w': '1–4w',
        gte_4w: '≥4w',
      },
      tooltip: (prs: string, share: string) => `${prs} PRs (${share})`,
      empty: 'No merged PRs in this window',
    },
    recovery: {
      heading: 'Time to recover: mean vs median',
      mean: 'Mean',
      median: 'Median (scored)',
      worst: 'Worst',
      failed: 'Failed deployments',
    },
    blockFailed: "Couldn't load",
    retry: 'Retry',
  },
  aiVs: {
    heading: (ai: string, other: string) => `AI-assisted vs other PRs · ${ai} vs ${other} merged PRs`,
    caption: 'AI ÷ other. Lower is better on every row; 1× is parity. Correlation, not causation.',
    chartLabel: 'AI-assisted versus other pull requests, ratio by metric',
    parity: 'parity',
    axisTick: (value: number) => `${value}×`,
    ai: (value: string) => `AI-assisted: ${value}`,
    other: (value: string) => `Other PRs: ${value}`,
    ratio: (ratio: string, better: boolean) => `Ratio ${ratio} (${better ? 'AI better or equal' : 'AI worse'})`,
    suppressedChip: 'Suppressed',
    suppressedTitle: 'Comparison not shown',
    dormant: 'No activity in this window',
    belowFloor: (aiN: number, minN: number) => `Only ${aiN} AI-assisted PRs (floor ${minN})`,
    failed: "Couldn't load the comparison",
    retry: 'Retry',
    empty: 'No comparison rows',
    labels: {
      lead_time_p50_h: 'Lead time p50',
      rework: 'Rework (21-day churn)',
      failed_deploy_per_100: 'Failed deployments per 100 PRs',
      review_rounds_p50: 'Review rounds p50',
      pr_size_loc_p50: 'PR size p50 (lines)',
    },
    columns: { metric: 'Metric', ai: 'AI-assisted', other: 'Other PRs', ratio: 'Ratio' },
    tableLabel: 'AI-assisted versus other pull requests',
  },
} as const;
