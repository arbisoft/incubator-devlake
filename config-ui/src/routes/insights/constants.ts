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

import type { ActionType, Axis, Band, GateType, Liveness } from '@/api/insights';

import { DORA_COPY } from './dora-copy';
import { DRAWER_COPY } from './drawer-copy';

export const PARAM = {
  PROJECT: 'project',
  AS_OF: 'asOf',
  OVERLAY: 'overlay',
  DORA_METRIC: 'doraMetric',
  TOKENS: 'tokens',
  CADENCE: 'cadence',
  DEFECTS: 'defects',
} as const;
export const OVERLAY_OFF = 'off';
export const LAST_PROJECT_KEY = 'insights.lastProject';
export const AS_OF_FORMAT = 'YYYY-MM-DD';
export const AS_OF_DISPLAY_FORMAT = 'D MMM YYYY';

export const AXIS_STATUS = { PENDING: 'pending', READY: 'ready', FAILED: 'failed' } as const;
export const DRAWER_KIND = { AXIS: 'axis', PERIOD: 'period', DORA: 'dora', QUEUE: 'queue', TRUST: 'trust' } as const;
export const AXIS_TAB = { METRICS: 'metrics', TREND: 'trend', QUEUE: 'queue', FORMULA: 'formula' } as const;
export const OVERLAY_VALUE = { ON: 'on', OFF: 'off' } as const;
export const VERDICT_KIND = {
  DORMANT: 'dormant',
  UNKNOWN: 'unknown',
  DIVERGING: 'diverging',
  HEALTHY: 'healthy',
  STEADY: 'steady',
} as const;
export const VERDICT_TARGET = { AXIS: 'axis', TRUST: 'trust' } as const;
export const TREND_SERIES_AXIS = 'axis';

export const METRIC_KEY = {
  AI_PR_SHARE: 'ai_pr_share',
  AI_ADOPTION: 'ai_adoption_pct',
  AI_LEAD_TIME_RATIO: 'ai_lead_time_ratio',
  AI_DEFECT_RATIO: 'ai_defect_ratio',
  LEAD_TIME_P50: 'lead_time_h_p50',
  ESCAPED_DEFECT_RATE: 'escaped_defect_rate',
} as const;

export const SCORE_THRESHOLD = { SUCCESS: 80, WARNING: 55 } as const;
export const LEAD_TIME_THRESHOLD_H = { SUCCESS: 24, WARNING: 168 } as const;
export const MIN_AXES_FOR_OVERALL = 5;
export const SHARE_JUMP_PP = 5;
export const QUALITY_DROP = -5;
export const PERCENT = 100;
export const HOURS_PER_DAY = 24;
export const DAYS_TOOLTIP_FROM_H = 72;
export const RATIO_WHOLE_FROM = 10;
export const HOURS_WHOLE_FROM = 10;
export const USD_THOUSANDS_FROM = 10000;
export const THOUSAND = 1000;
export const MILLION = 1e6;
export const BILLION = 1e9;
export const DEFAULT_TARGET = 80;
export const QUEUE_PAGE_SIZE = 20;
export const AXES_TOTAL = 8;
export const SECOND_MS = 1000;

export const AXIS_META: Record<Axis, { label: string; shortLabel: string; queue: boolean }> = {
  throughput: { label: 'Throughput', shortLabel: 'Throughput', queue: false },
  stability: { label: 'Stability', shortLabel: 'Stability', queue: true },
  quality: { label: 'Quality', shortLabel: 'Quality', queue: true },
  ci_health: { label: 'CI & Governance', shortLabel: 'CI & Gov.', queue: true },
  flow: { label: 'Flow', shortLabel: 'Flow', queue: true },
  predictability: { label: 'Predictability', shortLabel: 'Predict.', queue: false },
  sustainability: { label: 'Sustainability', shortLabel: 'Sustain.', queue: false },
  ai_leverage: { label: 'AI Leverage', shortLabel: 'AI Leverage', queue: true },
};

export const BAND_LABEL: Record<Band, string> = { elite: 'Elite', high: 'High', medium: 'Medium', low: 'Low' };
export const GATE_LABEL: Record<GateType, string> = { na: 'N/A', insufficient: 'Insufficient', no_data: 'No data' };

export const LIVENESS_COPY: Record<Liveness, { tag: string; text: string }> = {
  active: { tag: 'Active', text: 'Normal engineering activity across all connected sources.' },
  low: { tag: 'Low activity', text: 'Small numbers make ratio metrics noisy.' },
  shipping_untracked: {
    tag: 'Shipping untracked',
    text: 'Code is shipping with no ticket activity: a tracking gap, not a delivery gap.',
  },
  planning_only: { tag: 'Planning without building', text: 'Tickets are moving, but no code landed this window.' },
  in_flight_not_landing: { tag: 'Working, nothing landing', text: 'AI sessions are active, but nothing was merged.' },
  dormant: {
    tag: 'Dormant',
    text: 'No commits, PRs, pipelines, deployments, tickets or AI sessions in this window. The radar is suppressed.',
  },
  unknown: { tag: 'Unknown', text: "Activity couldn't be read." },
};

export const ACTION_LABEL: Record<ActionType, string> = {
  pr_awaiting_review: 'PR awaiting review',
  aging_work_item: 'Aging work item',
  failing_pipeline: 'Failing pipeline',
  merged_without_review: 'Merged without review',
  merged_with_red_ci: 'Merged with red CI',
  ai_pr_reworked: 'AI PR reworked',
  dominant_author: 'Dominant author',
  open_failed_deployment: 'Failed deployment, not recovered',
  recovered_failed_deployment: 'Failed deployments, recovered',
  ai_pr_failed_deployment: 'AI PR in a failed deployment',
};

export const COPY = {
  title: 'AI-SDLC overview',
  description:
    'Delivery health, DORA and AI usage for one project. Click a tile, an axis or a chart column for details.',
  emptyValue: '—',
  projectPlaceholder: 'Choose a project',
  projectLabel: 'Project',
  asOfLabel: 'Data as of',
  asOfToday: 'Today',
  reload: 'Reload',
  computed: (relative: string) => `Computed ${relative}`,
  tookSeconds: (seconds: number) => `Took ${seconds} s`,
  noProjects: {
    title: 'No projects to show',
    description: "You aren't mapped to a project yet. Ask an administrator to add you, or create a project.",
    action: 'Go to projects',
  },
  projectsFailed: { title: "Couldn't load your projects" },
  banners: {
    asOf: (date: string) =>
      `Showing health as of ${date} (end of day, project time). Action items and Data Trust always show today.`,
    backToToday: 'Back to today',
    refreshing: (time: string) =>
      `A data pipeline is running for this project. Showing results from ${time}; they will update when it finishes.`,
    axesFailed: (n: number) => `${n} of ${AXES_TOTAL} axes couldn't load.`,
    retry: 'Retry',
  },
  verdict: {
    chipLabel: (tag: string, sentence: string) => `${tag}: ${sentence} Inspect details.`,
    steady: 'Steady',
    dormantText: 'No activity in any source this window, so the radar is suppressed.',
    unknownText: "Activity couldn't be read for this window, so the verdict is unavailable.",
    healthyTag: 'Healthy',
    divergingTag: 'Diverging',
    diverging: (share: string, quality: string, stability: string) => [
      { strong: true, text: `AI-assisted PRs ${share} pp` },
      { strong: false, text: ' while ' },
      { strong: true, text: `Quality ${quality}` },
      { strong: false, text: ' and ' },
      { strong: true, text: `Stability ${stability}` },
      { strong: false, text: ': output is outrunning review and quality guardrails.' },
    ],
    healthy: (share: string) => [
      { strong: true, text: `AI-assisted PRs ${share} pp` },
      { strong: false, text: ' with Quality and Stability holding: AI gains are not costing reliability.' },
    ],
  },
  kpi: {
    overall: {
      label: 'Overall project health',
      axesScored: (scored: number, total: number) => `${scored}/${total} axes`,
    },
    weakest: {
      label: 'Weakest axis',
      suppressed: 'Suppressed',
      none: 'All axes gated or dormant',
      detail: (axis: string, band: string) => `${axis} · ${band}`,
    },
    leadTime: {
      label: 'Change lead time (p50)',
      detail: (p85: string) => `p85 tail: ${p85} · 4-stage view`,
      none: 'No deployment data',
    },
    ai: {
      label: 'AI-assisted PRs',
      detail: (leadTime: string, defects: string) => `vs other PRs: lead time ${leadTime} · defects ${defects}`,
    },
    queue: {
      label: 'Escaped defects and queue',
      suffix: '/100 PRs',
      urgent: (n: number) => `${n} urgent ${n === 1 ? 'item' : 'items'}`,
      unavailable: 'Action items unavailable',
    },
    delta: (change: string) => `${change} comparable Δ`,
    timedOut: 'Timed out',
    failedMetric: "Couldn't compute",
    failedAxis: "Couldn't load",
    drillHint: 'Drill down →',
  },
  radar: {
    title: '8-axis project health',
    description: 'Click an axis for its metrics, trend, items and formulas.',
    scale: '0–100 · outward is better',
    overlayLabel: 'Previous window overlay',
    overlayOn: 'Previous window',
    overlayOff: 'Off',
    legend: {
      current: 'Current window',
      previous: 'Previous window',
      target: 'Target (High = 80)',
      suppressed: 'Hollow point = suppressed',
    },
    scoring: 'Scoring 8 axes. The first results take about 15 seconds.',
    partial: (n: number) => `${n} of ${AXES_TOTAL} axes loaded`,
    dormant: 'No activity recorded in this window',
    chartLabel: 'Project health radar',
    loading: 'loading…',
    failed: "couldn't load",
    suppressed: 'suppressed',
    incomplete: 'incomplete',
    viewAsTable: 'View as table',
    viewAsChart: 'View as chart',
    tableLabel: 'Project health by axis',
    keyboardLabel: 'Open an axis',
    open: (axis: string, summary: string) => `Open ${axis}: ${summary}`,
    summaryScored: (score: string, band: string) => `${score}, ${band}`,
    ariaDescription: (lowest: string) => `Radar of ${AXES_TOTAL} axes. ${lowest}`,
    ariaLowest: (axis: string, score: string) => `Lowest: ${axis} ${score}.`,
    ariaNone: 'No axis is scored yet.',
    tooltipScore: (score: string, band: string) => `Score ${score} · ${band}`,
    tooltipSuppressed: (reason: string) => `Suppressed: ${reason}`,
    tooltipCoverage: (coverage: string, change: string) => `Coverage ${coverage} · Δ ${change}`,
    tooltipIncomplete: (n: number) => `Incomplete: ${n} ${n === 1 ? 'metric' : 'metrics'} timed out or failed`,
    tooltipClick: 'Click to see details',
    columns: {
      axis: 'Axis',
      score: 'Score',
      band: 'Band',
      previous: 'Previous',
      change: 'Change',
      coverage: 'Coverage',
    },
    emptyTable: 'No axis scores yet',
  },
  drawer: DRAWER_COPY,
  dora: DORA_COPY,
} as const;
