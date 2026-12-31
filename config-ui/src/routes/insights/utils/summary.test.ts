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

import { LIVENESS } from '@/api/insights';

import { allReady, FAILED, PENDING, ready, statesOf } from '../__tests__/fixtures';

import { summarizeStates } from './summary';

describe('summarizeStates', () => {
  it('settles when no axis is pending and lists the failed ones', () => {
    const states = statesOf((key) => (key === 'flow' ? FAILED : ready(key)));
    const summary = summarizeStates(states);
    expect(summary.settled).toBe(true);
    expect(summary.failed).toEqual(['flow']);
    expect(summary.axes).toHaveLength(7);
  });

  it('is not settled while an axis is pending', () => {
    expect(summarizeStates(statesOf((key) => (key === 'flow' ? PENDING : ready(key)))).settled).toBe(false);
  });

  it('takes the liveness, the refreshing time and the oldest response from the ready axes', () => {
    const states = statesOf((key) =>
      key === 'quality'
        ? ready(key, {}, { refreshing: true, computedAt: '2026-12-14T08:00:00Z', liveness: LIVENESS.LOW })
        : ready(key),
    );
    const summary = summarizeStates(states);
    expect(summary.refreshingSince).toBe('2026-12-14T08:00:00Z');
    expect(summary.oldest?.computedAt).toBe('2026-12-14T08:00:00Z');
    expect(summarizeStates(allReady()).refreshingSince).toBeUndefined();
  });

  it.each([
    ['one axis', (key: string) => key === 'throughput', LIVENESS.ACTIVE],
    ['every axis', () => true, LIVENESS.UNKNOWN],
  ])('passes over an unknown liveness from %s', (_name, isUnknown, expected) => {
    const states = statesOf((key) => ready(key, {}, isUnknown(key) ? { liveness: LIVENESS.UNKNOWN } : {}));
    expect(summarizeStates(states).liveness).toBe(expected);
  });

  it('has nothing to report when every axis is pending', () => {
    expect(summarizeStates(statesOf(() => PENDING))).toMatchObject({
      axes: [],
      liveness: undefined,
      oldest: undefined,
    });
  });
});
