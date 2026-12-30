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

import { describe, expect, it } from 'vitest';

import { GATE_TYPE, METRIC_STATE } from '@/api/insights';

import { FAILED, metric, PENDING, period, ready, statesOf } from '../__tests__/fixtures';

import { summarizeSuppressed } from './suppressed';

const gated = (key: string, type: (typeof GATE_TYPE)[keyof typeof GATE_TYPE]) =>
  metric({ key, label: key, current: period({ value: null, score: null, gate: { type, reason: `${type} reason` } }) });
const failed = (key: string, state: typeof METRIC_STATE.TIMED_OUT | typeof METRIC_STATE.ERROR, error = '') =>
  metric({ key, label: key, current: period({ value: null, score: null, state, error }) });

describe('summarizeSuppressed', () => {
  it('lists gated, timed out and failed metrics in the spec order with their reasons', () => {
    const states = statesOf((axisKey) =>
      axisKey === 'flow'
        ? ready(axisKey, {
            metrics: [
              gated('na_metric', GATE_TYPE.NA),
              gated('no_data_metric', GATE_TYPE.NO_DATA),
              gated('thin_metric', GATE_TYPE.INSUFFICIENT),
              failed('broken_metric', METRIC_STATE.ERROR, 'boom'),
              failed('slow_metric', METRIC_STATE.TIMED_OUT),
              metric({ key: 'fine_metric' }),
            ],
          })
        : ready(axisKey, { metrics: [metric({ key: `${axisKey}_ok` })] }),
    );
    const { rows, total, waiting } = summarizeSuppressed(states);
    expect(rows.map(({ label, state }) => [label, state])).toEqual([
      ['slow_metric', 'timed_out'],
      ['broken_metric', 'error'],
      ['thin_metric', 'insufficient'],
      ['no_data_metric', 'no_data'],
      ['na_metric', 'na'],
    ]);
    expect(rows.map(({ reason }) => reason)).toEqual([
      'Hit its time limit',
      'Failed',
      'insufficient reason',
      'no_data reason',
      'na reason',
    ]);
    expect(rows[1].error).toBe('boom');
    expect(total).toBe(13);
    expect(waiting).toBe(0);
  });

  it('counts the axes still loading and the failed ones', () => {
    const states = statesOf((key) => {
      if (key === 'flow') return PENDING;
      return key === 'quality' ? FAILED : ready(key);
    });
    const { rows, total, waiting, failed: unread } = summarizeSuppressed(states);
    expect(rows).toEqual([]);
    expect(total).toBe(6);
    expect(waiting).toBe(1);
    expect(unread).toBe(1);
  });
});
