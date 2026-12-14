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

import { TRUST_COPY } from './trust-copy';

export const DRAWER_COPY = {
  eyebrow: (project: string) => `Axis details · ${project}`,
  switchAxis: 'Switch axis',
  tabs: { metrics: 'Metrics and scoring', trend: 'Trend', queue: 'Open action items', formula: 'Formula and source' },
  summary: {
    score: (score: string) => `${score} / 100`,
    suppressed: 'Suppressed',
    coverage: (percent: string, scored: number, applicable: number) =>
      `Coverage ${percent} (${scored} of ${applicable} applicable)`,
    comparable: (delta: string, count: number) =>
      `Comparable Δ ${delta} over ${count} ${count === 1 ? 'metric' : 'metrics'}`,
    gated: (count: number) => `${count} gated`,
  },
  incomplete: 'Some metrics timed out or failed, so this score may change. It is not cached.',
  retryAxis: 'Retry axis',
  axisFailed: { title: "Couldn't load this axis", retry: 'Retry' },
  footer: {
    source: (axis: string) => `Source: GET /plugins/insights/health/projects/:project?axis=${axis}`,
    openQueue: 'Open full action queue →',
  },
  windowStored: 'daily snapshot',
  windowRebuilt: 'rebuilt',
  metrics: {
    hint: "Click a row for its formula, anchors, window and sample floor. N/A gates don't count against coverage; Insufficient and No data do.",
    tableLabel: (axis: string) => `Metrics for ${axis}`,
    columns: { metric: 'Metric', value: 'Value', n: 'n / floor', score: 'Score', delta: 'Δ / weight' },
    approximate: 'Approximate',
    timedOut: 'Timed out',
    error: 'Error',
    descriptive: 'descriptive',
    notScored: 'not scored',
    weight: (weight: string) => `w ${weight}`,
    expand: (label: string) => `Show details for ${label}`,
    empty: 'No metrics on this axis',
    detail: {
      source: (key: string, source: string) => `${key} · ${source}`,
      formula: (formula: string) => `Formula: ${formula}`,
      anchors: (anchors: string, direction: string, window: string, floor: number) =>
        `Anchors (elite / high / medium / low): ${anchors} · ${direction} · Window: ${window} · Sample floor: ${floor}`,
      anchorsDescriptive: (window: string, floor: number) =>
        `Anchors (elite / high / medium / low): not scored · Window: ${window} · Sample floor: ${floor}`,
      lower: 'lower is better',
      higher: 'higher is better',
      previous: (value: string) => `Previous: ${value}`,
      leadTime: (p85: string, merge: string) => `p85: ${p85} · To merge (p50): ${merge}`,
      timedOut: 'This metric hit its time limit (10 s), so the axis is incomplete.',
      error: 'This metric failed, so the axis is incomplete.',
      copyError: 'Copy error message',
    },
    ai: {
      share: 'AI pull request share',
      adoption: 'AI adoption',
      change: (delta: string, unit: string) => `${delta} ${unit} vs previous · not scored`,
      pp: 'pp',
    },
  },
  trend: {
    selectLabel: 'Show',
    axisScore: 'Axis score',
    approximate: 'Approximate',
    approximateNote: 'Rebuilt from status history. Issues with no status history are missed (about 18% today).',
    storedNote: 'This metric is stored once a day. Its history starts when daily storing starts.',
    noHistory: 'No history yet',
    loading: 'Loading 8 weeks of history. This can take up to 30 seconds.',
    failed: "Couldn't load the trend",
    busy: 'The database is busy. Try again in a moment.',
    retry: 'Retry',
    chartLabel: (name: string) => `Trend of ${name}`,
    target: 'Target',
    tooltipScore: (score: string, band: string) => `Score ${score} · ${band}`,
    tooltipCoverage: (coverage: string) => `Coverage ${coverage}`,
    tooltipValue: (value: string) => `Value ${value}`,
    tooltipIncomplete: 'Incomplete: a metric timed out or failed',
    viewAsTable: 'View as table',
    viewAsChart: 'View as chart',
    tableLabel: (name: string) => `Trend of ${name} by week`,
    columns: { week: 'Week', score: 'Score', value: 'Value' },
  },
  queue: {
    noTypes: (axis: string) => `No action item types feed ${axis}.`,
    empty: (axis: string) => `No open action items on ${axis}.`,
    showAll: (count: number) => `Show all ${count}`,
    failed: "Couldn't load action items",
    busy: 'The database is busy. Try again in a moment.',
    retry: 'Retry',
    tableLabel: 'Action items',
    columns: { item: 'Item', type: 'Type', age: 'Age', owner: 'Owner' },
    emptyTable: 'No open action items.',
    age: (days: string) => `${days}d`,
  },
  queueDrawer: {
    eyebrow: (project: string) => `Action queue · ${project}`,
    title: (total: number, urgent: number) => `${total} open items (${urgent} urgent)`,
    titleLoading: 'Open action items',
    filterLabel: 'Filter by axis',
    all: 'All',
    note: 'Per-developer AI usage rankings and individual after-hours commit lists are left out on purpose, so this stays a delivery tool and not individual surveillance.',
    footer: 'Source: landing.action_queue · always the last 90 days, whatever the end date',
  },
  trust: TRUST_COPY,
  formula: {
    tableLabel: (axis: string) => `Formulas for ${axis}`,
    columns: { metric: 'Metric', window: 'Window', source: 'Source and formula' },
    floor: (minN: number) => `n ≥ ${minN}`,
  },
} as const;
