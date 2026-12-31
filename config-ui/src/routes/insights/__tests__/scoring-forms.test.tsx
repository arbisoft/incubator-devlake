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

import { AXIS, type HealthSettingsResponse } from '@/api/insights';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { MetricsTab } from '../drawers/axis/metrics-tab';
import { useHealthSettings } from '../hooks/use-health-settings';
import { AxisWeightEdit } from '../scoring/axis-weight-edit';
import { GateThresholds } from '../scoring/gate-thresholds';
import { MetricEdit } from '../scoring/metric-edit';
import { ScoringEditContext, type ScoringEdit } from '../scoring/scoring-context';
import { SCORING_COPY } from '../scoring/scoring-copy';

import { axis, metric } from './fixtures';
import { gateThreshold, metricSetting, settingsResponse } from './fixtures-scoring';

const insights = vi.hoisted(() => ({
  getHealthSettings: vi.fn(),
  putHealthSettings: vi.fn(),
  resetHealthSetting: vi.fn(),
}));

vi.mock('@/api', () => ({ default: { insights } }));
vi.mock('antd', async (load) => (await import('@/ui/__tests__/mock-message')).loadMockedMessage(load));

const button = (name: string) => screen.getByRole('button', { name });
const click = (name: string) => fireEvent.click(button(name));
const field = (name: string) => screen.getByRole('spinbutton', { name }) as HTMLInputElement;
const type = (name: string, value: string) => fireEvent.change(field(name), { target: { value } });
const provide = (ui: React.ReactElement, value: Partial<ScoringEdit>) =>
  renderWithTheme(
    <ScoringEditContext.Provider value={{ canEdit: true, settings: undefined, onChanged: vi.fn(), ...value }}>
      {ui}
    </ScoringEditContext.Provider>,
  );

const Live = ({ children }: { children: (loaded: ReturnType<typeof useHealthSettings>) => React.ReactElement }) => {
  const loaded = useHealthSettings(true);
  return (
    <ScoringEditContext.Provider
      value={{ canEdit: true, settings: loaded.data, onChanged: loaded.reload, failed: loaded.failed }}
    >
      {children(loaded)}
    </ScoringEditContext.Provider>
  );
};
const reset = async () => {
  click(SCORING_COPY.reset);
  fireEvent.click(
    within(await screen.findByRole('dialog')).getByRole('button', { name: SCORING_COPY.confirm.confirm }),
  );
};

beforeEach(() => {
  vi.clearAllMocks();
  insights.putHealthSettings.mockResolvedValue(settingsResponse());
  insights.resetHealthSetting.mockResolvedValue(settingsResponse());
});

describe('metrics turned off', () => {
  const off = metricSetting({ key: 'off_here', label: 'Off here', enabled: false });
  const settings = [
    off,
    metricSetting({ key: 'off_elsewhere', label: 'Off elsewhere', enabled: false, axis: AXIS.QUALITY }),
    metricSetting({ key: 'on_missing', label: 'On but missing' }),
  ];
  const render = (canEdit: boolean) =>
    provide(
      <MetricsTab
        axis={axis(AXIS.THROUGHPUT, { metrics: [metric()] })}
        settings={new Map(settings.map((item) => [item.key, item]))}
      />,
      { canEdit },
    );

  it("lists only this axis's disabled metrics and turns one back on", async () => {
    render(true);
    expect(screen.getByRole('heading', { name: SCORING_COPY.turnedOff.title })).toBeTruthy();
    expect(screen.getByText(SCORING_COPY.turnedOff.chip)).toBeTruthy();
    expect(screen.getByText('Off here')).toBeTruthy();
    expect(screen.queryByText('Off elsewhere')).toBeNull();
    expect(screen.queryByText('On but missing')).toBeNull();
    click(SCORING_COPY.turnedOff.editLabel('Off here'));
    fireEvent.click(screen.getByRole('switch', { name: SCORING_COPY.metric.enabled }));
    click(SCORING_COPY.save);
    await waitFor(() =>
      expect(insights.putHealthSettings).toHaveBeenCalledWith({ metrics: { off_here: { enabled: true } } }),
    );
  });

  it('shows nothing to a non-admin', () => {
    render(false);
    expect(screen.queryByText(SCORING_COPY.turnedOff.title)).toBeNull();
    expect(screen.queryByText('Off here')).toBeNull();
  });
});

describe('a reset inside an open form', () => {
  const load = (before: Partial<HealthSettingsResponse>, after: Partial<HealthSettingsResponse>) => {
    insights.getHealthSettings.mockResolvedValueOnce(settingsResponse(before));
    insights.getHealthSettings.mockResolvedValueOnce(settingsResponse(after));
  };
  it('keeps the other edits of a metric', async () => {
    const overridden = { weight: false, enabled: false, anchors: false, minN: true };
    load({ metrics: [metricSetting({ minN: 20, overridden })] }, { metrics: [metricSetting()] });
    renderWithTheme(<Live>{({ byKey }) => <MetricEdit setting={byKey.get('lead_time_h_p50')} />}</Live>);
    fireEvent.click(await screen.findByRole('button', { name: SCORING_COPY.edit }));
    type(SCORING_COPY.metric.weight, '2');
    await reset();
    await waitFor(() => expect(Number(field(SCORING_COPY.metric.minN).value)).toBe(10));
    expect(Number(field(SCORING_COPY.metric.weight).value)).toBe(2);
    click(SCORING_COPY.save);
    await waitFor(() =>
      expect(insights.putHealthSettings).toHaveBeenCalledWith({ metrics: { lead_time_h_p50: { weight: 2 } } }),
    );
  });

  it('keeps the other edits of the gates', async () => {
    const prs = { key: 'low_activity_prs', default: 2, min: 0, max: 20 };
    load(
      { gateThresholds: [gateThreshold(), gateThreshold({ ...prs, value: 4, overridden: true })] },
      { gateThresholds: [gateThreshold(), gateThreshold({ ...prs, value: 2 })] },
    );
    renderWithTheme(<Live>{() => <GateThresholds />}</Live>);
    fireEvent.click(await screen.findByRole('button', { name: SCORING_COPY.edit }));
    const team = SCORING_COPY.gates.name(SCORING_COPY.gates.labels.team_size);
    type(team, '5');
    await reset();
    const other = SCORING_COPY.gates.name(SCORING_COPY.gates.labels.low_activity_prs);
    await waitFor(() => expect(Number(field(other).value)).toBe(2));
    expect(Number(field(team).value)).toBe(5);
    click(SCORING_COPY.save);
    await waitFor(() => expect(insights.putHealthSettings).toHaveBeenCalledWith({ gateThresholds: { team_size: 5 } }));
  });
});

describe('a settings reload that fails', () => {
  it('keeps the open gate form and its edits, and says the values may be old', async () => {
    const gates = [gateThreshold({ overridden: true }), gateThreshold({ key: 'low_activity_prs', max: 20 })];
    insights.getHealthSettings.mockResolvedValueOnce(settingsResponse({ gateThresholds: gates }));
    insights.getHealthSettings.mockRejectedValueOnce(new Error('boom'));
    renderWithTheme(<Live>{() => <GateThresholds />}</Live>);
    fireEvent.click(await screen.findByRole('button', { name: SCORING_COPY.edit }));
    const prs = SCORING_COPY.gates.name(SCORING_COPY.gates.labels.low_activity_prs);
    type(prs, '7');
    await reset();
    expect(await screen.findByText(SCORING_COPY.loadFailed.stale)).toBeTruthy();
    expect(Number(field(prs).value)).toBe(7);
  });
});

describe('the axis weight popover', () => {
  it.each([
    ['Cancel', () => click(SCORING_COPY.cancel)],
    ['Escape', () => fireEvent.keyDown(field(SCORING_COPY.axisWeight.field), { key: 'Escape', keyCode: 27 })],
  ])('forgets the draft after %s', async (_way, leave) => {
    provide(<AxisWeightEdit axis={AXIS.THROUGHPUT} label="throughput" />, { settings: settingsResponse() });
    click(SCORING_COPY.axisWeight.editLabel('throughput'));
    type(SCORING_COPY.axisWeight.field, '3');
    leave();
    click(SCORING_COPY.axisWeight.editLabel('throughput'));
    await waitFor(() => expect(Number(field(SCORING_COPY.axisWeight.field).value)).toBe(1));
  });
});

describe('gate thresholds when the settings fail to load', () => {
  it.each([
    [true, 1],
    [false, 0],
  ])('tells an admin only (canEdit %s)', (canEdit, notices) => {
    provide(<GateThresholds />, { canEdit, failed: true });
    expect(screen.queryAllByText(SCORING_COPY.loadFailed.title)).toHaveLength(notices);
  });
});
