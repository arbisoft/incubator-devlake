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

import { AXIS, GATE_TYPE, LIVENESS } from '@/api/insights';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { AiVsOther } from '../drawers/axis/ai-vs-other';
import { MetricsTab } from '../drawers/axis/metrics-tab';

import { aiVsRow, axis, metric, period } from './fixtures';

vi.mock('echarts/core', async () => (await import('./echarts-stub')).echartsStub());

const { runQuery } = vi.hoisted(() => ({ runQuery: vi.fn() }));

vi.mock('@/api', () => ({ default: { insights: { runQuery } } }));

const ratio = (overrides = {}) => metric({ key: 'ai_lead_time_ratio', minN: 10, ...overrides });
const END = '2026-12-10T00:00:00Z';

const rows = [
  aiVsRow(),
  aiVsRow({ metric: 'rework', ai: 0.1, other: 0.2 }),
  aiVsRow({ metric: 'review_rounds_p50', ai: null, other: 2 }),
];

const open = (liveness: (typeof LIVENESS)[keyof typeof LIVENESS] = LIVENESS.ACTIVE, ratioMetric = ratio()) =>
  renderWithTheme(
    <AiVsOther
      project="Demo"
      axis={axis(AXIS.AI_LEVERAGE, { metrics: [ratioMetric] })}
      end={END}
      liveness={liveness}
    />,
  );

describe('AiVsOther', () => {
  beforeEach(() => {
    runQuery.mockReset();
    runQuery.mockResolvedValue({ rows, meta: {} });
  });

  it('asks for the 28 days before End and names both counts in the heading', async () => {
    open();
    expect(await screen.findByText('AI-assisted vs other PRs · 14 vs 40 merged PRs')).toBeTruthy();
    expect(runQuery).toHaveBeenCalledWith(
      'landing.ai_vs_other',
      'Demo',
      { from: '2026-11-12T00:00:00Z', to: END },
      expect.anything(),
    );
    expect(
      screen.getByText('AI ÷ other. Lower is better on every row; 1× is parity. Correlation, not causation.'),
    ).toBeTruthy();
  });

  it('swaps the chart for a table with a dash for a missing side', async () => {
    open();
    fireEvent.click(await screen.findByRole('button', { name: 'View as table' }));
    const table = screen.getByRole('table', { name: 'AI-assisted versus other pull requests' });
    expect(table.textContent).toContain('Lead time p50');
    expect(table.textContent).toContain('27 h');
    expect(table.textContent).toContain('0.77×');
    expect(table.textContent).toContain('—');
  });

  it.each([
    ['a dormant window', LIVENESS.DORMANT, ratio(), 'No activity in this window'],
    [
      'a gated ratio',
      LIVENESS.ACTIVE,
      ratio({ current: period({ gate: { type: GATE_TYPE.INSUFFICIENT, reason: 'Too few PRs' } }) }),
      'Too few PRs',
    ],
    ['too few AI PRs', LIVENESS.ACTIVE, ratio({ minN: 20 }), 'Only 14 AI-assisted PRs (floor 20)'],
  ])('is suppressed for %s', async (_name, liveness, ratioMetric, reason) => {
    open(liveness, ratioMetric);
    expect(await screen.findByText('Comparison not shown')).toBeTruthy();
    expect(screen.getByText('Suppressed')).toBeTruthy();
    expect(screen.getByText(reason)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'View as table' })).toBeNull();
  });

  it('offers a retry when the query fails', async () => {
    runQuery.mockRejectedValueOnce(new Error('boom'));
    open();
    expect(await screen.findByText("Couldn't load")).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(await screen.findByText('AI-assisted vs other PRs · 14 vs 40 merged PRs')).toBeTruthy();
  });
});

describe('MetricsTab on the AI Leverage axis', () => {
  beforeEach(() => {
    runQuery.mockReset();
    runQuery.mockResolvedValue({ rows, meta: {} });
  });

  it('shows the comparison under the two tiles, only on that axis and with a context', async () => {
    const context = { project: 'Demo', end: END, liveness: LIVENESS.ACTIVE };
    const { unmount } = renderWithTheme(
      <MetricsTab axis={axis(AXIS.AI_LEVERAGE, { metrics: [ratio()] })} settings={new Map()} ai={context} />,
    );
    expect(await screen.findByText(/AI-assisted vs other PRs/)).toBeTruthy();
    unmount();
    renderWithTheme(
      <MetricsTab axis={axis(AXIS.THROUGHPUT, { metrics: [metric()] })} settings={new Map()} ai={context} />,
    );
    expect(screen.queryByText(/AI-assisted vs other PRs/)).toBeNull();
  });
});
