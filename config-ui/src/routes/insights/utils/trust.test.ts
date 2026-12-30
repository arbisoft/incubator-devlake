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
  DATA_TRUST_CHECK,
  DATA_TRUST_NOTE,
  DATA_TRUST_STATUS,
  type DataTrustStatus,
  LIVENESS,
  PART_STATE,
  type PartState,
} from '@/api/insights';
import { STATUS_TONE, VERDICT_TONE } from '@/ui';

import { checkRow, readyTrust, trustResponse } from '../__tests__/fixtures-trust';
import { AXIS_STATUS } from '../constants';
import type { TrustState } from '../types';

import { checkChip, checkDetail, livenessTone, sortChecks, trustPill } from './trust';

const { CLAUDE_EVENTS_LANDED, CI_QUEUE_TIME, GIT_COMMITS_FRESHNESS, REPO_SCOPE_COVERAGE } = DATA_TRUST_CHECK;

describe('checkDetail', () => {
  it.each([
    [{ check: GIT_COMMITS_FRESHNESS, value: 3.5 }, 'Last commit 3.5d ago'],
    [{ check: GIT_COMMITS_FRESHNESS, value: 0.25 }, 'Last commit 6h ago'],
    [{ check: DATA_TRUST_CHECK.PULL_REQUESTS_FRESHNESS, value: 2 }, 'Last PR 2d ago'],
    [
      { check: DATA_TRUST_CHECK.ISSUE_CHANGELOGS_PRESENT, value: 0.82, sample: 200 },
      '82% of 200 issues from the last 90 days have status history',
    ],
    [{ check: DATA_TRUST_CHECK.PR_DEPLOYMENT_LINK, value: 0.62, sample: 40 }, '62% of 40 PRs linked'],
    [{ check: DATA_TRUST_CHECK.CLAUDE_IDENTITY_JOIN, value: 0.9, sample: 10 }, '90% of 10 matched'],
    [{ check: CI_QUEUE_TIME, value: 0.5, sample: 30 }, '50% of 30 runs report queue time'],
    [{ check: DATA_TRUST_CHECK.OTEL_REPO_ATTRIBUTION, value: 0.71, sample: 1000 }, '71% of 1,000 prompts carry a repo'],
    [{ check: CLAUDE_EVENTS_LANDED, value: 1, sample: 5000 }, 'Last event 1d ago · 5,000 events'],
    [{ check: REPO_SCOPE_COVERAGE, value: 0.75, sample: 8 }, '6 of 8 mapped repos active'],
    [{ check: DATA_TRUST_CHECK.SONAR_FRESHNESS, value: 12 }, 'Last analysis 12d ago'],
    [{ check: DATA_TRUST_CHECK.PRODUCTION_DEPLOYMENTS, value: 12, sample: 12 }, '12 in the last 28 days'],
    [{ check: DATA_TRUST_CHECK.PRODUCTION_DEPLOYMENTS, value: 0, sample: 0 }, '0 in the last 28 days'],
    [{ check: DATA_TRUST_CHECK.CI_ON_PR_COMMITS, value: 0.85, sample: 60 }, '85% of 60 merged PRs have a CI run'],
    [{ check: DATA_TRUST_CHECK.CI_ON_PR_COMMITS, value: null, sample: 0 }, 'none found'],
    [{ check: DATA_TRUST_CHECK.REVIEW_DATA, value: 0.5, sample: 40 }, '50% of 40 merged PRs have review comments'],
    [{ check: DATA_TRUST_CHECK.REVIEW_DATA, value: null, sample: 0 }, 'none found'],
    [{ check: GIT_COMMITS_FRESHNESS, value: null }, 'none found'],
    [{ check: REPO_SCOPE_COVERAGE, value: null }, 'none found'],
  ])('writes %j as %s', (overrides, expected) => {
    expect(checkDetail(checkRow(overrides))).toBe(expected);
  });

  it('explains a queue time check that no AWS CI connection can feed', () => {
    const row = checkRow({
      check: CI_QUEUE_TIME,
      status: DATA_TRUST_STATUS.MISSING,
      value: 0,
      note: DATA_TRUST_NOTE.EXPECTED_WITHOUT_AWS,
    });
    expect(checkDetail(row)).toBe('No AWS CI connected, so none expected');
  });

  it('says a timed-out or failed check did not compute', () => {
    const base = {
      check: DATA_TRUST_CHECK.CI_ON_PR_COMMITS,
      status: '' as DataTrustStatus,
      value: null,
      sample: 0,
    } as const;
    expect(checkDetail(checkRow({ ...base, partState: PART_STATE.TIMED_OUT }))).toBe('This part timed out.');
    expect(checkDetail(checkRow({ ...base, partState: PART_STATE.ERROR }))).toBe("This part couldn't be computed.");
  });

  it('keeps the raw error text out of the detail of a failed check', () => {
    const row = checkRow({
      status: '' as DataTrustStatus,
      value: null,
      sample: 0,
      partState: PART_STATE.ERROR,
      error: 'boom',
    });
    expect(checkDetail(row)).toBe("This part couldn't be computed.");
  });
});

describe('checkChip', () => {
  it.each([
    [DATA_TRUST_STATUS.OK, DATA_TRUST_NOTE.NONE, 'OK', STATUS_TONE.SUCCESS],
    [DATA_TRUST_STATUS.PARTIAL, DATA_TRUST_NOTE.NONE, 'Partial', STATUS_TONE.WARNING],
    [DATA_TRUST_STATUS.STALE, DATA_TRUST_NOTE.NONE, 'Stale', STATUS_TONE.WARNING],
    [DATA_TRUST_STATUS.MISSING, DATA_TRUST_NOTE.NONE, 'Missing', STATUS_TONE.ERROR],
    [DATA_TRUST_STATUS.DEAD, DATA_TRUST_NOTE.NONE, 'Dead', STATUS_TONE.ERROR],
    [DATA_TRUST_STATUS.MISSING, DATA_TRUST_NOTE.EXPECTED_WITHOUT_AWS, 'Not expected', STATUS_TONE.NEUTRAL],
  ])('maps %s with note "%s" to %s', (status, note, label, tone) => {
    expect(checkChip(checkRow({ status, note }))).toEqual({ label, tone });
  });

  it.each([
    [PART_STATE.TIMED_OUT, 'Timed out'],
    [PART_STATE.ERROR, 'Error'],
  ])('shows a %s check as a neutral %s chip', (part, label) => {
    expect(checkChip(checkRow({ status: '' as DataTrustStatus, value: null, sample: 0, partState: part }))).toEqual({
      label,
      tone: STATUS_TONE.NEUTRAL,
    });
  });
});

describe('sortChecks', () => {
  it('puts failing checks first and keeps the backend order within each group', () => {
    const rows = [
      checkRow({ check: GIT_COMMITS_FRESHNESS }),
      checkRow({ check: CLAUDE_EVENTS_LANDED, status: DATA_TRUST_STATUS.STALE }),
      checkRow({ check: REPO_SCOPE_COVERAGE }),
      checkRow({ check: CI_QUEUE_TIME, status: DATA_TRUST_STATUS.DEAD }),
    ];
    expect(sortChecks(rows).map(({ check }) => check)).toEqual([
      CLAUDE_EVENTS_LANDED,
      CI_QUEUE_TIME,
      GIT_COMMITS_FRESHNESS,
      REPO_SCOPE_COVERAGE,
    ]);
  });

  it('sorts a timed-out or failed check with the not-passing group', () => {
    const failed = { status: '' as DataTrustStatus, value: null, sample: 0 } as const;
    const rows = [
      checkRow({ check: GIT_COMMITS_FRESHNESS }),
      checkRow({ check: CI_QUEUE_TIME, ...failed, partState: PART_STATE.TIMED_OUT }),
      checkRow({ check: REPO_SCOPE_COVERAGE }),
    ];
    expect(sortChecks(rows).map(({ check }) => check)).toEqual([
      CI_QUEUE_TIME,
      GIT_COMMITS_FRESHNESS,
      REPO_SCOPE_COVERAGE,
    ]);
  });
});

const checks = (passing: number, total: number, partState: PartState = PART_STATE.OK) =>
  readyTrust(trustResponse({ checks: { passing, total, rows: [], partState } }));

describe('trustPill', () => {
  it.each<[string, TrustState, string, string]>([
    ['loading', { status: AXIS_STATUS.PENDING }, 'Data Trust', STATUS_TONE.NEUTRAL],
    ['failed', { status: AXIS_STATUS.FAILED, error: new Error('x') }, 'Data Trust: unavailable', STATUS_TONE.NEUTRAL],
    ['all pass', checks(10, 10), 'Data Trust: 10/10 OK', STATUS_TONE.SUCCESS],
    ['60% pass', checks(6, 10), 'Data Trust: 6/10 checks', STATUS_TONE.WARNING],
    ['under 60%', checks(4, 10), 'Data Trust: 4/10 checks', STATUS_TONE.ERROR],
    ['part timed out', checks(0, 0, PART_STATE.TIMED_OUT), 'Data Trust: unavailable', STATUS_TONE.NEUTRAL],
    ['part errored', checks(9, 10, PART_STATE.ERROR), 'Data Trust: unavailable', STATUS_TONE.NEUTRAL],
  ])('%s', (_name, state, label, tone) => {
    expect(trustPill(state)).toEqual({ label, tone });
  });
});

describe('livenessTone', () => {
  it.each([
    [LIVENESS.ACTIVE, VERDICT_TONE.SUCCESS],
    [LIVENESS.LOW, VERDICT_TONE.WARNING],
    [LIVENESS.SHIPPING_UNTRACKED, VERDICT_TONE.WARNING],
    [LIVENESS.PLANNING_ONLY, VERDICT_TONE.WARNING],
    [LIVENESS.IN_FLIGHT_NOT_LANDING, VERDICT_TONE.WARNING],
    [LIVENESS.DORMANT, VERDICT_TONE.ERROR],
    [LIVENESS.UNKNOWN, VERDICT_TONE.NEUTRAL],
  ])('colours %s as %s', (state, tone) => {
    expect(livenessTone(state)).toBe(tone);
  });
});
