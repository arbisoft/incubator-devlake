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

import { fireEvent, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { PATHS } from '@/config';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY, LIVENESS_COPY } from '../constants';
import { ProjectOverview } from '../project-overview';
import { SCORING_COPY } from '../scoring/scoring-copy';
import { TRUST_COPY } from '../trust-copy';

import { actionRow, axis, doraRow, response, tokenRow } from './fixtures';
import { settingsResponse } from './fixtures-scoring';
import { trustResponse } from './fixtures-trust';

vi.mock('echarts/core', async () => (await import('./echarts-stub')).echartsStub());

const api = vi.hoisted(() => ({
  getHealth: vi.fn(),
  runQuery: vi.fn(),
  getHealthSettings: vi.fn(),
  getDataTrust: vi.fn(),
  putHealthSettings: vi.fn(),
}));
const access = vi.hoisted(() => ({ current: vi.fn() }));

vi.mock('@/api', () => ({ default: { insights: api, access } }));

const answerHealth = (_project: string, { axis: key }: { axis: never }) =>
  Promise.resolve(response([axis(key)], { window: { end: '2026-12-10T09:30:00Z', asOf: null } }));

const answerQuery = (id: string) => {
  const rows: Record<string, unknown[]> = {
    'landing.dora_series': [doraRow({ period: '2026-12-07' })],
    'landing.tokens_by_model': [tokenRow({ period: '2026-12-07' })],
    'landing.action_queue': [actionRow({ itemsTotal: 12, urgent: 3 })],
  };
  return Promise.resolve({ rows: rows[id] ?? [], meta: {} });
};

const Location = () => {
  const { pathname, search } = useLocation();
  return <span data-testid="location">{`${pathname}${search}`}</span>;
};

const open = (path: string = PATHS.OVERVIEW()) => {
  renderWithTheme(
    <MemoryRouter initialEntries={[path]}>
      <ProjectOverview projects={['Demo']} project="Demo" onProjectChange={vi.fn()} />
      <Location />
    </MemoryRouter>,
  );
};

const openDelivery = () => open(PATHS.OVERVIEW_DELIVERY());
const settleAxes = () => waitFor(() => expect(api.getHealth).toHaveBeenCalledTimes(8));

const QUERY_IDS = ['landing.action_queue', 'landing.dora_series', 'landing.tokens_by_model'];
const queriesFor = (id: string) => api.runQuery.mock.calls.filter(([queryId]) => queryId === id);

describe('ProjectOverview charts', () => {
  beforeEach(() => {
    api.getHealth.mockReset();
    api.runQuery.mockReset();
    api.getHealthSettings.mockReset();
    api.getDataTrust.mockReset();
    api.putHealthSettings.mockReset();
    access.current.mockResolvedValue(null);
    api.getDataTrust.mockResolvedValue(trustResponse());
    api.getHealth.mockImplementation(answerHealth);
    api.runQuery.mockImplementation(answerQuery);
    api.getHealthSettings.mockResolvedValue({ metrics: [] });
  });

  it('shows the KPI strip and the radar on Health and asks for neither chart query', async () => {
    open();
    expect(await screen.findByText(COPY.kpi.overall.label)).toBeTruthy();
    expect(screen.getByRole('tab', { name: 'Health' }).getAttribute('aria-selected')).toBe('true');
    await settleAxes();
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(queriesFor('landing.dora_series')).toHaveLength(0);
    expect(queriesFor('landing.tokens_by_model')).toHaveLength(0);
  });

  it('starts each chart query once when Delivery & AI opens and keeps them across tab switches', async () => {
    open();
    await settleAxes();
    fireEvent.click(screen.getByRole('tab', { name: 'Delivery & AI' }));
    await waitFor(() => expect(queriesFor('landing.dora_series')).toHaveLength(1));
    expect(queriesFor('landing.tokens_by_model')).toHaveLength(1);
    expect(queriesFor('landing.dora_series')[0][2]).toMatchObject({ to: '2026-12-10T09:30:00Z', bucket: 'week' });
    fireEvent.click(screen.getByRole('tab', { name: 'Health' }));
    fireEvent.click(screen.getByRole('tab', { name: 'Delivery & AI' }));
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(queriesFor('landing.dora_series')).toHaveLength(1);
    expect(queriesFor('landing.tokens_by_model')).toHaveLength(1);
  });

  it('starts the chart queries on Delivery & AI only after every axis has answered', async () => {
    const releases: ((value: unknown) => void)[] = [];
    api.getHealth.mockImplementation((project: string, params: { axis: never }) =>
      params.axis === 'ai_leverage' ? new Promise((resolve) => releases.push(resolve)) : answerHealth(project, params),
    );
    openDelivery();
    await settleAxes();
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(queriesFor('landing.dora_series')).toHaveLength(0);
    expect(screen.getByText(COPY.dora.card.waiting)).toBeTruthy();
    releases[0](await answerHealth('Demo', { axis: 'ai_leverage' as never }));
    await waitFor(() => expect(queriesFor('landing.dora_series')).toHaveLength(1));
    expect(queriesFor('landing.tokens_by_model')).toHaveLength(1);
  });

  it('keeps the project in the URL when switching tabs', async () => {
    open(`${PATHS.OVERVIEW()}?project=Demo`);
    fireEvent.click(await screen.findByRole('tab', { name: 'Delivery & AI' }));
    expect(screen.getByTestId('location').textContent).toBe(`${PATHS.OVERVIEW_DELIVERY()}?project=Demo`);
  });

  it('opens the DORA drawer from the lead time tile', async () => {
    open();
    const tile = await waitFor(() => {
      const found = screen.getByText(COPY.kpi.leadTime.label).closest('button');
      if (!found) throw new Error('the tile is not clickable yet');
      return found;
    });
    fireEvent.click(tile);
    expect(await screen.findByText(COPY.dora.drawer.title)).toBeTruthy();
  });

  it('opens the period drawer from the keyboard list', async () => {
    openDelivery();
    const button = await screen.findByRole('button', { name: 'Open week of 7 Dec 2026', hidden: true });
    fireEvent.click(button);
    expect(await screen.findByText('Period details · Demo')).toBeTruthy();
    expect(screen.getByText('Week of 7 Dec 2026')).toBeTruthy();
  });

  it('shows the Data Trust pill and opens the drawer from it', async () => {
    open();
    fireEvent.click(await screen.findByRole('button', { name: 'Data Trust: 3/4 checks' }));
    expect(await screen.findByText(TRUST_COPY.title)).toBeTruthy();
    expect(screen.getByText(TRUST_COPY.eyebrow('Demo'))).toBeTruthy();
    expect(screen.getByRole('table', { name: TRUST_COPY.checksLabel })).toBeTruthy();
  });

  it('asks for Data Trust only after the eight health requests, once, without an end date', async () => {
    open();
    await waitFor(() => expect(api.getDataTrust).toHaveBeenCalledTimes(1));
    expect(api.getHealth).toHaveBeenCalledTimes(8);
    expect(api.getHealth.mock.invocationCallOrder[7]).toBeLessThan(api.getDataTrust.mock.invocationCallOrder[0]);
    expect(api.getDataTrust.mock.calls[0]).toEqual(['Demo', expect.any(AbortSignal)]);
  });

  it('opens the action queue drawer from the queue tile', async () => {
    open();
    const tile = await waitFor(() => {
      const found = screen.getByText(COPY.kpi.queue.label).closest('button');
      if (!found) throw new Error('the tile is not clickable yet');
      return found;
    });
    fireEvent.click(tile);
    expect(await screen.findByText('12 open items (3 urgent)')).toBeTruthy();
    expect(screen.getByText(COPY.drawer.queueDrawer.eyebrow('Demo'))).toBeTruthy();
  });

  it('opens the Data Trust drawer from the verdict chip when nothing is active', async () => {
    api.getHealth.mockImplementation((project: string, params: { axis: never }) =>
      answerHealth(project, params).then((value) => ({ ...value, liveness: 'dormant' as const })),
    );
    open();
    const name = COPY.verdict.chipLabel(LIVENESS_COPY.dormant.tag, COPY.verdict.dormantText);
    fireEvent.click(await screen.findByRole('button', { name }));
    expect(await screen.findByText(TRUST_COPY.title)).toBeTruthy();
  });

  it('shows the refreshing banner when only Data Trust is refreshing', async () => {
    api.getDataTrust.mockResolvedValue(trustResponse({ refreshing: true }));
    open();
    expect(await screen.findByText(/A data pipeline is running for this project/)).toBeTruthy();
  });

  describe('scoring edit', () => {
    const openGates = async () => {
      openDelivery();
      fireEvent.click(await screen.findByRole('button', { name: 'Data Trust: 3/4 checks' }));
      fireEvent.click(await screen.findByRole('tab', { name: TRUST_COPY.tabs.suppressed }));
    };

    it('shows no gate thresholds to a user who is not a customer admin', async () => {
      api.getHealthSettings.mockResolvedValue(settingsResponse());
      await openGates();
      await waitFor(() => expect(api.getHealthSettings).toHaveBeenCalled());
      expect(screen.queryByText(SCORING_COPY.gates.title)).toBeNull();
    });

    it('lets a customer admin save a gate and then re-requests only the axes and the settings', async () => {
      access.current.mockResolvedValue({ enabled: true, role: 'customer_admin' });
      api.getHealthSettings.mockResolvedValue(settingsResponse());
      api.putHealthSettings.mockResolvedValue(settingsResponse());
      await openGates();
      fireEvent.click(await screen.findByRole('button', { name: SCORING_COPY.edit }));
      await waitFor(() => expect(queriesFor('landing.tokens_by_model')).toHaveLength(1));
      const counts = () => [api.getDataTrust.mock.calls.length, ...QUERY_IDS.map((id) => queriesFor(id).length)];
      const before = counts();
      fireEvent.change(
        screen.getByRole('spinbutton', { name: SCORING_COPY.gates.name(SCORING_COPY.gates.labels.team_size) }),
        {
          target: { value: '5' },
        },
      );
      fireEvent.click(screen.getByRole('button', { name: SCORING_COPY.save }));
      await waitFor(() => expect(api.putHealthSettings).toHaveBeenCalledWith({ gateThresholds: { team_size: 5 } }));
      await waitFor(() => expect(api.getHealth).toHaveBeenCalledTimes(16));
      expect(api.getHealthSettings).toHaveBeenCalledTimes(2);
      expect(counts()).toEqual(before);
    });
  });
});
