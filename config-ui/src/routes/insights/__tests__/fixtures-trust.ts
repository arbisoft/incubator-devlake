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
  LIVENESS,
  PART_STATE,
  type DataTrustCheckRow,
  type DataTrustResponse,
} from '@/api/insights';

import { AXIS_STATUS } from '../constants';
import type { TrustState } from '../types';

export const checkRow = (overrides: Partial<DataTrustCheckRow> = {}): DataTrustCheckRow => ({
  check: DATA_TRUST_CHECK.GIT_COMMITS_FRESHNESS,
  status: DATA_TRUST_STATUS.OK,
  value: 0.5,
  sample: 120,
  lastSeen: '2026-12-14T09:00:00Z',
  note: DATA_TRUST_NOTE.NONE,
  ...overrides,
});

const CHECKS: DataTrustCheckRow[] = [
  checkRow(),
  checkRow({ check: DATA_TRUST_CHECK.PR_DEPLOYMENT_LINK, status: DATA_TRUST_STATUS.PARTIAL, value: 0.62, sample: 40 }),
  checkRow({
    check: DATA_TRUST_CHECK.CI_QUEUE_TIME,
    status: DATA_TRUST_STATUS.MISSING,
    value: 0,
    sample: 30,
    note: DATA_TRUST_NOTE.EXPECTED_WITHOUT_AWS,
  }),
  checkRow({ check: DATA_TRUST_CHECK.SONAR_FRESHNESS, status: DATA_TRUST_STATUS.DEAD, value: null, sample: 0 }),
];

export const trustResponse = (overrides: Partial<DataTrustResponse> = {}): DataTrustResponse => ({
  project: 'Demo',
  computedAt: '2026-12-14T09:00:00Z',
  tookMs: 800,
  refreshing: false,
  window: { end: '2026-12-14T00:00:00Z', days: 90 },
  liveness: {
    state: LIVENESS.ACTIVE,
    partState: PART_STATE.OK,
    volumes: { commits: 320, prs: 41, ci: 900, deploys: 18, issues: 75, prompts: 1200 },
  },
  checks: { passing: 3, total: 4, rows: CHECKS, partState: PART_STATE.OK },
  attribution: {
    row: { byRepo: 800, byConnection: 200, attributed: 1000, orgPrompts: 1500, orgAttributed: 1100 },
    repoShare: 0.8,
    orgShare: 0.73,
    partState: PART_STATE.OK,
  },
  protection: {
    row: { directPushes: 2, mergedPrs: 40, mergedWithoutApproval: 8, meanApprovers: 1.4 },
    shareWithoutApproval: 0.2,
    partState: PART_STATE.OK,
  },
  ...overrides,
});

export const readyTrust = (data: DataTrustResponse = trustResponse()): TrustState => ({
  status: AXIS_STATUS.READY,
  data,
});
