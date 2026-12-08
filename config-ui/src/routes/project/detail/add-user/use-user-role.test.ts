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

import API from '@/api';

import { ADD_USER_LOOKUP_DELAY_MS } from '../constants';

import { useUserRole } from './use-user-role';

vi.mock('@/api', () => ({ default: { project: { userRole: vi.fn() } } }));

const userRole = vi.mocked(API.project.userRole);
const ANSWER = { email: 'a@b.com', exists: true, role: 'editor', blocked: false } as const;

const settle = () => act(async () => vi.advanceTimersByTimeAsync(ADD_USER_LOOKUP_DELAY_MS));

describe('useUserRole', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    userRole.mockReset();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('looks up the lower-case email once the person stops typing', async () => {
    userRole.mockResolvedValue(ANSWER);
    const { result, rerender } = renderHook(({ email }) => useUserRole('P', email, true), {
      initialProps: { email: 'A@' },
    });
    rerender({ email: ' A@B.com ' });

    expect(result.current.pending).toBe(true);
    await settle();

    expect(userRole).toHaveBeenCalledTimes(1);
    expect(userRole).toHaveBeenCalledWith('P', 'a@b.com', expect.any(AbortSignal));
    expect(result.current).toEqual({ role: ANSWER, failed: false, pending: false });
  });

  it('does nothing while the email is not valid', async () => {
    const { result } = renderHook(() => useUserRole('P', 'nope', false));
    await settle();

    expect(userRole).not.toHaveBeenCalled();
    expect(result.current).toEqual({ role: undefined, failed: false, pending: false });
  });

  it('never shows the answer for one email under another', async () => {
    userRole.mockResolvedValue(ANSWER);
    const { result, rerender } = renderHook(({ email }) => useUserRole('P', email, true), {
      initialProps: { email: 'a@b.com' },
    });
    await settle();
    rerender({ email: 'c@d.com' });

    expect(result.current.role).toBeUndefined();
    expect(result.current.pending).toBe(true);
  });

  it('reports a failed lookup so the person can still add the user', async () => {
    userRole.mockRejectedValue(new Error('offline'));
    const { result } = renderHook(() => useUserRole('P', 'a@b.com', true));
    await settle();

    expect(result.current).toEqual({ role: undefined, failed: true, pending: false });
  });
});
