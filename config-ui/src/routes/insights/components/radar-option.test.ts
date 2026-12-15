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

import { describe, expect, it } from 'vitest';

import { getTheme } from '@/theme/tokens';

import { allReady, FAILED, PENDING, ready, statesOf } from '../__tests__/fixtures';
import { RADAR, RADAR_SERIES } from '../chart-constants';
import { COPY } from '../constants';
import type { AxisState } from '../types';
import { toRadarAxes } from '../utils/radar-axes';

import { axisFromClick, axisLabelText, buildRadarOption, radarDescription, tooltipText } from './radar-option';

type Series = {
  id: string;
  data: { value?: (number | null)[]; symbolSize?: number }[] | (number | null)[][];
  areaStyle?: unknown;
};
type DormantNote = { x: number; style: { text: string; width: number; overflow: string; align: string } };
type Option = {
  series: Series[];
  polar: { radius: string | number; center: string[] };
  angleAxis: { axisLabel: { margin: number; formatter: (v: number) => string } };
};

const theme = getTheme('light');
const build = (states = allReady(), overrides: Partial<Parameters<typeof buildRadarOption>[0]> = {}) =>
  buildRadarOption({
    axes: toRadarAxes(states),
    overlay: true,
    compact: false,
    wide: false,
    dormant: false,
    chart: theme.chart,
    colors: theme.colors,
    fontFamily: theme.typography.fontFamily,
    ...overrides,
  }) as unknown as Option;

const ids = (option: Option) => option.series.map(({ id }) => id);
const find = (option: Option, id: string) => option.series.find((series) => series.id === id);

describe('buildRadarOption', () => {
  it('draws the target, previous, current and suppressed series when the overlay is on', () => {
    expect(ids(build())).toEqual([
      RADAR_SERIES.TARGET,
      RADAR_SERIES.PREVIOUS,
      RADAR_SERIES.CURRENT,
      RADAR_SERIES.SUPPRESSED,
    ]);
  });

  it('drops the previous series when the overlay is off', () => {
    expect(ids(build(allReady(), { overlay: false }))).not.toContain(RADAR_SERIES.PREVIOUS);
  });

  it('closes each ring by repeating the first point at the last angle', () => {
    const data = find(build(), RADAR_SERIES.TARGET)?.data as number[][];
    expect(data).toHaveLength(9);
    expect(data[8]).toEqual([80, RADAR.loopAngle]);
  });

  it('keeps pending and failed axes as gaps and fills only a complete ring', () => {
    const gaps: Record<string, AxisState> = { flow: PENDING, quality: FAILED };
    const states = statesOf((key) => gaps[key] ?? ready(key));
    const current = find(build(states), RADAR_SERIES.CURRENT);
    const values = (current?.data as { value: (number | null)[] }[]).map(({ value }) => value[0]);
    expect(values[2]).toBeNull();
    expect(values[4]).toBeNull();
    expect(current?.areaStyle).toBeUndefined();
    expect(find(build(), RADAR_SERIES.CURRENT)?.areaStyle).toBeDefined();
  });

  it('marks a suppressed axis with a hollow point and leaves no fill', () => {
    const states = statesOf((key) => (key === 'flow' ? ready(key, { score: null, band: null }) : ready(key)));
    const option = build(states);
    expect(find(option, RADAR_SERIES.SUPPRESSED)?.data).toHaveLength(1);
    expect(find(option, RADAR_SERIES.CURRENT)?.areaStyle).toBeUndefined();
  });

  it('hides the rings and marks all eight axes when dormant', () => {
    const option = build(allReady(), { dormant: true });
    expect(ids(option)).toEqual([RADAR_SERIES.TARGET, RADAR_SERIES.SUPPRESSED]);
    expect(find(option, RADAR_SERIES.SUPPRESSED)?.data).toHaveLength(8);
  });

  it('wraps the dormant note inside the rings, and draws it only when dormant', () => {
    const size = { width: 600, height: 400 };
    const [note] = (build(allReady(), { dormant: true, size }) as unknown as { graphic: DormantNote[] }).graphic;
    expect(note.style.text).toBe(COPY.radar.dormant);
    expect(note.style.overflow).toBe('break');
    expect(note.style.align).toBe('center');
    expect(note.style.width).toBeCloseTo(((0.64 * 400) / 2) * RADAR.captionWidthFactor, 5);
    expect(note.x).toBeCloseTo(300, 5);
    expect((build(allReady(), { size }) as unknown as { graphic: unknown[] }).graphic).toEqual([]);
  });

  it('centres the plot and pushes the axis labels clear of it', () => {
    const option = build();
    expect(option.polar.center).toEqual(RADAR.center);
    expect(option.angleAxis.axisLabel.margin).toBe(RADAR.labelMargin);
  });

  it('shrinks the polar radius when compact', () => {
    expect(build().polar.radius).toBe(RADAR.radius);
    expect(build(allReady(), { compact: true }).polar.radius).toBe(RADAR.radiusCompact);
  });

  it('widens the polar radius on a wide card and still keeps the label reserve', () => {
    const reserve = RADAR.labelMargin + RADAR.labelLines * RADAR.labelLineHeight;
    const wideSize = { width: 1100, height: 430 };
    expect(build(allReady(), { wide: true }).polar.radius).toBe(RADAR.radiusWide);
    expect(build(allReady(), { wide: true, size: wideSize }).polar.radius).toBeCloseTo(
      Math.min(0.38 * 430, 0.48 * 430 - reserve),
      5,
    );
    expect(build(allReady(), { wide: true, compact: true }).polar.radius).toBe(RADAR.radiusCompact);
  });

  it('keeps room for the axis labels above and below the rings on a short canvas', () => {
    const reserve = RADAR.labelMargin + RADAR.labelLines * RADAR.labelLineHeight;
    const short = { width: 600, height: 260 };
    expect(build(allReady(), { size: short }).polar.radius).toBeCloseTo(0.48 * 260 - reserve, 5);
    expect(build(allReady(), { size: { width: 600, height: 400 } }).polar.radius).toBeCloseTo((0.64 * 400) / 2, 5);
  });
});

describe('axisLabelText', () => {
  const axes = (build: Parameters<typeof statesOf>[0]) => toRadarAxes(statesOf(build));
  it.each([
    [
      'scored',
      (key: string) => ready(key as never, { score: 95.4, change: 3.2 }),
      false,
      '{name|throughput}\n{score|95.4} {change|+3.2}',
    ],
    [
      'scored, compact',
      (key: string) => ready(key as never, { score: 95.4, change: 3.2 }),
      true,
      '{name|Throughput}\n{score|95.4}',
    ],
    [
      'suppressed',
      (key: string) => ready(key as never, { score: null }),
      false,
      '{name|throughput}\n{muted|suppressed}',
    ],
    ['pending', () => PENDING, false, '{name|Throughput}\n{muted|loading…}'],
    ['failed', () => FAILED, false, "{name|Throughput}\n{muted|couldn't load}"],
    [
      'incomplete',
      (key: string) => ready(key as never, { score: 90, change: null, incomplete: true }),
      false,
      '{name|throughput}\n{score|90.0} {warn|incomplete}',
    ],
  ])('%s', (_name, build, compact, expected) => {
    expect(axisLabelText(axes(build as never)[0], compact)).toBe(expected);
  });
});

describe('tooltipText', () => {
  it('lists score, coverage, change and the click hint', () => {
    const [first] = toRadarAxes(allReady());
    expect(tooltipText(first)).toBe(
      '<b>throughput</b><br/>Score 85.4 · High<br/>Coverage 100% · Δ +5.2<br/>Click to see details',
    );
  });

  it('gives the suppressed reason and the incomplete note', () => {
    const [first] = toRadarAxes(
      statesOf((key) =>
        ready(key, { score: null, band: null, incomplete: true, suppressedReason: 'coverage 29% < 50% <of> weight' }),
      ),
    );
    const text = tooltipText(first);
    expect(text).toContain('Suppressed: coverage 29% &lt; 50% &lt;of&gt; weight');
    expect(text).toContain('Incomplete: 0 metrics timed out or failed');
  });
});

describe('axisFromClick', () => {
  const axes = toRadarAxes(allReady());
  it.each([
    ['a point', { componentType: 'series', data: { axis: 'flow' } }, 'flow'],
    ['an axis label', { componentType: 'angleAxis', value: 2 }, 'quality'],
    ['the wrapped label', { componentType: 'angleAxis', value: 8 }, 'throughput'],
    ['the loop point', { componentType: 'series', data: {} }, undefined],
  ])('resolves %s', (_name, params, expected) => {
    expect(axisFromClick(params, axes)).toBe(expected);
  });
});

describe('radarDescription', () => {
  it('names the lowest scored axis', () => {
    const states = statesOf((key) => ready(key, { score: key === 'sustainability' ? 83.5 : 95 }));
    expect(radarDescription(toRadarAxes(states))).toBe('Radar of 8 axes. Lowest: sustainability 83.5.');
  });

  it('says so when nothing is scored', () => {
    expect(radarDescription(toRadarAxes(statesOf(() => PENDING)))).toBe('Radar of 8 axes. No axis is scored yet.');
  });
});
