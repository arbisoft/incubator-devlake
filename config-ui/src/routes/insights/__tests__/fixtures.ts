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
  AXIS,
  BAND,
  KIND,
  LIVENESS,
  METRIC_STATE,
  type ActionItemRow,
  type Axis,
  type HealthAxis,
  type HealthMetric,
  type HealthPeriod,
  type HealthResponse,
  type TrendMetric,
  type TrendPoint,
  type TrendResponse,
} from '@/api/insights';

import { AXIS_STATUS } from '../constants';
import type { AxisState, AxisStates } from '../types';
import { AXIS_ORDER } from '../utils/axes';

const END = '2026-12-10T00:00:00Z';

export const period = (overrides: Partial<HealthPeriod> = {}): HealthPeriod => ({
  end: END,
  value: 31,
  n: 24,
  numerator: null,
  denominator: null,
  extras: null,
  score: 88.2,
  band: BAND.HIGH,
  gate: null,
  state: METRIC_STATE.OK,
  error: '',
  ...overrides,
});

export const metric = (overrides: Partial<HealthMetric> = {}): HealthMetric => ({
  key: 'lead_time_h_p50',
  label: 'Change lead time (p50)',
  unit: 'hours',
  direction: -1,
  kind: KIND.WINDOW,
  approximate: false,
  windowDays: 28,
  formula: 'p50(merged_date - first_commit_date)',
  source: 'pull_requests, project_pr_metrics',
  minN: 10,
  current: period({ extras: { p85_h: 78, to_merge_p50_h: 12 } }),
  previous: period({ value: 40, score: 83.5 }),
  ...overrides,
});

export const axis = (key: Axis, overrides: Partial<HealthAxis> = {}): HealthAxis => ({
  key,
  label: key,
  weight: 1,
  disabled: false,
  score: 85.4,
  previousScore: 80.2,
  band: BAND.HIGH,
  coverage: 1,
  suppressedReason: '',
  incomplete: false,
  change: 5.2,
  comparableMetrics: ['lead_time_h_p50'],
  metrics: [metric()],
  ...overrides,
});

export const response = (axes: HealthAxis[], overrides: Partial<HealthResponse> = {}): HealthResponse => ({
  project: 'Demo',
  computedAt: '2026-12-14T09:00:00Z',
  tookMs: 4100,
  cached: false,
  refreshing: false,
  lastRun: null,
  window: { end: END, asOf: null },
  liveness: LIVENESS.ACTIVE,
  target: 80,
  overall: null,
  axes,
  ...overrides,
});

export const ready = (
  key: Axis,
  overrides: Partial<HealthAxis> = {},
  meta: Partial<HealthResponse> = {},
): AxisState => {
  const data = axis(key, overrides);
  return { status: AXIS_STATUS.READY, response: response([data], meta), axis: data };
};

export const PENDING: AxisState = { status: AXIS_STATUS.PENDING };
export const FAILED: AxisState = { status: AXIS_STATUS.FAILED, error: new Error('failed') };

export const statesOf = (build: (key: Axis) => AxisState): AxisStates =>
  Object.fromEntries(AXIS_ORDER.map((key) => [key, build(key)])) as AxisStates;

export const allReady = (): AxisStates => statesOf((key) => ready(key));

export const trendMetric = (overrides: Partial<TrendMetric> = {}): TrendMetric => ({
  key: 'lead_time_h_p50',
  value: 30,
  n: 20,
  score: 90,
  band: BAND.HIGH,
  gate: null,
  state: METRIC_STATE.OK,
  error: '',
  ...overrides,
});

export const trendPoint = (overrides: Partial<TrendPoint> = {}): TrendPoint => ({
  end: '2026-12-03T00:00:00Z',
  score: 92.8,
  band: BAND.HIGH,
  coverage: 1,
  suppressedReason: '',
  incomplete: false,
  metrics: [trendMetric()],
  ...overrides,
});

export const trend = (points: TrendPoint[]): TrendResponse => ({
  project: 'Demo',
  axis: AXIS.THROUGHPUT,
  computedAt: '2026-12-14T09:00:00Z',
  tookMs: 9000,
  refreshing: false,
  lastRun: null,
  points,
});

export const actionRow = (overrides: Partial<ActionItemRow> = {}): ActionItemRow => ({
  type: 'pr_awaiting_review',
  axis: AXIS.FLOW,
  severity: 1,
  entityId: 'pr-1',
  title: 'Fix the login redirect',
  url: 'https://example.test/pr/1',
  ageDays: 5.9,
  owner: 'dev',
  hours: 31,
  lines: 120,
  failed: null,
  total: null,
  share: null,
  itemsTotal: 12,
  urgent: 3,
  flowCount: 4,
  qualityCount: 2,
  stabilityCount: 1,
  ciHealthCount: 3,
  aiLeverageCount: 2,
  ...overrides,
});
