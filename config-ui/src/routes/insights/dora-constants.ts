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

export const DORA_METRIC = {
  LEAD_TIME: 'lead_time',
  CHANGE_FAILURE: 'change_failure',
  DEPLOY_FREQ: 'deploy_freq',
  RECOVERY: 'recovery',
} as const;
export const TOKEN_MODE = { BY_MODEL: 'model', TOTAL: 'total' } as const;
export const CADENCE = { WEEKS_4: '4w', WEEKS_8: '8w', MONTHS_4: '4m' } as const;
export const DEFECT_MODE = { BOTH: 'both', PROD: 'prod', OFF: 'off' } as const;
export const BUCKET = { WEEK: 'week', MONTH: 'month' } as const;
export const MODEL_FAMILY = {
  FABLE: 'fable',
  OPUS: 'opus',
  SONNET: 'sonnet',
  HAIKU: 'haiku',
  MIXED: 'mixed',
  OTHER: 'other',
} as const;

export const DEFAULT_DORA_METRIC = DORA_METRIC.LEAD_TIME;
export const DEFAULT_TOKEN_MODE = TOKEN_MODE.BY_MODEL;
export const DEFAULT_CADENCE = CADENCE.WEEKS_4;
export const DEFAULT_DEFECT_MODE = DEFECT_MODE.BOTH;

export const CADENCE_SPEC = {
  [CADENCE.WEEKS_4]: { bucket: BUCKET.WEEK, count: 4 },
  [CADENCE.WEEKS_8]: { bucket: BUCKET.WEEK, count: 8 },
  [CADENCE.MONTHS_4]: { bucket: BUCKET.MONTH, count: 4 },
} as const;

// The health metric that carries each DORA metric's band.
export const DORA_HEALTH_KEY = {
  [DORA_METRIC.LEAD_TIME]: 'lead_time_h_p50',
  [DORA_METRIC.CHANGE_FAILURE]: 'change_failure_rate',
  [DORA_METRIC.DEPLOY_FREQ]: 'deploy_freq_per_day',
  [DORA_METRIC.RECOVERY]: 'recovery_h_p50',
} as const;

export const FAMILY_ORDER = Object.values(MODEL_FAMILY);

export const DAY_MS = 86400000;
export const WEEK_DAYS = 7;
export const MONDAY_SHIFT = 6;
export const ISO_DATE_LENGTH = 10;
export const RFC3339_LENGTH = 19;
export const DAYS_28 = 28;
export const DAYS_90 = 90;
export const PERIOD_PAGE_SIZE = 10;
export const PERCENT_CHANGE_DIGITS = 0;

export const WEEKDAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'] as const;
export const MONTHS_SHORT = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'May',
  'Jun',
  'Jul',
  'Aug',
  'Sep',
  'Oct',
  'Nov',
  'Dec',
] as const;
export const MONTHS_LONG = [
  'January',
  'February',
  'March',
  'April',
  'May',
  'June',
  'July',
  'August',
  'September',
  'October',
  'November',
  'December',
] as const;

// Which axis carries each of the five DORA drawer metrics.
export const DORA_DRAWER_METRICS = [
  { key: 'lead_time_h_p50', axis: 'throughput' },
  { key: 'deploy_freq_per_day', axis: 'throughput' },
  { key: 'recovery_h_p50', axis: 'stability' },
  { key: 'change_failure_rate', axis: 'stability' },
  { key: 'rollback_rate', axis: 'stability' },
] as const;
