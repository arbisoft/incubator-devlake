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

import { CADENCE } from '../dora-constants';

import { buildPeriods, daysCovered, daysInMonth, formatDay, formatTick, rangeFor } from './periods';

const HOUR_MS = 3_600_000;

describe('rangeFor', () => {
  it.each([
    ['4 weeks, End on a Thursday', '2026-12-10T09:30:00Z', CADENCE.WEEKS_4, '2026-11-16T00:00:00Z', 'week'],
    ['8 weeks, End at the start of a Monday', '2026-12-14T00:00:00Z', CADENCE.WEEKS_8, '2026-10-19T00:00:00Z', 'week'],
    ['weeks, End on a Sunday', '2026-12-13T23:59:59Z', CADENCE.WEEKS_4, '2026-11-16T00:00:00Z', 'week'],
    ['4 months', '2026-12-10T09:30:00Z', CADENCE.MONTHS_4, '2026-09-01T00:00:00Z', 'month'],
    ['4 months across a year', '2026-02-10T09:30:00Z', CADENCE.MONTHS_4, '2025-11-01T00:00:00Z', 'month'],
  ])('%s', (_name, end, cadence, from, bucket) => {
    expect(rangeFor(end, cadence)).toEqual({ from, to: end.slice(0, 19) + 'Z', bucket });
  });
});

describe('buildPeriods', () => {
  it('lists every Monday up to the current week and marks the last as partial', () => {
    const periods = buildPeriods('2026-12-10T09:30:00Z', CADENCE.WEEKS_4);
    expect(periods.map((period) => period.key)).toEqual(['2026-11-16', '2026-11-23', '2026-11-30', '2026-12-07']);
    expect(periods.map((period) => period.partial)).toEqual([false, false, false, true]);
    expect(periods[3].endMs).toBe(Date.parse('2026-12-10T09:30:00Z'));
    expect(periods[2].endMs).toBe(Date.parse('2026-12-07T00:00:00Z'));
  });

  it('lists month starts across a year boundary', () => {
    const periods = buildPeriods('2026-01-20T00:00:00Z', CADENCE.MONTHS_4);
    expect(periods.map((period) => period.key)).toEqual(['2025-10-01', '2025-11-01', '2025-12-01', '2026-01-01']);
    expect(periods[3].partial).toBe(true);
  });

  it('does not mark the last period partial when End closes it', () => {
    const periods = buildPeriods('2026-12-13T23:59:59Z', CADENCE.WEEKS_4);
    expect(periods[3].partial).toBe(false);
  });
});

describe('the last period', () => {
  it.each([
    ['2026-11-22', '2026-11-23T00:00:00Z', CADENCE.WEEKS_4, '2026-11-16', 168, false, '2026-11-23T00:00:00Z'],
    ['2026-11-22', '2026-11-23T05:00:00Z', CADENCE.WEEKS_4, '2026-11-16', 168, false, '2026-11-23T00:00:00Z'],
    ['2026-11-22', '2026-11-22T19:00:00Z', CADENCE.WEEKS_4, '2026-11-16', 163, true, '2026-11-22T19:00:00Z'],
    ['2026-11-23', '2026-11-23T11:00:00Z', CADENCE.WEEKS_4, '2026-11-23', 11, true, '2026-11-23T11:00:00Z'],
    ['2026-11-30', '2026-12-01T00:00:00Z', CADENCE.MONTHS_4, '2026-11-01', 720, false, '2026-12-01T00:00:00Z'],
    [undefined, '2026-11-23T00:00:00Z', CADENCE.WEEKS_4, '2026-11-16', 168, false, '2026-11-23T00:00:00Z'],
  ])('as of %s with End %s (%s)', (asOf, end, cadence, key, hours, partial, to) => {
    const [last] = buildPeriods(end, cadence, asOf).slice(-1);
    expect([last.key, (last.endMs - last.startMs) / HOUR_MS, last.partial]).toEqual([key, hours, partial]);
    expect(rangeFor(end, cadence, asOf).to).toBe(to);
  });
});

describe('daysCovered', () => {
  it.each([
    ['a whole week', '2026-12-13T23:59:59Z', CADENCE.WEEKS_4, 7],
    ['a partial month', '2026-12-10T12:00:00Z', CADENCE.MONTHS_4, 10],
  ])('%s', (_name, end, cadence, expected) => {
    const periods = buildPeriods(end, cadence);
    expect(daysCovered(periods[periods.length - 1])).toBe(expected);
  });

  it('uses the days of a closed month', () => {
    expect(daysCovered(buildPeriods('2026-12-10T12:00:00Z', CADENCE.MONTHS_4)[0])).toBe(30);
    expect(daysInMonth(Date.parse('2026-02-01T00:00:00Z'))).toBe(28);
  });
});

describe('labels', () => {
  const [first, , , last] = buildPeriods('2026-12-10T09:30:00Z', CADENCE.WEEKS_4);
  const [month] = buildPeriods('2026-12-10T09:30:00Z', CADENCE.MONTHS_4);

  it.each([
    ['a week tick', formatTick(first, '*'), '11/16'],
    ['the partial week tick', formatTick(last, '*'), '12/7*'],
    ['a month tick', formatTick(month, '*'), 'Sep 2026'],
    ['a day heading', formatDay(first.startMs), 'Mon 16 Nov 2026'],
  ])('%s', (_name, actual, expected) => {
    expect(actual).toBe(expected);
  });
});
