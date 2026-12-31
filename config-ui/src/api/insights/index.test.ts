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

import { AxiosError, type AxiosResponse } from 'axios';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { request } from '@/utils';

import { QUERY_ID, RETRY_DELAY_MS, RETRY_JITTER_MS } from './constants';

import { getHealth, getTrend, listProjects, putProjectSettings, runQuery } from './index';

vi.mock('@/utils', () => ({ request: vi.fn() }));

const requestMock = vi.mocked(request);

const httpError = (status: number) =>
  new AxiosError('failed', String(status), undefined, undefined, { status } as AxiosResponse);

const RETRY_WAIT_MS = RETRY_DELAY_MS + RETRY_JITTER_MS;
const PROJECT = 'Team A/web';

describe('insights api', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(crypto, 'getRandomValues').mockImplementation((array) => array);
    requestMock.mockReset();
  });

  afterEach(() => {
    expect(vi.getTimerCount()).toBe(0);
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('retries once after a 503 and resolves with the second answer', async () => {
    requestMock.mockRejectedValueOnce(httpError(503)).mockResolvedValueOnce([{ name: 'a' }]);
    const result = listProjects();
    await vi.advanceTimersByTimeAsync(RETRY_WAIT_MS);
    await expect(result).resolves.toEqual([{ name: 'a' }]);
    expect(requestMock).toHaveBeenCalledTimes(2);
  });

  it('rejects when the second answer is also a 503', async () => {
    const busy = httpError(503);
    requestMock.mockRejectedValue(busy);
    const result = expect(listProjects()).rejects.toBe(busy);
    await vi.advanceTimersByTimeAsync(RETRY_WAIT_MS);
    await result;
    expect(requestMock).toHaveBeenCalledTimes(2);
  });

  it('does not retry other errors', async () => {
    const failure = httpError(500);
    requestMock.mockRejectedValue(failure);
    await expect(listProjects()).rejects.toBe(failure);
    expect(requestMock).toHaveBeenCalledTimes(1);
  });

  it('does not retry when the signal aborts during the wait', async () => {
    requestMock.mockRejectedValue(httpError(503));
    const controller = new AbortController();
    const result = expect(listProjects(controller.signal)).rejects.toBeDefined();
    await vi.advanceTimersByTimeAsync(RETRY_DELAY_MS / 2);
    controller.abort();
    await result;
    expect(requestMock).toHaveBeenCalledTimes(1);
  });

  it('does not retry PUT requests', async () => {
    const busy = httpError(503);
    requestMock.mockRejectedValue(busy);
    await expect(putProjectSettings(PROJECT, { timezone: 'UTC', productionEnvironments: [] })).rejects.toBe(busy);
    expect(requestMock).toHaveBeenCalledTimes(1);
  });

  it('sends projects as one string parameter', async () => {
    requestMock.mockResolvedValue({ rows: [], meta: {} });
    await runQuery(QUERY_ID.ACTION_QUEUE, PROJECT, { axis: 'all', limit: 20 });
    expect(requestMock.mock.calls[0][1]?.data).toEqual({
      axis: 'all',
      limit: 20,
      query: QUERY_ID.ACTION_QUEUE,
      projects: PROJECT,
    });
  });

  it('URL-encodes the project in health and trend paths', async () => {
    requestMock.mockResolvedValue({});
    await getHealth(PROJECT, { axis: 'flow' });
    await getTrend(PROJECT, 'flow', {});
    const encoded = encodeURIComponent(PROJECT);
    expect(requestMock.mock.calls[0][0]).toContain(`/health/projects/${encoded}`);
    expect(requestMock.mock.calls[1][0]).toContain(`/health/projects/${encoded}/axes/flow/trend`);
  });
});
