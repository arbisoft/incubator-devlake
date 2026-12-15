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

import { axisSetting, gateThreshold, metricSetting } from '../__tests__/fixtures-scoring';

import {
  axisWeightPatch,
  buildMetricPatch,
  buildPatch,
  draftOf,
  gatePatch,
  serverMessage,
  validateGate,
  validateMetricDraft,
  validateWeight,
} from './scoring';

describe('validateWeight', () => {
  it.each([
    [0, false],
    [5, false],
    [2.25, false],
    [-0.25, true],
    [5.25, true],
    [null, true],
    [Number.NaN, true],
  ])('weight %s has a problem: %s', (value, problem) => {
    expect(validateWeight(value) !== undefined).toBe(problem);
  });
});

describe('validateGate', () => {
  it.each([
    [1, false],
    [50, false],
    [0, true],
    [51, true],
    [null, true],
  ])('gate value %s has a problem: %s', (value, problem) => {
    expect(validateGate(value, { min: 1, max: 50 }) !== undefined).toBe(problem);
  });
});

describe('validateMetricDraft', () => {
  const draft = (patch: Partial<ReturnType<typeof draftOf>>) => ({ ...draftOf(metricSetting()), ...patch });

  it.each([
    ['unchanged', {}, -1, []],
    ['negative weight', { weight: -1 }, -1, ['weight']],
    ['lower-better anchors not increasing', { anchors: [24, 24, 720, 4320] }, -1, ['anchors']],
    ['lower-better anchors decreasing', { anchors: [4320, 720, 168, 24] }, -1, ['anchors']],
    ['higher-better anchors decreasing', { anchors: [90, 60, 30, 10] }, 1, []],
    ['higher-better anchors increasing', { anchors: [10, 30, 60, 90] }, 1, ['anchors']],
    ['a blank anchor', { anchors: [24, null, 720, 4320] }, -1, ['anchors']],
    ['fractional sample floor', { minN: 2.5 }, -1, ['minN']],
    ['negative sample floor', { minN: -1 }, -1, ['minN']],
    ['empty sample floor', { minN: null }, -1, ['minN']],
    ['zero sample floor', { minN: 0 }, -1, []],
    ['descriptive ignores weight and anchors', { weight: 99, anchors: [1, 1, 1, 1] }, 0, []],
  ])('%s', (_name, patch, direction, expected) => {
    expect(Object.keys(validateMetricDraft(draft(patch), direction)).sort()).toEqual(expected);
  });
});

describe('buildMetricPatch', () => {
  const setting = metricSetting();

  it.each([
    ['nothing changed', {}, undefined],
    ['enabled', { enabled: false }, { enabled: false }],
    ['weight', { weight: 2 }, { weight: 2 }],
    ['anchors', { anchors: [12, 168, 720, 4320] }, { anchors: [12, 168, 720, 4320] }],
    ['sample floor', { minN: 20 }, { minN: 20 }],
    ['weight and floor only', { weight: 0.5, minN: 0 }, { weight: 0.5, minN: 0 }],
  ])('%s', (_name, patch, expected) => {
    expect(buildMetricPatch(setting, { ...draftOf(setting), ...patch })).toEqual(expected);
  });

  it('never sends the weight or anchors of a descriptive metric', () => {
    const descriptive = metricSetting({ direction: 0 });
    expect(
      buildMetricPatch(descriptive, { ...draftOf(descriptive), weight: 3, anchors: [1, 2, 3, 4], minN: 5 }),
    ).toEqual({
      minN: 5,
    });
  });
});

describe('buildPatch', () => {
  it.each([
    ['nothing', {}, undefined],
    ['empty parts', { axisWeights: {}, metrics: { a: undefined }, gateThresholds: {} }, undefined],
    ['axis weights only', { axisWeights: { flow: 2 } }, { axisWeights: { flow: 2 } }],
    ['metrics only', { metrics: { a: { weight: 1 }, b: undefined } }, { metrics: { a: { weight: 1 } } }],
    ['gates only', { gateThresholds: { team_size: 4 } }, { gateThresholds: { team_size: 4 } }],
  ])('%s', (_name, parts, expected) => {
    expect(buildPatch(parts)).toEqual(expected);
  });

  it('sends the axis weight only when it changed', () => {
    expect(axisWeightPatch(axisSetting(), 1)).toBeUndefined();
    expect(axisWeightPatch(axisSetting(), null)).toBeUndefined();
    expect(axisWeightPatch(axisSetting(), 1.5)).toEqual({ axisWeights: { throughput: 1.5 } });
  });

  it('sends only the gates that changed', () => {
    const gates = [gateThreshold(), gateThreshold({ key: 'low_activity_prs', value: 2, default: 2, min: 0 })];
    expect(gatePatch(gates, { team_size: 3, low_activity_prs: 2 })).toBeUndefined();
    expect(gatePatch(gates, { team_size: 5, low_activity_prs: null })).toEqual({ gateThresholds: { team_size: 5 } });
  });
});

describe('serverMessage', () => {
  it.each([
    [
      'a 400 with a message',
      { response: { status: 400, data: { message: 'weight 9 must be between 0 and 5' } } },
      'weight 9 must be between 0 and 5',
    ],
    ['a 400 without a message', { response: { status: 400, data: {} } }, undefined],
    ['a 403', { response: { status: 403, data: { message: 'no' } } }, undefined],
    ['not an HTTP error', new Error('x'), undefined],
    ['nothing', undefined, undefined],
  ])('%s', (_name, error, expected) => {
    expect(serverMessage(error)).toBe(expected);
  });
});
