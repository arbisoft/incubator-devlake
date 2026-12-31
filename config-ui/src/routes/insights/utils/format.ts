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

import type { Band } from '@/api/insights';

import {
  BAND_LABEL,
  BILLION,
  COPY,
  DAYS_TOOLTIP_FROM_H,
  HOURS_PER_DAY,
  HOURS_WHOLE_FROM,
  MILLION,
  PERCENT,
  RATIO_WHOLE_FROM,
  THOUSAND,
  USD_THOUSANDS_FROM,
} from '../constants';

const DASH = COPY.emptyValue;
const TOKEN_DECIMALS = 2;
const MAX_DECIMALS = 1;
const TOKEN_PRECISE_BELOW = 10 * MILLION;

const grouped = (value: number, decimals: number, min = 0) =>
  value.toLocaleString('en-US', { minimumFractionDigits: min, maximumFractionDigits: decimals });

const fixed = (value: number, decimals: number) => grouped(value, decimals, decimals);

export const formatFixed = (value: number | null | undefined, decimals: number): string =>
  value === null || value === undefined ? DASH : fixed(value, decimals);

export const formatTokens = (value: number): string => {
  if (value >= BILLION) return `${fixed(value / BILLION, TOKEN_DECIMALS)}B`;
  if (value >= MILLION) return `${grouped(value / MILLION, value < TOKEN_PRECISE_BELOW ? TOKEN_DECIMALS : 0)}M`;
  if (value >= THOUSAND) return `${grouped(value / THOUSAND, 0)}K`;
  return grouped(value, 0);
};

const formatUsd = (value: number) =>
  value > USD_THOUSANDS_FROM ? `$${fixed(value / THOUSAND, MAX_DECIMALS)}K` : `$${fixed(value, TOKEN_DECIMALS)}`;

// Number formats per unit, as the health spec lists them.
export const formatValue = (value: number | null | undefined, unit: string): string => {
  if (value === null || value === undefined) return DASH;
  switch (unit) {
    case 'ratio': {
      const percent = value * PERCENT;
      return `${fixed(percent, percent >= RATIO_WHOLE_FROM ? 0 : MAX_DECIMALS)}%`;
    }
    case 'percent':
      return `${fixed(value, MAX_DECIMALS)}%`;
    case 'hours':
      return `${fixed(value, value >= HOURS_WHOLE_FROM ? 0 : MAX_DECIMALS)}h`;
    case 'deploys/day':
    case 'bugs/1k lines':
      return fixed(value, TOKEN_DECIMALS);
    case 'per 100 PRs':
      return fixed(value, MAX_DECIMALS);
    case 'USD':
      return formatUsd(value);
    case 'tokens':
      return formatTokens(value);
    default:
      return grouped(value, MAX_DECIMALS);
  }
};

export const formatDaysTitle = (value: number | null | undefined, unit: string): string | undefined =>
  unit === 'hours' && value !== null && value !== undefined && value >= DAYS_TOOLTIP_FROM_H
    ? `${fixed(value / HOURS_PER_DAY, MAX_DECIMALS)} days`
    : undefined;

export const formatScore = (score: number | null | undefined): string =>
  score === null || score === undefined ? DASH : fixed(score, MAX_DECIMALS);

export const formatSigned = (value: number | null | undefined, decimals = MAX_DECIMALS): string => {
  if (value === null || value === undefined) return DASH;
  return `${value >= 0 ? '+' : ''}${fixed(value, decimals)}`;
};

export const formatCoverage = (coverage: number): string => `${grouped(coverage * PERCENT, 0)}%`;

export const formatRatioTimes = (value: number | null | undefined): string =>
  value === null || value === undefined ? DASH : `${fixed(value, TOKEN_DECIMALS)}×`;

export const formatCount = (value: number | null | undefined): string =>
  value === null || value === undefined ? DASH : grouped(value, MAX_DECIMALS);

export const formatShare = (value: number | null | undefined): string =>
  value === null || value === undefined ? DASH : `${grouped(value * PERCENT, 0)}%`;

export const formatBand = (band: Band | null | undefined): string => (band ? BAND_LABEL[band] : DASH);
