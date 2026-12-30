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

import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Axis } from '@/api/insights';
import { PATHS } from '@/config';
import { echarts } from '@/ui/echart/registry';

import { COPY } from '../constants';
import { SCORING_COPY } from '../scoring/scoring-copy';
import { REFRESH_POLL_MS } from '../trust-constants';

import { axis, response, trend, trendPoint } from './fixtures';
import { settingsResponse } from './fixtures-scoring';
import { access, answerQuery, api, open, resetApi } from './overview-setup';

vi.mock('echarts/core', async () => (await import('./echarts-stub')).echartsStub());
vi.mock('@/api', () => import('./overview-api'));

describe('ProjectOverview with failed reads', () => {
  beforeEach(resetApi);

  it('does not report zero deployments for a period when the DORA query failed', async () => {
    api.runQuery.mockImplementation((id: string) => {
      if (id === 'landing.dora_series') return Promise.reject(new Error('boom'));
      return id === 'landing.period_prs' ? new Promise(() => undefined) : answerQuery(id);
    });
    open(PATHS.OVERVIEW_DELIVERY());
    fireEvent.click(await screen.findByRole('button', { name: 'Open week of 7 Dec 2026', hidden: true }));
    const drawer = within(await screen.findByRole('dialog'));
    const TILES_COPY = COPY.dora.period.tiles;
    expect(drawer.getByText(TILES_COPY.deployments(COPY.emptyValue))).toBeTruthy();
    expect(drawer.queryByText(TILES_COPY.deployments('0'))).toBeNull();
  });

  it('ignores a date in the URL that is not a real day', async () => {
    open(`${PATHS.OVERVIEW()}?asOf=foo`);
    await waitFor(() => expect(api.getHealth).toHaveBeenCalledTimes(8));
    expect(api.getHealth.mock.calls[0][1]).toMatchObject({ asOf: undefined });
  });
});

const queueRequests = () => api.runQuery.mock.calls.filter(([id]) => id === 'landing.action_queue').length;
const queueTile = async () => (await screen.findByText(COPY.kpi.queue.urgent(3))).closest('button')!;
const redraws = () =>
  vi.mocked(echarts.init).mock.results.reduce((n, { value }) => n + vi.mocked(value.setOption).mock.calls.length, 0);

const openThroughput = async () => {
  const [name] = await screen.findAllByRole('button', { name: /^Open Throughput:/i, hidden: true });
  await waitFor(() => expect((name as HTMLButtonElement).disabled).toBe(false));
  fireEvent.click(name);
  return within(await screen.findByRole('dialog'));
};

describe('ProjectOverview refreshes', () => {
  beforeEach(resetApi);
  afterEach(() => {
    vi.useRealTimers();
  });

  it('asks for the queue once more when a pipeline run ends, keeping the count meanwhile', async () => {
    let refreshing = true;
    api.getHealth.mockImplementation((_project: string, { axis: key }: { axis: Axis }) =>
      Promise.resolve(response([axis(key)], { refreshing })),
    );
    vi.useFakeTimers({ shouldAdvanceTime: true });
    open();
    await queueTile();
    expect(queueRequests()).toBe(1);
    api.runQuery.mockImplementation(() => new Promise(() => undefined));
    refreshing = false;
    await act(() => vi.advanceTimersByTimeAsync(REFRESH_POLL_MS));
    await waitFor(() => expect(queueRequests()).toBe(2));
    expect(screen.getByText(COPY.kpi.queue.urgent(3))).toBeTruthy();
    await act(() => vi.advanceTimersByTimeAsync(REFRESH_POLL_MS));
    expect(queueRequests()).toBe(2);
  });

  it('does not redraw the radar when a drawer opens', async () => {
    open();
    const tile = await queueTile();
    await screen.findByRole('button', { name: 'Data Trust: 3/4 checks' });
    const before = redraws();
    expect(before).toBeGreaterThan(0);
    fireEvent.click(tile);
    expect(await screen.findByText('12 open items (3 urgent)')).toBeTruthy();
    expect(redraws()).toBe(before);
  });

  it('asks for the trend again after a scoring save', async () => {
    access.current.mockResolvedValue({ enabled: true, role: 'customer_admin' });
    api.getHealthSettings.mockResolvedValue(settingsResponse());
    api.putHealthSettings.mockResolvedValue(settingsResponse());
    api.getTrend.mockResolvedValue(trend([trendPoint()]));
    open();
    const drawer = await openThroughput();
    fireEvent.click(drawer.getByRole('tab', { name: COPY.drawer.tabs.trend }));
    await waitFor(() => expect(api.getTrend).toHaveBeenCalledTimes(1));
    fireEvent.click(await drawer.findByRole('button', { name: /^Edit the weight of/ }));
    fireEvent.change(drawer.getByRole('spinbutton', { name: SCORING_COPY.axisWeight.field }), {
      target: { value: '2' },
    });
    fireEvent.click(drawer.getByRole('button', { name: SCORING_COPY.save }));
    await waitFor(() => expect(api.getTrend).toHaveBeenCalledTimes(2));
  });

  it.each([
    ['Retry', SCORING_COPY.loadFailed.retry],
    ['the page Reload', COPY.reload],
  ])('asks for failed scoring settings again on %s', async (_way, name) => {
    api.getHealthSettings.mockRejectedValueOnce(new Error('boom')).mockResolvedValue(settingsResponse());
    open();
    const drawer = await openThroughput();
    expect(await drawer.findByText(SCORING_COPY.loadFailed.title)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name, hidden: true }));
    await waitFor(() => expect(api.getHealthSettings).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.queryByText(SCORING_COPY.loadFailed.title)).toBeNull());
  });
});
