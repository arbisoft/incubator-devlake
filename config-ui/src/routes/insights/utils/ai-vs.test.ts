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

import { aiVsRow, metric, period } from '../__tests__/fixtures';

import { axisMax, formatAiVsValue, ratioColor, ratioOf, suppressionReason } from './ai-vs';

const chart = { status: { good: 'g', warning: 'w', critical: 'c' } } as Parameters<typeof ratioColor>[1];
const ratioMetric = (overrides = {}) => metric({ key: 'ai_lead_time_ratio', minN: 10, ...overrides });

describe('ratioOf', () => {
  it.each([
    [27, 35, 27 / 35],
    [null, 35, null],
    [27, null, null],
    [27, 0, null],
  ])('%s over %s', (ai, other, expected) => {
    expect(ratioOf(aiVsRow({ ai, other }))).toBe(expected);
  });
});

describe('ratioColor', () => {
  it.each([
    [0.77, 'g'],
    [1.05, 'g'],
    [1.06, 'w'],
    [1.25, 'w'],
    [1.26, 'c'],
  ])('%s is %s', (ratio, color) => {
    expect(ratioColor(ratio, chart)).toBe(color);
  });
});

describe('axisMax', () => {
  it.each([
    [[0.5, null], 1.5],
    [[2.16, 0.3], 2.5],
    [[3, 1], 3],
    [[1.5], 1.5],
    [[], 1.5],
  ])('%j', (ratios, expected) => {
    expect(axisMax(ratios)).toBe(expected);
  });
});

describe('formatAiVsValue', () => {
  it.each([
    ['lead_time_p50_h', 27, '27 h'],
    ['lead_time_p50_h', 4.25, '4.3 h'],
    ['rework', 0.12, '12%'],
    ['review_rounds_p50', 2, '2'],
    ['review_rounds_p50', 1.76, '1.8'],
    ['pr_size_loc_p50', null, '—'],
  ] as const)('%s %s', (name, value, expected) => {
    expect(formatAiVsValue(name, value)).toBe(expected);
  });
});

describe('suppressionReason', () => {
  const rows = [aiVsRow({ aiN: 3 })];
  it.each([
    ['dormant', rows, LIVENESS.DORMANT, ratioMetric(), 'No activity in this window'],
    [
      'a gate',
      rows,
      LIVENESS.ACTIVE,
      ratioMetric({ current: period({ gate: { type: 'insufficient', reason: 'Too few PRs' } }) }),
      'Too few PRs',
    ],
    ['too few AI PRs', rows, LIVENESS.ACTIVE, ratioMetric(), 'Only 3 AI-assisted PRs (floor 10)'],
    ['enough AI PRs', [aiVsRow({ aiN: 14 })], LIVENESS.ACTIVE, ratioMetric(), null],
    ['no ratio metric', rows, LIVENESS.ACTIVE, undefined, null],
  ])('%s', (_name, list, liveness, ratio, expected) => {
    expect(suppressionReason({ rows: list, liveness, ratioMetric: ratio })).toBe(expected);
  });
});
