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

import { LEVEL_ONE, LEVEL_ZERO, NOW, RESPONSE } from './__tests__/fixtures';
import { CATEGORY_STATE, COPY } from './constants';
import {
  canShare,
  daysSince,
  formatLastSeen,
  formatLevelSince,
  getCategoryState,
  sortTeams,
  toCertificate,
} from './utils';

describe('getCategoryState', () => {
  it.each([
    ['a category that is neither missing nor at risk', LEVEL_ONE, 'sonar', CATEGORY_STATE.LIVE],
    ['an at risk category, which the API also lists as missing', LEVEL_ONE, 'ai', CATEGORY_STATE.AT_RISK],
    ['a missing category', LEVEL_ZERO, 'sonar', CATEGORY_STATE.MISSING],
  ] as const)('reports %s', (_name, team, category, expected) => {
    expect(getCategoryState(team, category)).toBe(expected);
  });
});

describe('formatLastSeen', () => {
  it('shows the date, or that nothing was seen', () => {
    expect(formatLastSeen('2026-12-19T09:00:00Z')).toBe(COPY.lastSeen('2026-12-19'));
    expect(formatLastSeen(null)).toBe(COPY.never);
  });
});

describe('daysSince', () => {
  it.each([
    ['2026-12-20T11:00:00Z', 0],
    ['2026-12-19T12:00:00Z', 1],
    ['2026-12-08T10:00:00Z', 12],
    ['2026-12-25T00:00:00Z', 0],
  ])('counts whole days from %s as %i', (date, days) => {
    expect(daysSince(date, NOW)).toBe(days);
  });
});

describe('formatLevelSince', () => {
  it('shows the level, the day it started and how many days ago', () => {
    expect(formatLevelSince(LEVEL_ONE, NOW)).toBe(COPY.levelSince(1, '2026-12-08', 12));
  });

  it('uses the singular for one day', () => {
    expect(COPY.levelSince(1, '2026-12-19', 1)).toContain('(1 day)');
  });
});

describe('canShare', () => {
  it('allows Level 1 and above only', () => {
    expect(canShare(LEVEL_ONE)).toBe(true);
    expect(canShare({ ...LEVEL_ONE, level: 2 })).toBe(true);
    expect(canShare(LEVEL_ZERO)).toBe(false);
  });
});

describe('sortTeams', () => {
  it('sorts by project name without changing the input', () => {
    const teams = [LEVEL_ZERO, LEVEL_ONE];
    expect(sortTeams(teams).map((team) => team.projectName)).toEqual(['alpha', 'beta']);
    expect(teams[0]).toBe(LEVEL_ZERO);
  });
});

describe('toCertificate', () => {
  it('takes the names from the response and the project, and the level from the team', () => {
    expect(toCertificate(RESPONSE, LEVEL_ONE)).toEqual({
      productName: 'Acme',
      publicUrl: 'https://devlake.example.com',
      projectName: 'alpha',
      level: 1,
    });
  });
});
