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

import { actionRow } from '../__tests__/fixtures';

import { filterCount, filterItems, isQueueFilter, queueTitle, toQueueAxis } from './queue';

describe('queue helpers', () => {
  it('reads every pill count from the same row, whatever the filter', () => {
    const row = actionRow({ itemsTotal: 12, flowCount: 4, qualityCount: 0, stabilityCount: 1 });
    expect(filterItems(row).map(({ key, label, count }) => [key, label, count])).toEqual([
      ['all', 'All', 12],
      ['flow', 'Flow', 4],
      ['quality', 'Quality', 0],
      ['stability', 'Stability', 1],
      ['ci_health', 'CI & Gov.', 3],
      ['ai_leverage', 'AI Leverage', 2],
    ]);
  });

  it('has no counts before a row arrives', () => {
    expect(filterItems(undefined).every(({ count }) => count === undefined)).toBe(true);
    expect(filterCount(undefined, 'flow')).toBeNull();
  });

  it.each([
    [undefined, 'Open action items'],
    [[], '0 open items (0 urgent)'],
    [[actionRow({ itemsTotal: 12, urgent: 3 })], '12 open items (3 urgent)'],
  ])('titles %j as %s', (rows, expected) => {
    expect(queueTitle(rows)).toBe(expected);
  });

  it('maps only the five queue axes', () => {
    expect(toQueueAxis('flow')).toBe('flow');
    expect(toQueueAxis('throughput')).toBeUndefined();
    expect(isQueueFilter('all')).toBe(true);
    expect(isQueueFilter('sustainability')).toBe(false);
  });
});
