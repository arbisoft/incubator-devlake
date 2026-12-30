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

import { fireEvent, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { AXIS, KIND, METRIC_STATE } from '@/api/insights';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY } from '../constants';
import { TrendTab } from '../drawers/axis/trend-tab';

import { axis, metric, trend, trendMetric, trendPoint } from './fixtures';

const api = vi.hoisted(() => ({ getTrend: vi.fn() }));

vi.mock('@/api', () => ({ default: { insights: api } }));
vi.mock('echarts/core', async () => (await import('./echarts-stub')).echartsStub());

const TREND_COPY = COPY.drawer.trend;
const KEY = 'stored_metric';

const noData = trendPoint({ metrics: [trendMetric({ key: KEY, value: null, state: METRIC_STATE.NO_DATA })] });
const withData = trendPoint({ metrics: [trendMetric({ key: KEY, value: 12 })] });

const renderTab = (metrics: ReturnType<typeof metric>[]) =>
  renderWithTheme(<TrendTab project="Demo" axis={axis(AXIS.THROUGHPUT, { metrics })} asOf={undefined} />);

const choose = async (label: string) => {
  fireEvent.mouseDown(await screen.findByRole('combobox', { name: TREND_COPY.selectLabel }));
  fireEvent.click(await screen.findByText(label, { selector: '.ant-select-item-option-content' }));
};

describe('TrendTab', () => {
  beforeEach(() => {
    api.getTrend.mockReset();
  });

  it('says the history is loading while the request is out', () => {
    api.getTrend.mockReturnValue(new Promise(() => undefined));
    renderTab([metric()]);
    expect(screen.getByText(TREND_COPY.loading)).toBeTruthy();
  });

  it('offers a retry when the trend fails', async () => {
    api.getTrend.mockRejectedValue(new Error('boom'));
    renderTab([metric()]);
    expect(await screen.findByText(TREND_COPY.failed)).toBeTruthy();
    expect(screen.getByRole('button', { name: TREND_COPY.retry })).toBeTruthy();
    expect(screen.queryByText(TREND_COPY.busy)).toBeNull();
  });

  it('shows the approximate chip and note for a rebuilt metric', async () => {
    api.getTrend.mockResolvedValue(trend([trendPoint()]));
    renderTab([metric({ label: 'Rebuilt', approximate: true, kind: KIND.REBUILT })]);
    await choose('Rebuilt');
    expect(screen.getByText(TREND_COPY.approximateNote)).toBeTruthy();
    expect(screen.getByText(TREND_COPY.approximate)).toBeTruthy();
  });
});

describe('TrendTab for a stored metric', () => {
  beforeEach(() => {
    api.getTrend.mockReset();
  });

  const open = async (points: ReturnType<typeof trendPoint>[]) => {
    api.getTrend.mockResolvedValue(trend(points));
    renderTab([metric({ key: KEY, label: 'Stored', kind: KIND.STORED })]);
    await choose('Stored');
  };

  it('has no history yet when no point has a value', async () => {
    await open([noData, noData]);
    expect(await screen.findByText(TREND_COPY.noHistory)).toBeTruthy();
  });

  it('draws what exists and keeps a note when some points have values', async () => {
    await open([noData, withData]);
    expect(await screen.findByText(TREND_COPY.storedNote)).toBeTruthy();
    expect(screen.queryByText(TREND_COPY.noHistory)).toBeNull();
  });
});

describe('TrendTab table view', () => {
  beforeEach(() => {
    api.getTrend.mockReset();
  });

  it('lists the weeks with the axis score, then a metric value', async () => {
    api.getTrend.mockResolvedValue(
      trend([trendPoint({ score: 70.5 }), trendPoint({ end: '2026-12-10T00:00:00Z', score: 92.8 })]),
    );
    renderTab([metric({ key: KEY, label: 'Stored', kind: KIND.WINDOW, unit: 'hours' })]);
    fireEvent.click(await screen.findByRole('button', { name: TREND_COPY.viewAsTable }));
    const table = await screen.findByRole('table', { name: TREND_COPY.tableLabel(TREND_COPY.axisScore) });
    expect(table.textContent).toContain('W-1');
    expect(table.textContent).toContain('70.5');
    expect(table.textContent).toContain('92.8');
    expect(screen.getByRole('columnheader', { name: TREND_COPY.columns.score })).toBeTruthy();
    await choose('Stored');
    expect(screen.getByRole('columnheader', { name: TREND_COPY.columns.value })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: TREND_COPY.viewAsChart }));
    expect(screen.queryByRole('table')).toBeNull();
  });
});
