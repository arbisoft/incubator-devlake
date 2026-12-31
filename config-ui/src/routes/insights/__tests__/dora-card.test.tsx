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

import { fireEvent, screen, within } from '@testing-library/react';
import { AxiosError } from 'axios';
import * as echarts from 'echarts/core';
import { describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { DoraCard } from '../components/dora-card';
import { COPY } from '../constants';
import { CADENCE, DEFECT_MODE, DORA_METRIC, TOKEN_MODE } from '../dora-constants';
import type { DoraControls } from '../hooks/use-dora-controls';
import type { LandingCharts } from '../hooks/use-landing-charts';
import { buildPoints } from '../utils/dora-series';
import { buildPeriods } from '../utils/periods';

import { allReady, doraRow, ready, statesOf, tokenRow } from './fixtures';

vi.mock('echarts/core', async () => (await import('./echarts-stub')).echartsStub());

const CARD_COPY = COPY.dora.card;
const periods = buildPeriods('2026-12-10T09:30:00Z', CADENCE.WEEKS_4);

const charts = (overrides: Partial<LandingCharts> = {}): LandingCharts => ({
  settled: true,
  bucket: 'week',
  periods,
  points: buildPoints(periods, [doraRow()], [tokenRow()]),
  families: ['sonnet'],
  doraError: undefined,
  tokensError: undefined,
  doraLoaded: true,
  tokensLoaded: true,
  hasRows: true,
  retryDora: vi.fn(),
  retryTokens: vi.fn(),
  ...overrides,
});

const controls = (overrides: Partial<DoraControls> = {}): DoraControls => ({
  metric: DORA_METRIC.LEAD_TIME,
  tokenMode: TOKEN_MODE.BY_MODEL,
  cadence: CADENCE.WEEKS_4,
  defects: DEFECT_MODE.BOTH,
  setMetric: vi.fn(),
  setTokenMode: vi.fn(),
  setCadence: vi.fn(),
  setDefects: vi.fn(),
  ...overrides,
});

type Props = { [K in keyof Parameters<typeof DoraCard>[0]]?: Parameters<typeof DoraCard>[0][K] };

const card = (props: Props = {}) => (
  <DoraCard
    states={allReady()}
    charts={charts()}
    controls={controls()}
    dormant={false}
    stacked={false}
    onOpenPeriod={vi.fn()}
    {...props}
  />
);

const render = (props: Props = {}) => renderWithTheme(card(props));

const busy = new AxiosError('busy', undefined, undefined, undefined, { status: 503 } as never);

describe('DoraCard states', () => {
  it('waits for the radar with the toolbar and a caption', () => {
    render({ charts: charts({ settled: false, doraLoaded: false, tokensLoaded: false }) });
    expect(screen.getByRole('combobox', { name: CARD_COPY.metricLabel })).toBeTruthy();
    expect(screen.getByText(CARD_COPY.waiting)).toBeTruthy();
    expect(screen.queryByText(CARD_COPY.caption)).toBeNull();
    expect(screen.queryByRole('list', { name: CARD_COPY.keyboardLabel })).toBeNull();
  });

  it('shows a skeleton while a query is out', () => {
    const { container } = render({ charts: charts({ tokensLoaded: false }) });
    expect(container.querySelector('.ant-skeleton')).toBeTruthy();
    expect(screen.queryByText(CARD_COPY.caption)).toBeNull();
  });

  it('covers a dormant window with the overlay and a neutral Suppressed chip', () => {
    render({ dormant: true });
    expect(screen.getByText(CARD_COPY.dormantChip)).toBeTruthy();
    expect(screen.getByText(CARD_COPY.dormantTitle)).toBeTruthy();
    expect(screen.getByText(CARD_COPY.dormantText)).toBeTruthy();
    expect(screen.getByText(CARD_COPY.suppressed)).toBeTruthy();
  });

  it.each([
    ['dormant', { dormant: true }],
    ['empty', { charts: charts({ hasRows: false, points: buildPoints(periods, [], []) }) }],
    [
      'failed',
      {
        charts: charts({
          doraError: new Error('x'),
          tokensError: new Error('x'),
          doraLoaded: false,
          tokensLoaded: false,
        }),
      },
    ],
  ])('hides the chart caption while the card is %s', (_name, props) => {
    render(props);
    expect(screen.queryByText(CARD_COPY.caption)).toBeNull();
  });

  it('says so when there are no rows at all', () => {
    render({ charts: charts({ hasRows: false, points: buildPoints(periods, [], []) }) });
    expect(screen.getByText(CARD_COPY.empty)).toBeTruthy();
  });

  it('offers one retry for both queries when both failed, and names a busy database', () => {
    const both = charts({ doraError: busy, tokensError: new Error('x'), doraLoaded: false, tokensLoaded: false });
    render({ charts: both });
    expect(screen.getByText(CARD_COPY.failedChart)).toBeTruthy();
    expect(screen.getByText(CARD_COPY.busy)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: CARD_COPY.retry }));
    expect(both.retryDora).toHaveBeenCalledOnce();
    expect(both.retryTokens).toHaveBeenCalledOnce();
  });

  it('shows one notice with a retry when only the DORA query failed', () => {
    const one = charts({ doraError: new Error('x'), doraLoaded: false });
    render({ charts: one });
    expect(screen.getAllByText(CARD_COPY.failedDora)).toHaveLength(1);
    expect(screen.queryByText(CARD_COPY.failedTokens)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: CARD_COPY.retry }));
    expect(one.retryDora).toHaveBeenCalledOnce();
    expect(one.retryTokens).not.toHaveBeenCalled();
    expect(screen.queryByText(CARD_COPY.failedChart)).toBeNull();
  });

  it('shows one notice with a retry when only the token query failed, and names a busy database', () => {
    const one = charts({ tokensError: busy, tokensLoaded: false });
    render({ charts: one, controls: controls({ defects: DEFECT_MODE.OFF }) });
    expect(screen.getAllByText(CARD_COPY.failedTokens)).toHaveLength(1);
    expect(screen.queryByText(CARD_COPY.failedDora)).toBeNull();
    expect(screen.getByText(CARD_COPY.busy)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: CARD_COPY.retry }));
    expect(one.retryTokens).toHaveBeenCalledOnce();
    expect(one.retryDora).not.toHaveBeenCalled();
  });
});

describe('DoraCard chart', () => {
  it('shows the band chip of the chosen metric', () => {
    render();
    expect(screen.getByText('High')).toBeTruthy();
  });

  it('shows no chip while the metric is missing', () => {
    render({ states: statesOf((key) => ready(key, { metrics: [] })) });
    expect(screen.queryByText('High')).toBeNull();
  });

  it('opens a period from the keyboard list with its full name', () => {
    const onOpenPeriod = vi.fn();
    render({ onOpenPeriod });
    const list = screen.getByRole('list', { name: CARD_COPY.keyboardLabel, hidden: true });
    const buttons = within(list).getAllByRole('button', { hidden: true });
    expect(buttons.map((button) => button.textContent)).toEqual([
      'Open week of 16 Nov 2026',
      'Open week of 23 Nov 2026',
      'Open week of 30 Nov 2026',
      'Open week of 7 Dec 2026',
    ]);
    fireEvent.click(buttons[1]);
    expect(onOpenPeriod).toHaveBeenCalledWith('2026-11-23');
  });

  it('opens the period under a click anywhere in the plot', () => {
    const onOpenPeriod = vi.fn();
    render({ onOpenPeriod });
    const instance = vi.mocked(echarts.init).mock.results.at(-1)?.value;
    instance.containPixel.mockReturnValue(true);
    instance.convertFromPixel.mockReturnValue(2.1);
    const [, handler] = instance.getZr().on.mock.calls.find(([name]: [string]) => name === 'click');
    handler({ offsetX: 120, offsetY: 80 });
    expect(onOpenPeriod).toHaveBeenCalledWith('2026-11-30');
  });

  it('survives new data while the chart is swapped out for a skeleton', () => {
    const { rerender } = render();
    expect(() => rerender(card({ charts: charts({ settled: false }) }))).not.toThrow();
    expect(() => rerender(card({ charts: charts() }))).not.toThrow();
  });

  it('swaps the chart for a table of the same numbers', () => {
    render();
    fireEvent.click(screen.getByRole('button', { name: CARD_COPY.viewAsTable }));
    const table = screen.getByRole('table', { name: CARD_COPY.tableLabel });
    expect(within(table).getByText('Mon 7 Dec 2026')).toBeTruthy();
    expect(within(table).getByText('31.0 h')).toBeTruthy();
    expect(within(table).getByRole('columnheader', { name: CARD_COPY.families.sonnet })).toBeTruthy();
    expect(screen.getByRole('button', { name: CARD_COPY.viewAsChart })).toBeTruthy();
  });
});

describe('DoraToolbar', () => {
  it('changes the token mode and the cadence', () => {
    const setTokenMode = vi.fn();
    const setCadence = vi.fn();
    render({ controls: controls({ setTokenMode, setCadence }) });
    fireEvent.click(screen.getByText(CARD_COPY.tokens.total));
    expect(setTokenMode).toHaveBeenCalledWith('total');
    fireEvent.click(screen.getByText(CARD_COPY.cadences['4m']));
    expect(setCadence).toHaveBeenCalledWith('4m');
  });

  it('offers the four metrics and the three defect settings', async () => {
    const setMetric = vi.fn();
    render({ controls: controls({ setMetric }) });
    fireEvent.mouseDown(screen.getByRole('combobox', { name: CARD_COPY.metricLabel }));
    fireEvent.click(
      await screen.findByText(CARD_COPY.metrics.recovery, { selector: '.ant-select-item-option-content' }),
    );
    expect(setMetric.mock.calls[0][0]).toBe('recovery');
    expect(screen.getByRole('combobox', { name: CARD_COPY.defectLabel })).toBeTruthy();
  });
});
