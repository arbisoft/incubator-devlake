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

import { METRIC_STATE } from '@/api/insights';
import { getTheme } from '@/theme/tokens';

import { trendMetric, trendPoint } from '../../__tests__/fixtures';

import { buildTrendOption, trendLabel, trendTooltip } from './trend-option';

type Series = {
  data: (number | null | { value: number; symbol: string })[];
  markLine?: { data: { yAxis: number }[] };
  markArea?: { data: unknown[][] };
};
type Option = { xAxis: { data: string[] }; yAxis: { min?: number; max?: number; scale?: boolean }; series: Series[] };

const theme = getTheme('light');
const input = { name: 'Axis score', unit: 'hours', bandAlpha: 0.06, chart: theme.chart, colors: theme.colors };
const build = (points = [trendPoint()], metricKey: string | null = null) =>
  buildTrendOption({ ...input, points, metricKey }) as unknown as Option;

describe('trendLabel', () => {
  it.each([
    [0, 8, 'W-7'],
    [6, 8, 'W-1'],
    [7, 8, 'Current'],
  ])('labels point %s of %s as %s', (index, count, expected) => {
    expect(trendLabel(index, count)).toBe(expected);
  });
});

describe('buildTrendOption', () => {
  it('plots the axis score with a target line, three bands and a 0-100 axis', () => {
    const option = build([trendPoint({ score: 90 }), trendPoint({ score: null })]);
    expect(option.series[0].data).toEqual([90, null]);
    expect(option.series[0].markLine?.data).toEqual([{ yAxis: 80 }]);
    expect(option.series[0].markArea?.data).toHaveLength(3);
    expect(option.yAxis).toMatchObject({ min: 0, max: 100 });
    expect(option.xAxis.data).toEqual(['W-1', 'Current']);
  });

  it('draws an incomplete point as a hollow warning symbol', () => {
    const [first] = build([trendPoint({ incomplete: true, score: 70 })]).series[0].data;
    expect(first).toMatchObject({ value: 70, symbol: 'emptyCircle' });
  });

  it('plots a metric on its own scale without bands, leaving a gap where it has no value', () => {
    const points = [
      trendPoint({ metrics: [trendMetric({ value: 30 })] }),
      trendPoint({ metrics: [trendMetric({ value: null, state: METRIC_STATE.NO_DATA })] }),
    ];
    const option = build(points, 'lead_time_h_p50');
    expect(option.series[0].data).toEqual([30, null]);
    expect(option.series[0].markArea).toBeUndefined();
    expect(option.yAxis).toEqual({ type: 'value', scale: true });
  });
});

describe('trendTooltip', () => {
  it('gives the week, score, band and coverage', () => {
    expect(trendTooltip(trendPoint(), 6, 8, null, '')).toBe(
      '<b>W-1 · 3 Dec 2026</b><br/>Score 92.8 · High<br/>Coverage 100%',
    );
  });

  it('gives the suppressed reason and the incomplete note', () => {
    const point = trendPoint({ score: null, band: null, suppressedReason: 'coverage 29% < 50%', incomplete: true });
    const text = trendTooltip(point, 7, 8, null, '');
    expect(text).toContain('coverage 29% &lt; 50%');
    expect(text).toContain('Incomplete: a metric timed out or failed');
  });

  it('adds the metric value for a metric view', () => {
    expect(trendTooltip(trendPoint(), 7, 8, 'lead_time_h_p50', 'hours')).toContain('Value 30h<br/>Score 90.0 · High');
  });
});
