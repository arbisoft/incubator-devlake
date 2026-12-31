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

import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { POLL_VISIBLE_MIN_MS, REFRESH_POLL_MS } from '../trust-constants';

import { useRefreshingPoll } from './use-refreshing-poll';

type Reply = { refreshing: boolean; at: number };

const setVisibility = (state: DocumentVisibilityState) => {
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: state });
  document.dispatchEvent(new Event('visibilitychange'));
};

const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

describe('useRefreshingPoll', () => {
  let calls = 0;
  const fetch = vi.fn((_signal: AbortSignal) => {
    calls += 1;
    return Promise.resolve<Reply>({ refreshing: calls < 3, at: calls });
  });

  beforeEach(() => {
    vi.useFakeTimers();
    calls = 0;
    fetch.mockClear();
    setVisibility('visible');
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('does not poll while nothing is refreshing', async () => {
    renderHook(() => useRefreshingPoll(false, fetch, 'a'));
    await advance(REFRESH_POLL_MS * 3);
    expect(fetch).not.toHaveBeenCalled();
  });

  it('polls every minute while refreshing and returns the latest answer', async () => {
    const { result } = renderHook(() => useRefreshingPoll(true, fetch, 'a'));
    expect(result.current).toBeUndefined();
    await advance(REFRESH_POLL_MS);
    expect(fetch).toHaveBeenCalledTimes(1);
    expect(result.current?.at).toBe(1);
    await advance(REFRESH_POLL_MS);
    expect(result.current?.at).toBe(2);
  });

  it('stops once an answer says it is no longer refreshing', async () => {
    const { result } = renderHook(() => useRefreshingPoll(true, fetch, 'a'));
    for (let minute = 0; minute < 5; minute += 1) await advance(REFRESH_POLL_MS);
    expect(fetch).toHaveBeenCalledTimes(3);
    expect(result.current).toEqual({ refreshing: false, at: 3 });
  });

  it('forgets the polled answer and starts again when the inputs change', async () => {
    const { result, rerender } = renderHook(({ key }) => useRefreshingPoll(true, fetch, key), {
      initialProps: { key: 'a' },
    });
    await advance(REFRESH_POLL_MS);
    expect(result.current?.at).toBe(1);
    rerender({ key: 'b' });
    expect(result.current).toBeUndefined();
    await advance(REFRESH_POLL_MS);
    expect(fetch).toHaveBeenCalledTimes(2);
    expect(result.current?.at).toBe(2);
  });

  it('skips a tick while the page is hidden', async () => {
    renderHook(() => useRefreshingPoll(true, fetch, 'a'));
    setVisibility('hidden');
    await advance(REFRESH_POLL_MS * 2);
    expect(fetch).not.toHaveBeenCalled();
  });

  it('polls once on return when the last poll is old enough, and not when it is recent', async () => {
    renderHook(() => useRefreshingPoll(true, fetch, 'a'));
    setVisibility('hidden');
    await advance(POLL_VISIBLE_MIN_MS + 1);
    setVisibility('visible');
    await advance(0);
    expect(fetch).toHaveBeenCalledTimes(1);
    setVisibility('hidden');
    setVisibility('visible');
    await advance(0);
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it('keeps going after a failed poll', async () => {
    fetch.mockRejectedValueOnce(new Error('down'));
    const { result } = renderHook(() => useRefreshingPoll(true, fetch, 'a'));
    await advance(REFRESH_POLL_MS);
    expect(result.current).toBeUndefined();
    await advance(REFRESH_POLL_MS);
    expect(fetch).toHaveBeenCalledTimes(2);
    expect(result.current?.at).toBe(1);
  });
});
