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

import { doraRow, tokenRow } from '../__tests__/fixtures';
import { CADENCE } from '../dora-constants';

import { buildPoints, changeFailurePct, deploymentFrequency, formatPercentChange, percentChange } from './dora-series';
import { buildPeriods } from './periods';

const END = '2026-12-10T09:30:00Z';

describe('buildPoints', () => {
  const periods = buildPeriods(END, CADENCE.WEEKS_4);
  const points = buildPoints(
    periods,
    [doraRow({ period: '2026-11-23', deploys: 7, prsMerged: 10, changeFailureRate: 0.25, defectsProdPer100: 3.1 })],
    [
      tokenRow({ period: '2026-11-23', model: 'claude-opus-4', inputTokens: 100, outputTokens: 50, costUsd: 30 }),
      tokenRow({ period: '2026-11-23', model: 'claude-opus-4', inputTokens: 50, outputTokens: 0, costUsd: 10 }),
      tokenRow({
        period: '2026-11-23',
        model: 'gpt-5',
        inputTokens: 0,
        outputTokens: 0,
        cacheReadTokens: 40,
        costUsd: 0,
      }),
    ],
  );

  it('fills missing periods with zero counts and null rates', () => {
    expect(points).toHaveLength(4);
    expect(points[0]).toMatchObject({
      deploys: 0,
      prsMerged: 0,
      tokens: 0,
      leadTimeP50H: null,
      changeFailurePct: null,
    });
    expect(points[0].tokensPerPr).toBeNull();
  });

  it('derives tokens, cost per PR and the change against the previous period', () => {
    expect(points[1]).toMatchObject({ deploys: 7, tokens: 240, costUsd: 40, tokensPerPr: 24, costPerPr: 4 });
    expect(points[1].byFamily.opus).toBe(200);
    expect(points[1].byFamily.other).toBe(40);
    expect(points[1].models).toHaveLength(2);
    expect(points[1].changeFailurePct).toBe(25);
    expect(points[1].costChangePct).toBeNull();
  });
});

describe('derivations', () => {
  const [week] = buildPeriods('2026-12-13T23:59:59Z', CADENCE.WEEKS_4);
  const [, , , partialMonth] = buildPeriods('2026-12-10T12:00:00Z', CADENCE.MONTHS_4);
  const [closedMonth] = buildPeriods('2026-12-10T12:00:00Z', CADENCE.MONTHS_4);

  it.each([
    ['a week', week, 7, 7],
    ['a closed month', closedMonth, 30, 7],
    ['a partial month', partialMonth, 10, 7],
  ])('deployment frequency for %s', (_name, period, deploys, expected) => {
    expect(deploymentFrequency(deploys, period)).toBeCloseTo(expected, 5);
  });

  it.each([
    [0.25, 25],
    [0, 0],
    [null, null],
  ])('change failure rate %s is %s', (ratio, expected) => {
    expect(changeFailurePct(ratio)).toBe(expected);
  });

  it.each([
    [110, 100, 10, '+10%'],
    [90, 100, -10, '-10%'],
    [null, 100, null, ''],
    [10, 0, null, ''],
  ])('change %s vs %s', (current, previous, expected, text) => {
    expect(percentChange(current, previous)).toBe(expected);
    expect(formatPercentChange(expected)).toBe(text);
  });
});
