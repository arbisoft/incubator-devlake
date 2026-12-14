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
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { METRIC_STATE } from '@/api/insights';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { doraFrame } from '../drawers/dora/dora-frame';
import type { AxisStates } from '../types';

import { FAILED, histogramRow, metric, PENDING, period, ready, recoveryRow, stagesRow, statesOf } from './fixtures';

const { runQuery } = vi.hoisted(() => ({ runQuery: vi.fn() }));

vi.mock('@/api', () => ({ default: { insights: { runQuery } } }));
vi.mock('echarts/core', async () => (await import('./echarts-stub')).echartsStub());

const END = '2026-12-10T00:00:00Z';

const result = (rows: unknown[]) => Promise.resolve({ rows, meta: {} });

const answers: Record<string, () => Promise<unknown>> = {
  'landing.dora_stages': () =>
    result([
      stagesRow({ codingH: 10, pickupH: 25, reviewH: 10, deployH: 10 }),
      stagesRow({ window: 'previous', codingH: 20, pickupH: 10, reviewH: 10, deployH: 10 }),
    ]),
  'landing.cycle_time_histogram': () => result([histogramRow()]),
  'landing.recovery_summary': () => result([recoveryRow()]),
};

const lead = metric();
const deploy = metric({
  key: 'deploy_freq_per_day',
  unit: 'deploys/day',
  current: period({ value: 0.9, score: null, band: null }),
});
const cfr = metric({
  key: 'change_failure_rate',
  unit: 'ratio',
  current: period({ value: 0.14, state: METRIC_STATE.TIMED_OUT }),
});
const rollback = metric({
  key: 'rollback_rate',
  unit: 'ratio',
  current: period({ value: 0.02, state: METRIC_STATE.ERROR }),
});

const states = (overrides: Partial<AxisStates> = {}): AxisStates => ({
  ...statesOf((key) => ready(key, { metrics: [] })),
  throughput: ready('throughput', { metrics: [lead, deploy] }),
  stability: ready('stability', {
    metrics: [
      cfr,
      rollback,
      metric({ key: 'recovery_h_p50', current: period({ value: 5.5, score: 61.2, band: 'medium' }) }),
    ],
  }),
  ...overrides,
});

const open = (input: AxisStates = states(), onOpenThroughput = vi.fn()) => {
  const frame = doraFrame({ project: 'Demo', end: END, states: input, onOpenThroughput });
  const { container } = renderWithTheme(
    <>
      {frame.body}
      {frame.footer}
    </>,
  );
  return { frame, onOpenThroughput, container };
};

describe('DORA drawer', () => {
  beforeEach(() => {
    runQuery.mockReset();
    runQuery.mockImplementation((id: string) => answers[id]());
  });

  it('is titled and sourced', () => {
    const { frame } = open();
    expect(frame.title).toBe('DORA and 4-stage lead time');
    expect(frame.eyebrow).toBe('DORA and lead time · Demo');
    expect(
      screen.getByText('Source: landing.dora_stages, landing.cycle_time_histogram, landing.recovery_summary'),
    ).toBeTruthy();
  });

  it('shows the five DORA metrics with value, band, score or its state', () => {
    open();
    expect(screen.getByText('The five DORA metrics')).toBeTruthy();
    expect(screen.getByText('Change lead time')).toBeTruthy();
    expect(screen.getByText('score 88')).toBeTruthy();
    expect(screen.getByText('0.90')).toBeTruthy();
    expect(screen.getByText('no data')).toBeTruthy();
    expect(screen.getByText('Timed out')).toBeTruthy();
    expect(screen.getByText('Error')).toBeTruthy();
    expect(screen.getByText('score 61')).toBeTruthy();
  });

  it('shows a missing metric as no data, a pending axis as a skeleton and a failed axis as an error', () => {
    const { container } = open(states({ throughput: PENDING, stability: FAILED }));
    expect(container.querySelectorAll('.ant-skeleton-input')).toHaveLength(2);
    expect(screen.getAllByText('Error')).toHaveLength(3);
  });

  it('starts the three queries on open, over the 28 and 90 days before End', async () => {
    open();
    await waitFor(() => expect(runQuery).toHaveBeenCalledTimes(3));
    const byId = Object.fromEntries(runQuery.mock.calls.map(([id, , params]) => [id, params]));
    expect(byId['landing.dora_stages']).toEqual({ from: '2026-11-12T00:00:00Z', to: END });
    expect(byId['landing.cycle_time_histogram']).toEqual({ from: '2026-11-12T00:00:00Z', to: END });
    expect(byId['landing.recovery_summary']).toEqual({ from: '2026-09-11T00:00:00Z', to: END });
  });

  it('shows the stage banner, the key and the recovery tiles', async () => {
    open();
    expect(await screen.findByText('Queue, not speed')).toBeTruthy();
    expect(
      screen.getByText('Coding fell 50% yet total lead time rose +10%. Reviewers are the bottleneck.'),
    ).toBeTruthy();
    expect(screen.getByText('Coding 10h · Pickup (wait) 25h · Review 10h · Deploy (wait) 10h')).toBeTruthy();
    expect(await screen.findByText('8.2h')).toBeTruthy();
    expect(screen.getAllByText('5.5h')).toHaveLength(2);
    expect(screen.getByText('Failed deployments')).toBeTruthy();
  });

  it('lets a block fail and retry on its own', async () => {
    runQuery.mockImplementation((id: string) =>
      id === 'landing.cycle_time_histogram' ? Promise.reject(new Error('boom')) : answers[id](),
    );
    open();
    expect(await screen.findByText("Couldn't load")).toBeTruthy();
    expect(await screen.findByText('Queue, not speed')).toBeTruthy();
    expect(await screen.findByText('8.2h')).toBeTruthy();
    runQuery.mockClear();
    runQuery.mockImplementation((id: string) => answers[id]());
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(runQuery).toHaveBeenCalledTimes(1));
    expect(runQuery.mock.calls[0][0]).toBe('landing.cycle_time_histogram');
  });

  it('opens the Throughput axis from the footer', () => {
    const { onOpenThroughput } = open();
    fireEvent.click(screen.getByRole('button', { name: 'Inspect Throughput axis →' }));
    expect(onOpenThroughput).toHaveBeenCalledOnce();
  });
});
