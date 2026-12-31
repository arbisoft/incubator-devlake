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

import { ACTION_TYPE, type ActionItemRow, type Axis } from '@/api/insights';

import { ACTION_LABEL, HOURS_PER_DAY } from '../constants';

import { formatCount, formatShare } from './format';

const URGENT_SEVERITY = 1;

export const actionLabel = (row: Pick<ActionItemRow, 'type'>): string => ACTION_LABEL[row.type];

const days = (hours: number | null) => (hours === null ? null : hours / HOURS_PER_DAY);

// Detail lines are built from the row's numbers; each wording follows the SQL column it reads.
export const actionDetail = (row: ActionItemRow): string => {
  const { hours, lines, failed, total, share, ageDays, owner, severity } = row;
  switch (row.type) {
    case ACTION_TYPE.PR_AWAITING_REVIEW:
      return `${formatCount(hours)}h unreviewed, ${formatCount(lines)} lines`;
    case ACTION_TYPE.AGING_WORK_ITEM:
      return `${formatCount(ageDays)}d open, ${formatCount(days(hours))}d untouched`;
    case ACTION_TYPE.FAILING_PIPELINE:
      return `${formatCount(failed)} of ${formatCount(total)} runs failed (${formatShare(share)})`;
    case ACTION_TYPE.MERGED_WITHOUT_REVIEW:
      return `${formatCount(lines)} lines, no review`;
    case ACTION_TYPE.MERGED_WITH_RED_CI:
      return `Merged while CI was failing${severity === URGENT_SEVERITY ? '; already deployed' : ''}`;
    case ACTION_TYPE.AI_PR_REWORKED:
      return `AI-assisted; ${formatShare(share)} of its commits came after the first review`;
    case ACTION_TYPE.DOMINANT_AUTHOR:
      return `${owner} wrote ${formatShare(share)} of ${formatCount(total)} commits`;
    case ACTION_TYPE.OPEN_FAILED_DEPLOYMENT:
      return `Failed ${formatCount(hours)}h ago`;
    case ACTION_TYPE.RECOVERED_FAILED_DEPLOYMENT:
      return `${formatCount(failed)} failures; worst recovery ${formatCount(hours)}h`;
    case ACTION_TYPE.AI_PR_FAILED_DEPLOYMENT:
      return 'AI-assisted; shipped in a failed deployment';
  }
};

export const severityLabel = (severity: number): string =>
  severity === URGENT_SEVERITY ? `Severity ${severity}, urgent` : `Severity ${severity}`;

const COUNT_KEY: Record<Axis, keyof ActionItemRow | undefined> = {
  throughput: undefined,
  stability: 'stabilityCount',
  quality: 'qualityCount',
  ci_health: 'ciHealthCount',
  flow: 'flowCount',
  predictability: undefined,
  sustainability: undefined,
  ai_leverage: 'aiLeverageCount',
};

export const axisItemCount = (row: ActionItemRow | undefined, axis: Axis): number | null => {
  const key = COUNT_KEY[axis];
  const value = row && key ? row[key] : null;
  return typeof value === 'number' ? value : null;
};
