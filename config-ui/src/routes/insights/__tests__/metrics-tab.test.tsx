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
import { describe, expect, it } from 'vitest';

import { AXIS, GATE_TYPE, KIND, METRIC_STATE, type HealthMetricSetting } from '@/api/insights';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY, GATE_LABEL } from '../constants';
import { axisFrame } from '../drawers/axis/axis-frame';
import { FormulaTab } from '../drawers/axis/formula-tab';
import { MetricsTab } from '../drawers/axis/metrics-tab';

import { allReady, axis, metric, period } from './fixtures';

const SETTING: HealthMetricSetting = {
  key: 'lead_time_h_p50',
  axis: AXIS.THROUGHPUT,
  label: 'Change lead time (p50)',
  direction: -1,
  weight: 1,
  enabled: true,
  anchors: [24, 168, 720, 4320],
  minN: 10,
  defaults: { weight: 1, enabled: true, anchors: [24, 168, 720, 4320], minN: 10 },
  overridden: { weight: false, enabled: false, anchors: false, minN: false },
};

const row = (label: string) =>
  screen.getByRole('button', { name: COPY.drawer.metrics.expand(label) }).closest('tr') as HTMLElement;

const renderTab = (
  metrics = [metric()],
  settings = new Map([[SETTING.key, SETTING]]),
  key: keyof typeof AXIS = 'THROUGHPUT',
) => renderWithTheme(<MetricsTab axis={axis(AXIS[key], { metrics })} settings={settings} />);

describe('MetricsTab', () => {
  it('shows the value, floor, score, change and weight of a scored metric', () => {
    renderTab();
    const cells = row('Change lead time (p50)').textContent ?? '';
    expect(cells).toContain('31h');
    expect(cells).toContain('24 / 10');
    expect(cells).toContain('28d');
    expect(cells).toContain('88.2');
    expect(cells).toContain('+4.7');
    expect(cells).toContain('w 1.00');
  });

  it('shows a gate chip with its reason and counts an N/A gate as a chip too', () => {
    renderTab([
      metric({
        label: 'Gated',
        current: period({
          value: null,
          score: null,
          gate: { type: GATE_TYPE.INSUFFICIENT, reason: 'Fewer than 10 PRs' },
        }),
      }),
    ]);
    const cells = row('Gated').textContent ?? '';
    expect(cells).toContain('Insufficient');
    expect(cells).toContain('Fewer than 10 PRs');
  });

  it('replaces the value of a timed-out metric with a chip', () => {
    renderTab([
      metric({ label: 'Slow', current: period({ value: null, score: null, state: METRIC_STATE.TIMED_OUT }) }),
    ]);
    expect(row('Slow').textContent).toContain(COPY.drawer.metrics.timedOut);
  });

  it('does not repeat a timed-out metric as a gate chip and reason under its name', () => {
    renderTab([
      metric({
        label: 'Slow',
        current: period({
          value: null,
          score: null,
          state: METRIC_STATE.TIMED_OUT,
          gate: { type: GATE_TYPE.NO_DATA, reason: 'timed out' },
        }),
      }),
    ]);
    const cells = row('Slow').textContent ?? '';
    expect(cells).toContain(COPY.drawer.metrics.timedOut);
    expect(cells).not.toContain('timed out');
    expect(cells).not.toContain(GATE_LABEL[GATE_TYPE.NO_DATA]);
  });

  it('shows the database message of a failed metric only when the server sent one', () => {
    const failed = (label: string, error: string) =>
      metric({ key: label, label, current: period({ value: null, score: null, state: METRIC_STATE.ERROR, error }) });
    renderTab([failed('With message', 'dial tcp: i/o timeout'), failed('Without message', '')]);
    fireEvent.click(screen.getByRole('button', { name: COPY.drawer.metrics.expand('With message') }));
    expect(screen.getByText(COPY.drawer.metrics.detail.error)).toBeTruthy();
    expect(screen.getByText('dial tcp: i/o timeout')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: COPY.drawer.metrics.expand('Without message') }));
    expect(screen.getByText(COPY.drawer.metrics.detail.error)).toBeTruthy();
    expect(screen.queryByText('dial tcp: i/o timeout')).toBeNull();
  });

  it('flags an approximate metric', () => {
    renderTab([metric({ label: 'Rebuilt', kind: KIND.REBUILT, approximate: true })]);
    expect(row('Rebuilt').textContent).toContain(COPY.drawer.metrics.approximate);
    expect(row('Rebuilt').textContent).toContain(COPY.drawer.windowRebuilt);
  });

  it('marks a descriptive metric as not scored', () => {
    renderTab([metric({ label: 'AI share', direction: 0, current: period({ score: null, band: null }) })]);
    expect(row('AI share').textContent).toContain(COPY.drawer.metrics.descriptive);
  });

  it('expands one row at a time with the formula, anchors and the lead time extras', () => {
    renderTab([metric(), metric({ key: 'other', label: 'Other', current: period({ extras: null }) })]);
    const button = screen.getByRole('button', { name: COPY.drawer.metrics.expand('Change lead time (p50)') });
    fireEvent.click(button);
    expect(button.getAttribute('aria-expanded')).toBe('true');
    expect(screen.getByRole('table').style.tableLayout).toBe('fixed');
    expect(
      screen.getByText(
        /Anchors \(elite \/ high \/ medium \/ low\): 24 \/ 168 \/ 720 \/ 4320 · lower is better · Window: 28d · Sample floor: 10/,
      ),
    ).toBeTruthy();
    expect(screen.getByText('p85: 78h · To merge (p50): 12h')).toBeTruthy();
    expect(screen.queryByText(/lead_time_h_p50/)).toBeNull();
    expect(screen.queryByText(/pull_requests, project_pr_metrics/)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: COPY.drawer.metrics.expand('Other') }));
    expect(button.getAttribute('aria-expanded')).toBe('false');
    expect(screen.queryByText('p85: 78h · To merge (p50): 12h')).toBeNull();
  });

  it('leaves out anchors and shows a dash for the weight when the settings did not load', () => {
    renderTab([metric()], new Map());
    expect(row('Change lead time (p50)').textContent).toContain('w —');
    fireEvent.click(screen.getByRole('button', { name: COPY.drawer.metrics.expand('Change lead time (p50)') }));
    expect(screen.queryByText(/Anchors/)).toBeNull();
    expect(within(screen.getByRole('table')).getByText(/Formula:/)).toBeTruthy();
  });

  it('adds the two descriptive tiles on the AI Leverage axis', () => {
    const share = metric({
      key: 'ai_pr_share',
      unit: 'ratio',
      direction: 0,
      current: period({ value: 0.46 }),
      previous: period({ value: 0.33 }),
    });
    const adoption = metric({
      key: 'ai_adoption_pct',
      unit: 'percent',
      direction: 0,
      current: period({ value: 71 }),
      previous: period({ value: 70 }),
    });
    renderTab([share, adoption], new Map(), 'AI_LEVERAGE');
    expect(screen.getByText(COPY.drawer.metrics.ai.share)).toBeTruthy();
    expect(screen.getByText('+13 pp vs previous · not scored')).toBeTruthy();
    expect(screen.getByText('+1 pp vs previous · not scored')).toBeTruthy();
  });
});

describe('FormulaTab', () => {
  it('shows the label, source tables and formula but not the metric key', () => {
    const m = metric();
    renderWithTheme(<FormulaTab axis={axis(AXIS.THROUGHPUT, { metrics: [m] })} />);
    expect(screen.getByText(m.label)).toBeTruthy();
    expect(screen.getByText(m.source)).toBeTruthy();
    expect(screen.getByText(m.formula)).toBeTruthy();
    expect(screen.queryByText(m.key)).toBeNull();
    expect(screen.getByRole('table').style.tableLayout).toBe('fixed');
  });
});

describe('axis drawer footer', () => {
  it('offers the queue button without naming an endpoint', () => {
    const frame = axisFrame({
      project: 'Demo',
      axis: AXIS.THROUGHPUT,
      asOf: undefined,
      states: allReady(),
      settings: new Map(),
      onOpenAxis: () => {},
      onRetryAxis: () => {},
      onOpenQueue: () => {},
    });
    renderWithTheme(<>{frame.footer}</>);
    expect(screen.getByRole('button', { name: COPY.drawer.footer.openQueue })).toBeTruthy();
    expect(screen.queryByText(/\/plugins\/insights/)).toBeNull();
  });
});
