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

import { MODEL_FAMILY } from '../dora-constants';

import { activeFamilies, emptyByFamily, familyOf, tokensOf } from './models';

describe('familyOf', () => {
  it.each([
    ['claude-fable-5-2', 'fable'],
    ['claude-opus-4-5', 'opus'],
    ['Claude-Sonnet-4', 'sonnet'],
    ['claude-3-haiku', 'haiku'],
    ['mixed', 'mixed'],
    ['unknown', 'other'],
    ['gpt-5', 'other'],
  ])('%s is %s', (model, family) => {
    expect(familyOf(model)).toBe(family);
  });
});

describe('tokensOf', () => {
  it('sums the four token kinds', () => {
    const row = {
      period: '',
      model: '',
      inputTokens: 1,
      outputTokens: 2,
      cacheReadTokens: 4,
      cacheCreationTokens: 8,
      costUsd: 0,
    };
    expect(tokensOf(row)).toBe(15);
  });
});

describe('activeFamilies', () => {
  it('drops families with no tokens in the whole range', () => {
    const zero = emptyByFamily();
    const some = { ...emptyByFamily(), [MODEL_FAMILY.SONNET]: 5, [MODEL_FAMILY.OTHER]: 1 };
    expect(activeFamilies([{ byFamily: zero }, { byFamily: some }])).toEqual(['sonnet', 'other']);
    expect(activeFamilies([{ byFamily: zero }])).toEqual([]);
  });
});
