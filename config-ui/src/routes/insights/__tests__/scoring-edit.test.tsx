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
import { Drawer } from 'antd';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import API from '@/api';
import { AXIS } from '@/api/insights';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY } from '../constants';
import { AxisSummary } from '../drawers/axis/axis-summary';
import { MetricsTab } from '../drawers/axis/metrics-tab';
import { useHealthSettings } from '../hooks/use-health-settings';
import { GateThresholds } from '../scoring/gate-thresholds';
import { ScoringEditContext, type ScoringEdit } from '../scoring/scoring-context';
import { SCORING_COPY } from '../scoring/scoring-copy';

import { axis, metric } from './fixtures';
import { axisSetting, gateThreshold, metricSetting, settingsResponse } from './fixtures-scoring';

vi.mock('antd', async (importOriginal) =>
  (await import('@/ui/__tests__/mock-message')).loadMockedMessage(importOriginal),
);

vi.mock('@/api', () => ({
  default: { insights: { getHealthSettings: vi.fn(), putHealthSettings: vi.fn(), resetHealthSetting: vi.fn() } },
}));

const insights = vi.mocked(API.insights);
const S = SCORING_COPY;
const onChanged = vi.fn();

const admin = (settings = settingsResponse()): ScoringEdit => ({ canEdit: true, settings, onChanged });
const withScoring = (ui: React.ReactElement, value?: ScoringEdit) =>
  renderWithTheme(value ? <ScoringEditContext.Provider value={value}>{ui}</ScoringEditContext.Provider> : ui);

const tab = (setting = metricSetting()) => (
  <MetricsTab axis={axis(AXIS.THROUGHPUT, { metrics: [metric()] })} settings={new Map([[setting.key, setting]])} />
);
const expand = () =>
  fireEvent.click(screen.getByRole('button', { name: COPY.drawer.metrics.expand('Change lead time (p50)') }));
const type = (name: string, value: string) =>
  fireEvent.change(screen.getByRole('spinbutton', { name }), { target: { value } });
const save = () => fireEvent.click(screen.getByRole('button', { name: S.save }));

beforeEach(() => {
  vi.clearAllMocks();
  insights.putHealthSettings.mockResolvedValue(settingsResponse());
  insights.resetHealthSetting.mockResolvedValue(settingsResponse());
});

describe('scoring edit controls for everyone else', () => {
  it('shows no edit affordance without the admin context', () => {
    withScoring(
      <>
        <AxisSummary axis={axis(AXIS.THROUGHPUT)} onRetry={vi.fn()} />
        {tab()}
        <GateThresholds />
      </>,
    );
    expand();
    expect(screen.queryByRole('button', { name: S.edit })).toBeNull();
    expect(screen.queryByRole('button', { name: S.axisWeight.editLabel('throughput') })).toBeNull();
    expect(screen.queryByText(S.gates.title)).toBeNull();
    expect(screen.queryByText(S.scope)).toBeNull();
  });

  it('shows none when the settings are not editable even if loaded', () => {
    withScoring(<GateThresholds />, { ...admin(), canEdit: false });
    expect(screen.queryByText(S.gates.title)).toBeNull();
  });
});

describe('axis weight', () => {
  const open = () => {
    withScoring(<AxisSummary axis={axis(AXIS.THROUGHPUT)} onRetry={vi.fn()} />, admin());
    fireEvent.click(screen.getByRole('button', { name: S.axisWeight.editLabel('throughput') }));
  };

  it('saves only the changed weight and then reports the change', async () => {
    open();
    expect(screen.getByText(S.scope)).toBeTruthy();
    expect(screen.getByRole('button', { name: S.save }).hasAttribute('disabled')).toBe(true);
    type(S.axisWeight.field, '2.25');
    save();
    await waitFor(() => expect(insights.putHealthSettings).toHaveBeenCalledWith({ axisWeights: { throughput: 2.25 } }));
    await waitFor(() => expect(onChanged).toHaveBeenCalledTimes(1));
  });

  it('focuses the weight input, closes only the popover on Escape and refocuses Edit', async () => {
    const onClose = vi.fn();
    withScoring(
      <Drawer open onClose={onClose}>
        <AxisSummary axis={axis(AXIS.THROUGHPUT)} onRetry={vi.fn()} />
      </Drawer>,
      admin(),
    );
    const edit = screen.getByRole('button', { name: S.axisWeight.editLabel('throughput') });
    fireEvent.click(edit);
    const input = screen.getByRole('spinbutton', { name: S.axisWeight.field });
    await waitFor(() => expect(document.activeElement).toBe(input));
    expect(edit.parentElement?.contains(input)).toBe(true);
    fireEvent.keyDown(input, { key: 'Escape', keyCode: 27 });
    await waitFor(() => expect(document.querySelector('.ant-popover')?.className).toMatch(/leave|hidden/));
    expect(onClose).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(edit);
  });

  it('blocks a weight above 5', () => {
    open();
    type(S.axisWeight.field, '5.25');
    expect(screen.getByRole('button', { name: S.save }).hasAttribute('disabled')).toBe(true);
  });

  it('keeps the edit open and shows the server message on a 400', async () => {
    insights.putHealthSettings.mockRejectedValue({
      response: { status: 400, data: { message: 'at least 5 axes need a weight' } },
    });
    open();
    type(S.axisWeight.field, '0');
    save();
    expect(await screen.findByText('at least 5 axes need a weight')).toBeTruthy();
    expect(await screen.findByRole('button', { name: /Save/ })).toBeTruthy();
    expect(onChanged).not.toHaveBeenCalled();
  });
});

describe('metric scoring', () => {
  const open = (setting = metricSetting()) => {
    withScoring(tab(setting), admin(settingsResponse({ metrics: [setting] })));
    expand();
    fireEvent.click(screen.getByRole('button', { name: S.edit }));
  };

  it('saves one PUT with only the changed parts', async () => {
    open();
    type(S.metric.weight, '2');
    type(S.metric.minN, '20');
    save();
    await waitFor(() =>
      expect(insights.putHealthSettings).toHaveBeenCalledWith({
        metrics: { lead_time_h_p50: { weight: 2, minN: 20 } },
      }),
    );
  });

  it('toggles the metric off and sends enabled only', async () => {
    open();
    fireEvent.click(screen.getByRole('switch', { name: S.metric.enabled }));
    save();
    await waitFor(() =>
      expect(insights.putHealthSettings).toHaveBeenCalledWith({ metrics: { lead_time_h_p50: { enabled: false } } }),
    );
  });

  it('rejects anchors that are not strictly ordered in the direction of the metric', () => {
    open();
    type(S.metric.anchorLabels.high, '24');
    expect(screen.getByText(S.problems.anchors(S.problems.increasing))).toBeTruthy();
    expect(screen.getByRole('button', { name: S.save }).hasAttribute('disabled')).toBe(true);
  });

  it('keeps weight and anchors read-only for a descriptive metric', () => {
    open(metricSetting({ direction: 0 }));
    expect(screen.queryByRole('spinbutton', { name: S.metric.weight })).toBeNull();
    expect(screen.queryByRole('spinbutton', { name: S.metric.anchorLabels.elite })).toBeNull();
    expect(screen.getByText(S.metric.descriptive)).toBeTruthy();
    expect(screen.getByRole('spinbutton', { name: S.metric.minN })).toBeTruthy();
  });

  it('shows the default, the Overridden chip and no chip for a default value', () => {
    open(metricSetting({ weight: 2, overridden: { weight: true, enabled: false, anchors: false, minN: false } }));
    expect(screen.getAllByText(S.defaultValue('1.00'))).toHaveLength(1);
    expect(screen.getAllByText(S.overridden)).toHaveLength(1);
    expect(screen.getAllByRole('button', { name: S.reset })).toHaveLength(1);
  });

  it('resets after the confirmation names the setting, and not when cancelled', async () => {
    open(metricSetting({ weight: 2, overridden: { weight: true, enabled: false, anchors: false, minN: false } }));
    fireEvent.click(screen.getByRole('button', { name: S.reset }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(S.confirm.title('The weight of Change lead time (p50)'))).toBeTruthy();
    fireEvent.click(within(dialog).getByRole('button', { name: SCORING_COPY.cancel }));
    expect(insights.resetHealthSetting).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: S.reset }));
    fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: S.confirm.confirm }));
    await waitFor(() => expect(insights.resetHealthSetting).toHaveBeenCalledWith('metric_weight', 'lead_time_h_p50'));
    await waitFor(() => expect(onChanged).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole('spinbutton', { name: S.metric.weight })).toBeNull();
  });

  it('keeps the open form while the settings reload', async () => {
    const setting = metricSetting();
    insights.getHealthSettings.mockResolvedValueOnce(settingsResponse({ metrics: [setting] }));
    const Harness = () => {
      const loaded = useHealthSettings(true);
      return (
        <ScoringEditContext.Provider value={{ canEdit: true, settings: loaded.data, onChanged }}>
          <button onClick={loaded.reload}>reload</button>
          <MetricsTab axis={axis(AXIS.THROUGHPUT, { metrics: [metric()] })} settings={loaded.byKey} />
        </ScoringEditContext.Provider>
      );
    };
    withScoring(<Harness />);
    expand();
    fireEvent.click(await screen.findByRole('button', { name: S.edit }));
    insights.getHealthSettings.mockReturnValueOnce(new Promise(() => undefined));
    fireEvent.click(screen.getByRole('button', { name: 'reload' }));
    await waitFor(() => expect(insights.getHealthSettings).toHaveBeenCalledTimes(2));
    expect(screen.getByRole('spinbutton', { name: S.metric.weight })).toBeTruthy();
  });
});

describe('gate thresholds', () => {
  const open = (gates = [gateThreshold()]) => {
    withScoring(<GateThresholds />, admin(settingsResponse({ gateThresholds: gates, axes: [axisSetting()] })));
    fireEvent.click(screen.getByRole('button', { name: S.edit }));
  };

  it('saves only the changed gate within its range', async () => {
    open([gateThreshold(), gateThreshold({ key: 'low_activity_prs', value: 2, default: 2, min: 0, max: 20 })]);
    type(S.gates.name(S.gates.labels.team_size), '60');
    expect(screen.getByRole('button', { name: S.save }).hasAttribute('disabled')).toBe(true);
    type(S.gates.name(S.gates.labels.team_size), '5');
    save();
    await waitFor(() => expect(insights.putHealthSettings).toHaveBeenCalledWith({ gateThresholds: { team_size: 5 } }));
  });

  it('shows the current values before editing', () => {
    withScoring(<GateThresholds />, admin());
    expect(screen.getByText(S.gates.title)).toBeTruthy();
    expect(screen.getByText(`${S.gates.labels.team_size} 3`)).toBeTruthy();
  });
});
