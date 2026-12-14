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

import { axis, response } from '../__tests__/fixtures';
import { AXIS_STATUS } from '../constants';

import { useAxisHealth } from './use-axis-health';

const api = vi.hoisted(() => ({ getHealth: vi.fn() }));

vi.mock('@/api', () => ({ default: { insights: api } }));

const answer = (_project: string, { axis: key }: { axis: never }) => {
  if (key === 'flow') return Promise.reject(new Error('flow failed'));
  return Promise.resolve(response([axis(key)]));
};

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
});
