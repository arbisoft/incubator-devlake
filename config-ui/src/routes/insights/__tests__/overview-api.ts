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

import { vi } from 'vitest';

import type { Axis } from '@/api/insights';

import { actionRow, axis, doraRow, response, tokenRow } from './fixtures';
import { trustResponse } from './fixtures-trust';

export const api = {
  getHealth: vi.fn(),
  runQuery: vi.fn(),
  getHealthSettings: vi.fn(),
  getDataTrust: vi.fn(),
  putHealthSettings: vi.fn(),
  getTrend: vi.fn(),
};
export const access = { current: vi.fn() };

// Stands in for `@/api` in the page tests: `vi.mock('@/api', () => import('./overview-api'))`.
export default { insights: api, access };

export const answerHealth = (_project: string, { axis: key }: { axis: Axis }) =>
  Promise.resolve(response([axis(key)], { window: { end: '2026-12-10T09:30:00Z', asOf: null } }));

export const answerQuery = (id: string) => {
  const rows: Record<string, unknown[]> = {
    'landing.dora_series': [doraRow({ period: '2026-12-07' })],
    'landing.tokens_by_model': [tokenRow({ period: '2026-12-07' })],
    'landing.action_queue': [actionRow({ itemsTotal: 12, urgent: 3 })],
  };
  return Promise.resolve({ rows: rows[id] ?? [], meta: {} });
};

export const resetApi = () => {
  [...Object.values(api), access.current].forEach((mock) => mock.mockReset());
  access.current.mockResolvedValue(null);
  api.getDataTrust.mockResolvedValue(trustResponse());
  api.getHealth.mockImplementation(answerHealth);
  api.runQuery.mockImplementation(answerQuery);
  api.getHealthSettings.mockResolvedValue({ metrics: [] });
};
