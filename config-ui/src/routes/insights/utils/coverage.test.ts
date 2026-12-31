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

import { GATE_TYPE } from '@/api/insights';

import { metric, period } from '../__tests__/fixtures';

import { coverageCounts } from './coverage';

const withCurrent = (overrides: Parameters<typeof period>[0]) => metric({ current: period(overrides) });

describe('coverageCounts', () => {
  it.each([
    ['all scored', [withCurrent({}), withCurrent({})], { applicable: 2, scored: 2, gated: 0 }],
    [
      'an N/A gate leaves the applicable count',
      [withCurrent({ score: null, gate: { type: GATE_TYPE.NA, reason: 'no CI' } }), withCurrent({})],
      { applicable: 1, scored: 1, gated: 1 },
    ],
    [
      'Insufficient and No data still count against coverage',
      [
        withCurrent({ score: null, gate: { type: GATE_TYPE.INSUFFICIENT, reason: 'n < 10' } }),
        withCurrent({ score: null, gate: { type: GATE_TYPE.NO_DATA, reason: 'none' } }),
        withCurrent({}),
      ],
      { applicable: 3, scored: 1, gated: 2 },
    ],
    ['no metrics', [], { applicable: 0, scored: 0, gated: 0 }],
  ])('%s', (_name, metrics, expected) => {
    expect(coverageCounts(metrics)).toEqual(expected);
  });
});
