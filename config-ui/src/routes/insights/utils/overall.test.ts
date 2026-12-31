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

import { AXIS } from '@/api/insights';

import { axis } from '../__tests__/fixtures';

import { computeOverall } from './overall';

const scored = (scores: (number | null)[], extra: Partial<Parameters<typeof axis>[1]> = {}) =>
  scores.map((score, index) => axis(Object.values(AXIS)[index], { score, weight: 1, change: null, ...extra }));

describe('computeOverall', () => {
  it.each([
    ['eight scored axes', scored([80, 80, 80, 80, 80, 80, 80, 80]), 80, 8, ''],
    ['the 5-axis floor', scored([100, 80, 60, 40, 20, null, null, null]), 60, 5, ''],
    ['one axis under the floor', scored([100, 80, 60, 40, null, null, null, null]), null, 4, '4 of 8 axes scored'],
  ])('%s', (_name, axes, score, axesScored, reason) => {
    const overall = computeOverall(axes, 8);
    expect(overall.score).toBe(score);
    expect(overall.axesScored).toBe(axesScored);
    expect(overall.suppressedReason).toBe(reason);
  });

  it('weights the mean by the axis weight', () => {
    const axes = scored([100, 50, 50, 50, 50, 50, 50, 50]);
    axes[0] = { ...axes[0], weight: 7 };
    expect(computeOverall(axes, 8).score).toBe(75);
  });

  it('skips disabled axes and counts them out of the enabled total', () => {
    const axes = [...scored([80, 80, 80, 80, 80, 80, 80]), axis(AXIS.AI_LEVERAGE, { disabled: true, score: 10 })];
    const overall = computeOverall(axes, 8);
    expect(overall.score).toBe(80);
    expect(overall.enabled).toBe(7);
  });

  it('counts axes that did not load as enabled', () => {
    expect(computeOverall(scored([80, 80, 80, 80]), 8)).toMatchObject({
      enabled: 8,
      suppressedReason: '4 of 8 axes scored',
    });
  });

  it('averages only the axes that have a change', () => {
    const axes = scored([80, 80, 80, 80, 80, 80, 80, 80]);
    axes[0] = { ...axes[0], change: 4 };
    axes[1] = { ...axes[1], change: 2 };
    expect(computeOverall(axes, 8).change).toBe(3);
    expect(computeOverall(scored([80, 80, 80, 80, 80]), 8).change).toBeNull();
  });
});
