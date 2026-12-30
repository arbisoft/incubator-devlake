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

import {
  BUCKET,
  CADENCE_SPEC,
  DAY_MS,
  ISO_DATE_LENGTH,
  MONDAY_SHIFT,
  MONTHS_LONG,
  MONTHS_SHORT,
  RFC3339_LENGTH,
  WEEKDAYS,
  WEEK_DAYS,
} from '../dora-constants';
import type { Bucket, Cadence } from '../types';

const SECOND_MS = 1000;

export type Period = {
  key: string;
  bucket: Bucket;
  startMs: number;
  endMs: number;
  nextStartMs: number;
  partial: boolean;
};

const utc = (year: number, month: number, day: number) => Date.UTC(year, month, day);

export const toRfc3339 = (ms: number): string => `${new Date(ms).toISOString().slice(0, RFC3339_LENGTH)}Z`;
const toKey = (ms: number): string => new Date(ms).toISOString().slice(0, ISO_DATE_LENGTH);

const mondayOf = (ms: number): number => {
  const date = new Date(ms);
  const sinceMonday = (date.getUTCDay() + MONDAY_SHIFT) % WEEK_DAYS;
  return utc(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate() - sinceMonday);
};

const monthStart = (ms: number, offset: number): number => {
  const date = new Date(ms);
  return utc(date.getUTCFullYear(), date.getUTCMonth() + offset, 1);
};

// The day the last period must contain: the chosen date, else the moment just before End.
const anchorOf = (endMs: number, asOf: string | undefined) => (asOf ? Date.parse(asOf) : endMs - 1);

// Start of the index-th period, counted from the first of the range.
const startOf = (anchorMs: number, bucket: Bucket, count: number, index: number): number => {
  const back = count - 1 - index;
  return bucket === BUCKET.WEEK ? mondayOf(anchorMs) - back * WEEK_DAYS * DAY_MS : monthStart(anchorMs, -back);
};

export const buildPeriods = (end: string, cadence: Cadence, asOf?: string): Period[] => {
  const { bucket, count } = CADENCE_SPEC[cadence];
  const endMs = Date.parse(end);
  const anchorMs = anchorOf(endMs, asOf);
  return Array.from({ length: count }, (_, index) => {
    const startMs = startOf(anchorMs, bucket, count, index);
    const last = index === count - 1;
    const nextStartMs = bucket === BUCKET.WEEK ? startMs + WEEK_DAYS * DAY_MS : monthStart(startMs, 1);
    return {
      key: toKey(startMs),
      bucket,
      startMs,
      endMs: Math.min(nextStartMs, endMs),
      nextStartMs,
      partial: last && endMs < nextStartMs - SECOND_MS,
    };
  });
};

// The query range for a cadence: from the first period start to the end of the last.
export const rangeFor = (end: string, cadence: Cadence, asOf?: string) => {
  const periods = buildPeriods(end, cadence, asOf);
  const [first] = periods;
  return { from: toRfc3339(first.startMs), to: toRfc3339(periods[periods.length - 1].endMs), bucket: first.bucket };
};

export const daysInMonth = (startMs: number): number => {
  const date = new Date(startMs);
  return new Date(utc(date.getUTCFullYear(), date.getUTCMonth() + 1, 0)).getUTCDate();
};

// Days the period has run: the whole month or week, or only up to End for the partial one.
export const daysCovered = (period: Period): number => {
  if (period.partial) return Math.max(1, Math.ceil((period.endMs - period.startMs) / DAY_MS));
  return period.bucket === BUCKET.MONTH ? daysInMonth(period.startMs) : WEEK_DAYS;
};

const day = (ms: number) => new Date(ms).getUTCDate();
const month = (ms: number) => new Date(ms).getUTCMonth();
const year = (ms: number) => new Date(ms).getUTCFullYear();

// 'Mon 16 Nov 2026'
export const formatDay = (ms: number): string =>
  `${WEEKDAYS[new Date(ms).getUTCDay()]} ${day(ms)} ${MONTHS_SHORT[month(ms)]} ${year(ms)}`;

// '16 Nov 2026'
export const formatShortDay = (ms: number): string => `${day(ms)} ${MONTHS_SHORT[month(ms)]} ${year(ms)}`;

const formatMonthShort = (ms: number): string => `${MONTHS_SHORT[month(ms)]} ${year(ms)}`;
export const formatMonthLong = (ms: number): string => `${MONTHS_LONG[month(ms)]} ${year(ms)}`;

// The x-axis tick: '11/16' for a week, 'Nov 2026' for a month; the partial period ends in an asterisk.
export const formatTick = (period: Period, partialMark: string): string => {
  const text =
    period.bucket === BUCKET.MONTH
      ? formatMonthShort(period.startMs)
      : `${month(period.startMs) + 1}/${day(period.startMs)}`;
  return period.partial ? `${text}${partialMark}` : text;
};

export const formatPeriodHeading = (period: Period): string =>
  period.bucket === BUCKET.MONTH ? formatMonthShort(period.startMs) : formatDay(period.startMs);
