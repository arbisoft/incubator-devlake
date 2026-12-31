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

import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { doraRow, tokenRow } from '../__tests__/fixtures';
import { CADENCE } from '../dora-constants';
import type { Cadence } from '../types';

import { useLandingCharts } from './use-landing-charts';

const api = vi.hoisted(() => ({ runQuery: vi.fn() }));

vi.mock('@/api', () => ({ default: { insights: api } }));

const scope = {
  project: 'Demo',
  end: '2026-12-10T09:30:00Z',
  cadence: CADENCE.WEEKS_4 as Cadence,
  enabled: true,
  reload: 0,
};

const answer = (id: string) => {
  if (id === 'landing.dora_series') return Promise.resolve({ rows: [doraRow()], meta: {} });
  return Promise.resolve({ rows: [tokenRow()], meta: {} });
};

describe('useLandingCharts', () => {
  beforeEach(() => {
    api.runQuery.mockReset();
    api.runQuery.mockImplementation(answer);
  });

  it('starts neither query until the radar has settled', async () => {
    const { rerender, result } = renderHook((props) => useLandingCharts(props), {
      initialProps: { ...scope, settled: false },
    });
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(api.runQuery).not.toHaveBeenCalled();
    expect(result.current.points).toHaveLength(4);
    rerender({ ...scope, settled: true });
    await waitFor(() => expect(api.runQuery).toHaveBeenCalledTimes(2));
  });

  it('starts neither query while the tab has not been opened, even when the radar has settled', async () => {
    const { rerender } = renderHook((props) => useLandingCharts(props), {
      initialProps: { ...scope, settled: true, enabled: false },
    });
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(api.runQuery).not.toHaveBeenCalled();
    rerender({ ...scope, settled: true, enabled: true });
    await waitFor(() => expect(api.runQuery).toHaveBeenCalledTimes(2));
  });

  it('asks both queries for the same range and bucket, and fills the points from the rows', async () => {
    const { result } = renderHook(() => useLandingCharts({ ...scope, settled: true }));
    await waitFor(() => expect(result.current.doraLoaded && result.current.tokensLoaded).toBe(true));
    const params = api.runQuery.mock.calls.map(([id, project, query]) => [id, project, query]);
    expect(params).toEqual([
      ['landing.dora_series', 'Demo', { from: '2026-11-16T00:00:00Z', to: '2026-12-10T09:30:00Z', bucket: 'week' }],
      ['landing.tokens_by_model', 'Demo', { from: '2026-11-16T00:00:00Z', to: '2026-12-10T09:30:00Z', bucket: 'week' }],
    ]);
    expect(result.current.points[3]).toMatchObject({ deploys: 7, tokens: 1500 });
    expect(result.current.families).toEqual(['sonnet']);
    expect(result.current.hasRows).toBe(true);
  });

  it('asks up to the end of the chosen date, not the next local midnight', async () => {
    renderHook(() => useLandingCharts({ ...scope, settled: true, asOf: '2026-11-22', end: '2026-11-23T05:00:00Z' }));
    await waitFor(() => expect(api.runQuery).toHaveBeenCalledTimes(2));
    expect(api.runQuery.mock.calls.map(([, , query]) => query.to)).toEqual([
      '2026-11-23T00:00:00Z',
      '2026-11-23T00:00:00Z',
    ]);
  });

  it('keeps one failure apart and retries only that query', async () => {
    api.runQuery.mockImplementation((id: string) =>
      id === 'landing.tokens_by_model' ? Promise.reject(new Error('boom')) : answer(id),
    );
    const { result } = renderHook(() => useLandingCharts({ ...scope, settled: true }));
    await waitFor(() => expect(result.current.tokensError).toBeDefined());
    expect(result.current.doraError).toBeUndefined();
    expect(result.current.doraLoaded).toBe(true);
    api.runQuery.mockClear();
    act(() => result.current.retryTokens());
    await waitFor(() => expect(api.runQuery).toHaveBeenCalledTimes(1));
    expect(api.runQuery.mock.calls[0][0]).toBe('landing.tokens_by_model');
  });

  it('asks again for the new range when the cadence changes', async () => {
    const { rerender } = renderHook((props) => useLandingCharts(props), {
      initialProps: { ...scope, settled: true },
    });
    await waitFor(() => expect(api.runQuery).toHaveBeenCalledTimes(2));
    rerender({ ...scope, settled: true, cadence: CADENCE.MONTHS_4 });
    await waitFor(() => expect(api.runQuery).toHaveBeenCalledTimes(4));
    expect(api.runQuery.mock.calls[2][2]).toMatchObject({ from: '2026-09-01T00:00:00Z', bucket: 'month' });
  });
});
