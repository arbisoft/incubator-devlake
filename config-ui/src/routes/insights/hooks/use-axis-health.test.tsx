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
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { axis, response } from '../__tests__/fixtures';
import { AXIS_STATUS } from '../constants';
import { REFRESH_POLL_MS } from '../trust-constants';

import { useAxisHealth } from './use-axis-health';

const api = vi.hoisted(() => ({ getHealth: vi.fn() }));

vi.mock('@/api', () => ({ default: { insights: api } }));

const answer = (_project: string, { axis: key }: { axis: never }) => {
  if (key === 'flow') return Promise.reject(new Error('flow failed'));
  return Promise.resolve(response([axis(key)]));
};

const SETTLE_MS = 50;

describe('useAxisHealth', () => {
  beforeEach(() => {
    api.getHealth.mockReset();
    api.getHealth.mockImplementation(answer);
  });

  it('requests the eight axes in radar order and reports each state', async () => {
    const { result } = renderHook(() => useAxisHealth('Demo', undefined, 0));
    await waitFor(() => expect(api.getHealth).toHaveBeenCalledTimes(8));
    expect(api.getHealth.mock.calls.map(([, { axis: key }]) => key)).toEqual([
      'throughput',
      'stability',
      'quality',
      'ci_health',
      'flow',
      'predictability',
      'sustainability',
      'ai_leverage',
    ]);
    await waitFor(() => expect(result.current.states.flow.status).toBe(AXIS_STATUS.FAILED));
    expect(result.current.states.quality.status).toBe(AXIS_STATUS.READY);
  });

  it('retries only the failed axes', async () => {
    const { result } = renderHook(() => useAxisHealth('Demo', undefined, 0));
    await waitFor(() => expect(result.current.states.flow.status).toBe(AXIS_STATUS.FAILED));
    api.getHealth.mockClear();
    act(() => result.current.retryAxes(['flow']));
    await waitFor(() => expect(api.getHealth).toHaveBeenCalledTimes(1));
    expect(api.getHealth.mock.calls[0][1]).toMatchObject({ axis: 'flow' });
  });

  it('asks again for every axis when the end date changes', async () => {
    const { rerender } = renderHook(({ asOf }) => useAxisHealth('Demo', asOf, 0), {
      initialProps: { asOf: undefined as string | undefined },
    });
    await waitFor(() => expect(api.getHealth).toHaveBeenCalledTimes(8));
    rerender({ asOf: '2026-12-03' });
    await waitFor(() => expect(api.getHealth).toHaveBeenCalledTimes(16));
    expect(api.getHealth.mock.calls[8][1]).toMatchObject({ asOf: '2026-12-03' });
  });

  it('keeps the last answer on screen while a reload is in flight, but not for another end date', async () => {
    const { result, rerender } = renderHook(({ asOf, reload }) => useAxisHealth('Demo', asOf, reload), {
      initialProps: { asOf: undefined as string | undefined, reload: 0 },
    });
    await waitFor(() => expect(result.current.states.quality.status).toBe(AXIS_STATUS.READY));
    api.getHealth.mockImplementation(() => new Promise(() => undefined));
    rerender({ asOf: undefined, reload: 1 });
    await waitFor(() => expect(api.getHealth).toHaveBeenCalledTimes(16));
    expect(result.current.states.quality.status).toBe(AXIS_STATUS.READY);
    rerender({ asOf: '2026-12-03', reload: 1 });
    await waitFor(() => expect(result.current.states.quality.status).toBe(AXIS_STATUS.PENDING));
  });

  describe('while a response is refreshing', () => {
    afterEach(() => {
      vi.useRealTimers();
    });

    it('polls that axis silently every minute and swaps in the finished answer', async () => {
      vi.useFakeTimers();
      api.getHealth.mockImplementation((_project: string, { axis: key }: { axis: never }) =>
        Promise.resolve(response([axis(key)], { refreshing: key === 'flow', computedAt: '2026-12-14T09:00:00Z' })),
      );
      const { result } = renderHook(() => useAxisHealth('Demo', undefined, 0));
      await act(() => vi.advanceTimersByTimeAsync(SETTLE_MS));
      const before = result.current.states.flow;
      expect(before.status === AXIS_STATUS.READY && before.response.refreshing).toBe(true);
      api.getHealth.mockClear();
      api.getHealth.mockImplementation((_project: string, { axis: key }: { axis: never }) =>
        Promise.resolve(response([axis(key)], { refreshing: false, computedAt: '2026-12-14T09:05:00Z' })),
      );
      await act(() => vi.advanceTimersByTimeAsync(REFRESH_POLL_MS));
      expect(api.getHealth).toHaveBeenCalledTimes(1);
      expect(api.getHealth.mock.calls[0][1]).toMatchObject({ axis: 'flow' });
      const after = result.current.states.flow;
      expect(after.status === AXIS_STATUS.READY && after.response.computedAt).toBe('2026-12-14T09:05:00Z');
      await act(() => vi.advanceTimersByTimeAsync(REFRESH_POLL_MS * 2));
      expect(api.getHealth).toHaveBeenCalledTimes(1);
    });
  });
});
