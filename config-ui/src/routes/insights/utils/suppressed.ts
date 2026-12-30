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

import { GATE_TYPE, METRIC_STATE, type GateType, type HealthMetric } from '@/api/insights';
import { STATUS_TONE, type StatusTone } from '@/ui';

import { AXIS_STATUS } from '../constants';
import { TRUST_COPY } from '../trust-copy';
import type { AxisStates } from '../types';

import { AXIS_ORDER } from './axes';
import type { Chip } from './trust';

const SUPPRESSED_COPY = TRUST_COPY.suppressed;

export type SuppressedState = typeof METRIC_STATE.TIMED_OUT | typeof METRIC_STATE.ERROR | GateType;

export type SuppressedRow = {
  key: string;
  label: string;
  axisKey: string;
  axisLabel: string;
  state: SuppressedState;
  reason: string;
  error: string;
};

export type SuppressedSummary = { rows: SuppressedRow[]; total: number; waiting: number; failed: number };

const ORDER: SuppressedState[] = [
  METRIC_STATE.TIMED_OUT,
  METRIC_STATE.ERROR,
  GATE_TYPE.INSUFFICIENT,
  GATE_TYPE.NO_DATA,
  GATE_TYPE.NA,
];

const TONE: Record<SuppressedState, StatusTone> = {
  [METRIC_STATE.TIMED_OUT]: STATUS_TONE.WARNING,
  [METRIC_STATE.ERROR]: STATUS_TONE.ERROR,
  [GATE_TYPE.INSUFFICIENT]: STATUS_TONE.WARNING,
  [GATE_TYPE.NO_DATA]: STATUS_TONE.ERROR,
  [GATE_TYPE.NA]: STATUS_TONE.NEUTRAL,
};

export const suppressedChip = (state: SuppressedState): Chip => ({
  label: SUPPRESSED_COPY.state[state],
  tone: TONE[state],
});

const stateOf = ({ current }: HealthMetric): SuppressedState | null => {
  if (current.state === METRIC_STATE.TIMED_OUT) return METRIC_STATE.TIMED_OUT;
  if (current.state === METRIC_STATE.ERROR) return METRIC_STATE.ERROR;
  return current.gate?.type ?? null;
};

const reasonOf = (metric: HealthMetric, state: SuppressedState): string => {
  if (state === METRIC_STATE.TIMED_OUT) return SUPPRESSED_COPY.timedOutReason;
  if (state === METRIC_STATE.ERROR) return SUPPRESSED_COPY.failedReason;
  return metric.current.gate?.reason ?? '';
};

// Metrics that aren't scoring, read from the axes that have loaded: nothing extra is requested.
export const summarizeSuppressed = (states: AxisStates): SuppressedSummary => {
  const rows: SuppressedRow[] = [];
  let total = 0;
  AXIS_ORDER.forEach((key) => {
    const state = states[key];
    if (state.status !== AXIS_STATUS.READY) return;
    state.axis.metrics.forEach((metric) => {
      total += 1;
      const suppressed = stateOf(metric);
      if (suppressed === null) return;
      rows.push({
        key: `${key}:${metric.key}`,
        label: metric.label,
        axisKey: key,
        axisLabel: state.axis.label,
        state: suppressed,
        reason: reasonOf(metric, suppressed),
        error: suppressed === METRIC_STATE.ERROR ? metric.current.error : '',
      });
    });
  });
  rows.sort((a, b) => ORDER.indexOf(a.state) - ORDER.indexOf(b.state));
  const withStatus = (status: string) => AXIS_ORDER.filter((key) => states[key].status === status).length;
  return { rows, total, waiting: withStatus(AXIS_STATUS.PENDING), failed: withStatus(AXIS_STATUS.FAILED) };
};
