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

import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY } from '../constants';
import { CADENCE } from '../dora-constants';
import { periodFrame } from '../drawers/period/period-frame';
import { buildPoints } from '../utils/dora-series';
import { buildPeriods } from '../utils/periods';

import { doraRow, prRow, tokenRow } from './fixtures';

const api = vi.hoisted(() => ({ runQuery: vi.fn() }));

vi.mock('@/api', () => ({ default: { insights: api } }));

const TILES_COPY = COPY.dora.period.tiles;
const periods = buildPeriods('2026-12-10T09:30:00Z', CADENCE.WEEKS_4);
const points = buildPoints(
  periods,
  [
    doraRow({ period: '2026-11-30', prsMerged: 100 }),
    doraRow({
      period: '2026-12-07',
      prsMerged: 703,
      deploys: 7,
      defectsProd: 22,
      defectsProdPer100: 3.1,
      defectsStaging: 25,
      defectsStagingPer100: 3.5,
    }),
  ],
  [
    tokenRow({ period: '2026-11-30', inputTokens: 100, outputTokens: 0, costUsd: 1000 }),
    tokenRow({
      period: '2026-12-07',
      model: 'claude-opus-4',
      inputTokens: 800_000_000,
      outputTokens: 0,
      costUsd: 10_000,
    }),
    tokenRow({
      period: '2026-12-07',
      model: 'claude-sonnet-4',
      inputTokens: 220_000_000,
      outputTokens: 0,
      costUsd: 3200,
    }),
  ],
);

const open = (
  period = '2026-12-07',
  handlers = { onOpenPeriod: vi.fn(), onOpenDora: vi.fn() },
  available = { dora: true, tokens: true, tokensFailed: false },
  rows = points,
) => {
  const frame = periodFrame({ project: 'Demo', points: rows, period, available, ...handlers });
  renderWithTheme(
    <>
      {frame.extra}
      {frame.body}
      {frame.footer}
    </>,
  );
  return { frame, ...handlers };
};

const page = (rows = [prRow()], total = 703) =>
  Promise.resolve({ rows: rows.map((row) => ({ ...row, total })), meta: {} });

describe('period drawer', () => {
  beforeEach(() => {
    api.runQuery.mockReset();
    api.runQuery.mockImplementation(() => page());
  });

  it('is titled and labelled for the period', () => {
    const { frame } = open();
    expect(frame.title).toBe('Week of 7 Dec 2026');
    expect(frame.eyebrow).toBe('Period details · Demo');
  });

  it('shows the four figure tiles from the chart rows', () => {
    open();
    expect(screen.getByText('1.02B')).toBeTruthy();
    expect(screen.getByText('703')).toBeTruthy();
    expect(screen.getByText('Deployments: 7')).toBeTruthy();
    expect(screen.getByText('3.1 (22)')).toBeTruthy();
    expect(screen.getByText('Staging: 3.5 (25)')).toBeTruthy();
    expect(screen.getByText('$13.2K')).toBeTruthy();
    expect(screen.getByText(/per PR \(\+.*% vs previous\)$/)).toBeTruthy();
  });

  it('shows no DORA figure and no PR count when the DORA query failed', () => {
    api.runQuery.mockImplementation(() => new Promise(() => undefined));
    open('2026-12-07', undefined, { dora: false, tokens: true, tokensFailed: false });
    expect(screen.queryByText('703')).toBeNull();
    expect(screen.queryByText('Deployments: 7')).toBeNull();
    expect(screen.queryByText('3.1 (22)')).toBeNull();
    expect(screen.getByText(TILES_COPY.deployments(COPY.emptyValue))).toBeTruthy();
    expect(screen.getByText(COPY.dora.period.prs.heading())).toBeTruthy();
    expect(screen.getByText('1.02B')).toBeTruthy();
    expect(screen.getByText('$13.2K')).toBeTruthy();
  });

  it('says the token usage is missing, not zero, when the token query failed', () => {
    const noTokens = buildPoints(periods, [doraRow({ period: '2026-12-07', prsMerged: 703 })], []);
    open('2026-12-07', undefined, { dora: true, tokens: false, tokensFailed: true }, noTokens);
    expect(screen.getByText(COPY.dora.card.failedTokens)).toBeTruthy();
    expect(screen.queryByText(COPY.dora.period.mix.empty)).toBeNull();
    expect(screen.queryByText(/\$0/)).toBeNull();
    expect(screen.getByText('703')).toBeTruthy();
  });

  it('does not call the token usage failed while it is still loading', () => {
    open('2026-12-07', undefined, { dora: true, tokens: false, tokensFailed: false }, buildPoints(periods, [], []));
    expect(screen.queryByText(COPY.dora.card.failedTokens)).toBeNull();
    expect(screen.queryByText(COPY.dora.period.mix.empty)).toBeNull();
  });

  it('lists the model mix by family and expands a family into its models', () => {
    open();
    const table = screen.getByRole('table', { name: 'Model mix' });
    expect(within(table).getByText('Opus')).toBeTruthy();
    expect(within(table).getByText('78%')).toBeTruthy();
    expect(within(table).queryByText('claude-opus-4')).toBeNull();
    fireEvent.click(within(table).getByRole('button', { name: 'Show models in Opus' }));
    expect(within(table).getByText('claude-opus-4')).toBeTruthy();
  });

  it('asks for the first page of PRs between the period start and its end', async () => {
    open();
    expect(await screen.findByText('Fix the login redirect')).toBeTruthy();
    expect(api.runQuery).toHaveBeenCalledWith(
      'landing.period_prs',
      'Demo',
      { from: '2026-12-07T00:00:00Z', to: '2026-12-10T09:30:00Z', limit: 10, offset: 0 },
      expect.anything(),
    );
    expect(screen.getByText('Pull requests merged (703)')).toBeTruthy();
    expect(screen.getByText('Showing 1–1 of 703')).toBeTruthy();
    expect(screen.getByText('org/repo · AI-assisted · claude-sonnet-4')).toBeTruthy();
    expect(screen.getByText('Merged clean')).toBeTruthy();
    expect(screen.getByRole('link', { name: /org\/repo#1/ }).getAttribute('target')).toBe('_blank');
  });

  it.each([
    ['failed_deployment', 'Shipped in a failed deployment'],
    ['reworked', 'Reworked'],
    ['not_deployed', 'Not deployed yet'],
  ] as const)('names the %s outcome', async (outcome, label) => {
    api.runQuery.mockImplementation(() => page([prRow({ outcome, ai: false, toMergeH: null })]));
    open();
    expect(await screen.findByText(label)).toBeTruthy();
    expect(screen.getByText('org/repo · Not AI-assisted')).toBeTruthy();
  });

  it('pages on the server', async () => {
    api.runQuery.mockImplementation(() => page([prRow()], 23));
    open();
    await screen.findByText('Fix the login redirect');
    fireEvent.click(screen.getByTitle('Next Page'));
    await waitFor(() => expect(api.runQuery).toHaveBeenCalledTimes(2));
    expect(api.runQuery.mock.calls[1][2]).toMatchObject({ limit: 10, offset: 10 });
  });

  it('says so when no PRs merged', async () => {
    api.runQuery.mockImplementationOnce(() => Promise.resolve({ rows: [], meta: {} }));
    open();
    expect(await screen.findByText('No pull requests merged in this period.')).toBeTruthy();
  });

  it('retries a failed page', async () => {
    api.runQuery.mockRejectedValueOnce(new Error('boom'));
    open();
    expect(await screen.findByText("Couldn't load pull requests")).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(await screen.findByText('Fix the login redirect')).toBeTruthy();
  });

  it.each([
    ['2026-11-16', true, false],
    ['2026-11-30', false, false],
    ['2026-12-07', false, true],
  ])('previous and next at %s', (period, previousOff, nextOff) => {
    open(period);
    expect((screen.getByRole('button', { name: '← Previous' }) as HTMLButtonElement).disabled).toBe(previousOff);
    expect((screen.getByRole('button', { name: 'Next →' }) as HTMLButtonElement).disabled).toBe(nextOff);
  });

  it('moves to the neighbouring period and opens the DORA drawer from the footer', () => {
    const { onOpenPeriod, onOpenDora } = open('2026-11-30');
    fireEvent.click(screen.getByRole('button', { name: '← Previous' }));
    fireEvent.click(screen.getByRole('button', { name: 'Next →' }));
    expect(onOpenPeriod.mock.calls).toEqual([['2026-11-23'], ['2026-12-07']]);
    expect(screen.queryByText(/landing\./)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Inspect 4-stage lead time →' }));
    expect(onOpenDora).toHaveBeenCalledOnce();
  });
});
