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

import { METRIC_TILE_TONE, STATUS_TONE, VERDICT_TONE } from '@/ui';

import { bandTone, leadTimeTone, scoreTone, stripeTone, summaryTone } from './tones';

describe('tones', () => {
  it.each([
    [100, STATUS_TONE.SUCCESS],
    [80, STATUS_TONE.SUCCESS],
    [79.9, STATUS_TONE.WARNING],
    [55, STATUS_TONE.WARNING],
    [54.9, STATUS_TONE.ERROR],
    [0, STATUS_TONE.ERROR],
    [null, null],
  ])('scoreTone(%s)', (score, expected) => {
    expect(scoreTone(score)).toBe(expected);
  });

  it.each([
    [4, STATUS_TONE.SUCCESS],
    [24, STATUS_TONE.SUCCESS],
    [24.1, STATUS_TONE.WARNING],
    [168, STATUS_TONE.WARNING],
    [169, STATUS_TONE.ERROR],
    [null, null],
  ])('leadTimeTone(%s)', (hours, expected) => {
    expect(leadTimeTone(hours)).toBe(expected);
  });

  it.each([
    ['elite', STATUS_TONE.SUCCESS],
    ['high', STATUS_TONE.SUCCESS],
    ['medium', STATUS_TONE.WARNING],
    ['low', STATUS_TONE.ERROR],
    [null, STATUS_TONE.NEUTRAL],
  ] as const)('bandTone(%s)', (band, expected) => {
    expect(bandTone(band)).toBe(expected);
  });

  it.each([
    [STATUS_TONE.SUCCESS, METRIC_TILE_TONE.SUCCESS],
    [STATUS_TONE.WARNING, METRIC_TILE_TONE.WARNING],
    [STATUS_TONE.ERROR, METRIC_TILE_TONE.DANGER],
    [null, undefined],
  ] as const)('stripeTone(%s)', (tone, expected) => {
    expect(stripeTone(tone)).toBe(expected);
  });

  it.each([
    [90, VERDICT_TONE.SUCCESS],
    [60, VERDICT_TONE.WARNING],
    [10, VERDICT_TONE.ERROR],
    [null, VERDICT_TONE.WARNING],
  ])('summaryTone(%s)', (score, expected) => {
    expect(summaryTone(score)).toBe(expected);
  });
});
