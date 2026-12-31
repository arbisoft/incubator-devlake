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
  DATA_TRUST_CHECK,
  DATA_TRUST_NOTE,
  DATA_TRUST_STATUS,
  PART_STATE,
  type DataTrustCheckRow,
  LIVENESS,
  type DataTrustResponse,
  type Liveness,
  type PartState,
} from '@/api/insights';
import { STATUS_TONE, VERDICT_TONE, type StatusTone, type VerdictTone } from '@/ui';

import { AXIS_STATUS, HOURS_PER_DAY } from '../constants';
import { TRUST_WARNING_SHARE } from '../trust-constants';
import { TRUST_COPY } from '../trust-copy';
import type { TrustState } from '../types';

import { formatCount, formatFixed, formatShare } from './format';

const DETAIL_COPY = TRUST_COPY.detail;

export type Chip = { label: string; tone: StatusTone };

export const checkLabel = (row: Pick<DataTrustCheckRow, 'check'>): string => TRUST_COPY.checkLabel[row.check];

const expectedMissing = (row: DataTrustCheckRow) =>
  row.status === DATA_TRUST_STATUS.MISSING && row.note === DATA_TRUST_NOTE.EXPECTED_WITHOUT_AWS;

const partFailed = (
  row: DataTrustCheckRow,
): row is DataTrustCheckRow & { partState: Exclude<PartState, typeof PART_STATE.OK> } =>
  row.partState !== undefined && row.partState !== PART_STATE.OK;

const isPassing = (row: DataTrustCheckRow): boolean =>
  !partFailed(row) && (row.status === DATA_TRUST_STATUS.OK || expectedMissing(row));

export const checkChip = (row: DataTrustCheckRow): Chip => {
  const STATUS_COPY = TRUST_COPY.status;
  if (partFailed(row)) return { label: TRUST_COPY.suppressed.state[row.partState], tone: STATUS_TONE.NEUTRAL };
  if (expectedMissing(row)) return { label: STATUS_COPY.notExpected, tone: STATUS_TONE.NEUTRAL };
  switch (row.status) {
    case DATA_TRUST_STATUS.OK:
      return { label: STATUS_COPY.ok, tone: STATUS_TONE.SUCCESS };
    case DATA_TRUST_STATUS.PARTIAL:
      return { label: STATUS_COPY.partial, tone: STATUS_TONE.WARNING };
    case DATA_TRUST_STATUS.STALE:
      return { label: STATUS_COPY.stale, tone: STATUS_TONE.WARNING };
    case DATA_TRUST_STATUS.MISSING:
      return { label: STATUS_COPY.missing, tone: STATUS_TONE.ERROR };
    case DATA_TRUST_STATUS.DEAD:
      return { label: STATUS_COPY.dead, tone: STATUS_TONE.ERROR };
  }
};

// Freshness values are days since the last record; below one day they read in hours.
const age = (days: number): string =>
  days < 1 ? DETAIL_COPY.age.hours(formatFixed(days * HOURS_PER_DAY, 0)) : DETAIL_COPY.age.days(formatCount(days));

export const checkDetail = (row: DataTrustCheckRow): string => {
  if (partFailed(row)) return row.partState === PART_STATE.TIMED_OUT ? TRUST_COPY.partTimedOut : TRUST_COPY.partError;
  const { value, sample } = row;
  if (value === null) return DETAIL_COPY.none;
  const count = formatCount(sample);
  const pct = formatShare(value);
  switch (row.check) {
    case DATA_TRUST_CHECK.GIT_COMMITS_FRESHNESS:
      return DETAIL_COPY.lastCommit(age(value));
    case DATA_TRUST_CHECK.PULL_REQUESTS_FRESHNESS:
      return DETAIL_COPY.lastPr(age(value));
    case DATA_TRUST_CHECK.ISSUE_CHANGELOGS_PRESENT:
      return DETAIL_COPY.changelogs(pct, count);
    case DATA_TRUST_CHECK.PR_DEPLOYMENT_LINK:
      return DETAIL_COPY.prLink(pct, count);
    case DATA_TRUST_CHECK.CLAUDE_IDENTITY_JOIN:
      return DETAIL_COPY.identity(pct, count);
    case DATA_TRUST_CHECK.CI_QUEUE_TIME:
      return expectedMissing(row) ? DETAIL_COPY.queueExpected : DETAIL_COPY.queueTime(pct, count);
    case DATA_TRUST_CHECK.OTEL_REPO_ATTRIBUTION:
      return DETAIL_COPY.otelRepo(pct, count);
    case DATA_TRUST_CHECK.CLAUDE_EVENTS_LANDED:
      return DETAIL_COPY.lastEvent(age(value), count);
    case DATA_TRUST_CHECK.REPO_SCOPE_COVERAGE:
      return DETAIL_COPY.repoScope(formatFixed(value * sample, 0), count);
    case DATA_TRUST_CHECK.SONAR_FRESHNESS:
      return DETAIL_COPY.lastAnalysis(age(value));
    case DATA_TRUST_CHECK.PRODUCTION_DEPLOYMENTS:
      return DETAIL_COPY.prodDeploys(formatCount(value));
    case DATA_TRUST_CHECK.CI_ON_PR_COMMITS:
      return DETAIL_COPY.ciOnPrs(pct, count);
    case DATA_TRUST_CHECK.REVIEW_DATA:
      return DETAIL_COPY.reviewData(pct, count);
  }
};

// Rows that are not passing come first; each group keeps the backend order.
export const sortChecks = (rows: DataTrustCheckRow[]): DataTrustCheckRow[] => [
  ...rows.filter((row) => !isPassing(row)),
  ...rows.filter(isPassing),
];

export const trustPill = (state: TrustState): Chip => {
  const PILL_COPY = TRUST_COPY.pill;
  if (state.status === AXIS_STATUS.PENDING) return { label: PILL_COPY.loading, tone: STATUS_TONE.NEUTRAL };
  if (state.status === AXIS_STATUS.FAILED) return { label: PILL_COPY.unavailable, tone: STATUS_TONE.NEUTRAL };
  const { checks } = state.data;
  if (checks.partState !== PART_STATE.OK || checks.total === 0) {
    return { label: PILL_COPY.unavailable, tone: STATUS_TONE.NEUTRAL };
  }
  if (checks.passing >= checks.total)
    return { label: PILL_COPY.allOk(checks.passing, checks.total), tone: STATUS_TONE.SUCCESS };
  const tone = checks.passing / checks.total >= TRUST_WARNING_SHARE ? STATUS_TONE.WARNING : STATUS_TONE.ERROR;
  return { label: PILL_COPY.checks(checks.passing, checks.total), tone };
};

export const trustRefreshingSince = (data: DataTrustResponse | undefined): string | undefined =>
  data?.refreshing ? data.computedAt : undefined;

export const livenessTone = (state: Liveness): VerdictTone => {
  if (state === LIVENESS.ACTIVE) return VERDICT_TONE.SUCCESS;
  if (state === LIVENESS.DORMANT) return VERDICT_TONE.ERROR;
  return state === LIVENESS.UNKNOWN ? VERDICT_TONE.NEUTRAL : VERDICT_TONE.WARNING;
};
