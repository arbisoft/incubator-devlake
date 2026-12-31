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
import { describe, expect, it, vi } from 'vitest';

import { GATE_TYPE, METRIC_STATE } from '@/api/insights';
import { METRIC_TILE_TONE, MetricTile } from '@/ui';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { KpiStrip } from '../components/kpi-strip';
import { COPY } from '../constants';
import type { ActionSummary } from '../hooks/use-action-summary';

import { actionRow, allReady, FAILED, metric, PENDING, period, ready, statesOf } from './fixtures';

const QUEUE: ActionSummary = { rows: [actionRow({ urgent: 3 })], failed: false, pending: false };

const render = (states = allReady(), queue = QUEUE, onOpenAxis = vi.fn()) =>
  renderWithTheme(<KpiStrip states={states} queue={queue} onOpenAxis={onOpenAxis} />);

const tile = (label: string) => screen.getByText(label).closest('dl, button') as HTMLElement;

describe('KpiStrip', () => {
  it('shows a skeleton in every tile while the axes load', () => {
    const { container } = render(
      statesOf(() => PENDING),
      { rows: undefined, failed: false, pending: true },
    );
    [
      COPY.kpi.overall.label,
      COPY.kpi.weakest.label,
      COPY.kpi.leadTime.label,
      COPY.kpi.ai.label,
      COPY.kpi.queue.label,
    ].forEach((label) => expect(screen.getByText(label)).toBeTruthy());
    expect(container.querySelectorAll('.ant-skeleton').length).toBeGreaterThanOrEqual(10);
  });

  it('shows the overall score and the weakest axis once the axes settle', () => {
    render(statesOf((key) => ready(key, { score: key === 'flow' ? 60 : 90, label: key })));
    expect(tile(COPY.kpi.overall.label).textContent).toContain('86.3');
    expect(tile(COPY.kpi.overall.label).textContent).toContain('8/8 axes');
    expect(tile(COPY.kpi.weakest.label).textContent).toContain('60.0');
    expect(tile(COPY.kpi.weakest.label).textContent).toContain('flow · High');
  });

  it('opens the weakest axis from the first two tiles and the AI Leverage axis from the AI tile', () => {
    const onOpenAxis = vi.fn();
    render(
      statesOf((key) => ready(key, { score: key === 'flow' ? 60 : 90 })),
      QUEUE,
      onOpenAxis,
    );
    fireEvent.click(tile(COPY.kpi.weakest.label));
    fireEvent.click(tile(COPY.kpi.ai.label));
    expect(onOpenAxis.mock.calls).toEqual([['flow'], ['ai_leverage']]);
  });

  it('renders the lead time and queue tiles as plain tiles until a handler is passed', () => {
    render();
    expect(tile(COPY.kpi.leadTime.label).tagName).toBe('DL');
    expect(tile(COPY.kpi.queue.label).tagName).toBe('DL');
  });

  it.each([
    ['with a value', 48],
    ['without one', null],
  ])('says why the lead time is gated, %s', (_name, value) => {
    const gate = { type: GATE_TYPE.INSUFFICIENT, reason: 'Fewer than 10 samples' };
    const gated = metric({ current: period({ value, score: null, band: null, gate }) });
    render(statesOf((key) => (key === 'throughput' ? ready(key, { metrics: [gated] }) : ready(key))));
    expect(tile(COPY.kpi.leadTime.label).textContent).toContain(gate.reason);
    expect(tile(COPY.kpi.leadTime.label).querySelector('[aria-hidden]')).toBeNull();
  });

  it('colours the lead time stripe by the score, not by the hours', () => {
    const scored = metric({ current: period({ value: 48, score: 85 }) });
    render(statesOf((key) => (key === 'throughput' ? ready(key, { metrics: [scored] }) : ready(key))));
    renderWithTheme(<MetricTile label="Reference" value={1} stripeTone={METRIC_TILE_TONE.SUCCESS} />);
    const stripe = (label: string) =>
      getComputedStyle(tile(label).querySelector('[aria-hidden]') as HTMLElement).backgroundColor;
    expect(stripe(COPY.kpi.leadTime.label)).toBe(stripe('Reference'));
  });

  it('marks a timed-out metric and keeps the tile otherwise', () => {
    const timedOut = metric({ current: period({ value: null, score: null, state: METRIC_STATE.TIMED_OUT }) });
    render(statesOf((key) => (key === 'throughput' ? ready(key, { metrics: [timedOut] }) : ready(key))));
    expect(tile(COPY.kpi.leadTime.label).textContent).toContain(COPY.kpi.timedOut);
    expect(tile(COPY.kpi.leadTime.label).textContent).toContain(COPY.emptyValue);
  });

  it('says a whole axis could not load, and that the action queue is unavailable', () => {
    render(
      statesOf((key) => (key === 'ai_leverage' ? FAILED : ready(key))),
      { rows: undefined, failed: true, pending: false },
    );
    expect(tile(COPY.kpi.ai.label).textContent).toContain(COPY.kpi.failedAxis);
    expect(tile(COPY.kpi.queue.label).textContent).toContain(COPY.kpi.queue.unavailable);
  });

  it('puts the gate reason before the urgent count on the queue tile', () => {
    const gated = metric({
      key: 'escaped_defect_rate',
      unit: 'per 100 PRs',
      current: period({
        value: null,
        score: null,
        gate: { type: GATE_TYPE.INSUFFICIENT, reason: 'Fewer than 10 PRs' },
      }),
    });
    render(statesOf((key) => (key === 'quality' ? ready(key, { metrics: [gated] }) : ready(key))));
    expect(tile(COPY.kpi.queue.label).textContent).toContain('Fewer than 10 PRs · 3 urgent items');
  });

  it('opens the DORA drawer from the lead time tile when the page gives it a handler', () => {
    const onOpenDora = vi.fn();
    renderWithTheme(<KpiStrip states={allReady()} queue={QUEUE} onOpenAxis={vi.fn()} onOpenDora={onOpenDora} />);
    fireEvent.click(tile(COPY.kpi.leadTime.label));
    expect(onOpenDora).toHaveBeenCalledOnce();
  });

  it('leaves the lead time tile unclickable without a handler', () => {
    render();
    expect(tile(COPY.kpi.leadTime.label).tagName).not.toBe('BUTTON');
  });

  it('opens the Data Trust suppressed tab from the overall tile when no axis is scored', () => {
    const onOpenSuppressed = vi.fn();
    renderWithTheme(
      <KpiStrip
        states={statesOf((key) => ready(key, { score: null, band: null }))}
        queue={QUEUE}
        onOpenAxis={vi.fn()}
        onOpenSuppressed={onOpenSuppressed}
      />,
    );
    expect(tile(COPY.kpi.overall.label).textContent).toContain('0 of 8 axes scored');
    fireEvent.click(tile(COPY.kpi.overall.label));
    expect(onOpenSuppressed).toHaveBeenCalledOnce();
  });

  it('opens the action queue from the queue tile', () => {
    const onOpenQueue = vi.fn();
    renderWithTheme(<KpiStrip states={allReady()} queue={QUEUE} onOpenAxis={vi.fn()} onOpenQueue={onOpenQueue} />);
    fireEvent.click(tile(COPY.kpi.queue.label));
    expect(onOpenQueue).toHaveBeenCalledOnce();
  });
});
