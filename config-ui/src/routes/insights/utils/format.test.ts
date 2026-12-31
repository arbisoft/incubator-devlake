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

import {
  formatBand,
  formatCount,
  formatCoverage,
  formatDaysTitle,
  formatRatioTimes,
  formatScore,
  formatShare,
  formatSigned,
  formatTokens,
  formatValue,
} from './format';

describe('formatValue', () => {
  it.each([
    [0.046, 'ratio', '4.6%'],
    [0.46, 'ratio', '46%'],
    [0.1, 'ratio', '10%'],
    [12.34, 'percent', '12.3%'],
    [31.4, 'hours', '31h'],
    [4.5, 'hours', '4.5h'],
    [10, 'hours', '10h'],
    [12345.67, 'minutes', '12,345.7'],
    [3, 'days', '3'],
    [7, 'count', '7'],
    [9, 'items', '9'],
    [1200, 'lines', '1,200'],
    [88.25, 'lines/deploy', '88.3'],
    [0.9, 'deploys/day', '0.90'],
    [11.04, 'per 100 PRs', '11.0'],
    [12.4, 'USD', '$12.40'],
    [13200, 'USD', '$13.2K'],
    [10000, 'USD', '$10,000.00'],
    [0.456, 'bugs/1k lines', '0.46'],
    [170_000_000, 'tokens', '170M'],
    [1_020_000_000, 'tokens', '1.02B'],
    [2400, 'tokens', '2K'],
    [3.14159, 'unknown', '3.1'],
    [null, 'hours', '—'],
    [undefined, 'ratio', '—'],
  ])('formats %s as %s -> %s', (value, unit, expected) => {
    expect(formatValue(value, unit)).toBe(expected);
  });
});

describe('formatTokens', () => {
  it.each([
    [999, '999'],
    [1500, '2K'],
    [2_000_000, '2M'],
    [1_450_000, '1.45M'],
    [3_500_000_000, '3.50B'],
  ])('formats %s as %s', (value, expected) => {
    expect(formatTokens(value)).toBe(expected);
  });
});

describe('formatDaysTitle', () => {
  it.each([
    [72, 'hours', '3.0 days'],
    [100, 'hours', '4.2 days'],
    [71.9, 'hours', undefined],
    [100, 'minutes', undefined],
    [null, 'hours', undefined],
  ])('titles %s %s as %s', (value, unit, expected) => {
    expect(formatDaysTitle(value, unit)).toBe(expected);
  });
});

describe('score helpers', () => {
  it.each([
    [formatScore(95.44), '95.4'],
    [formatScore(null), '—'],
    [formatSigned(3.2), '+3.2'],
    [formatSigned(-1.25), '-1.3'],
    [formatSigned(0), '+0.0'],
    [formatSigned(null), '—'],
    [formatSigned(4, 0), '+4'],
    [formatCoverage(1), '100%'],
    [formatCoverage(0.294), '29%'],
    [formatRatioTimes(0.768), '0.77×'],
    [formatRatioTimes(null), '—'],
    [formatCount(1234.56), '1,234.6'],
    [formatCount(null), '—'],
    [formatShare(0.256), '26%'],
    [formatShare(null), '—'],
    [formatBand('high'), 'High'],
    [formatBand(null), '—'],
  ])('%s', (actual, expected) => {
    expect(actual).toBe(expected);
  });
});
