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

import { doraRow, tokenRow } from '../__tests__/fixtures';
import { DORA_CHART } from '../chart-constants';
import { COPY } from '../constants';
import { CADENCE, DEFECT_MODE, DORA_METRIC, TOKEN_MODE } from '../dora-constants';
import { buildPoints } from '../utils/dora-series';
import { buildPeriods } from '../utils/periods';

import { buildDoraOption, chartHeightFor, frameMinHeight, type DoraOptionInput } from './dora-option';
import { doraTooltip } from './dora-tooltip';

const theme = getTheme('light');
const periods = buildPeriods('2026-12-10T09:30:00Z', CADENCE.WEEKS_4);
const points = buildPoints(
  periods,
  [
    doraRow({
      period: '2026-12-07',
      deploys: 14,
      prsMerged: 20,
      defectsProdPer100: 10,
      defectsProd: 2,
      defectsStagingPer100: null,
    }),
    doraRow({ period: '2026-11-30', leadTimeP50H: null, defectsProdPer100: null }),
  ],
  [
    tokenRow({ period: '2026-12-07', model: 'claude-opus-4', inputTokens: 600, outputTokens: 0, costUsd: 40 }),
    tokenRow({ period: '2026-12-07', model: 'claude-sonnet-4', inputTokens: 400, outputTokens: 0, costUsd: 20 }),
    tokenRow({ period: '2026-11-30', model: 'claude-sonnet-4', inputTokens: 100, outputTokens: 0, costUsd: 5 }),
  ],
);
const families = ['opus', 'sonnet'] as const;

const input = (overrides: Partial<DoraOptionInput> = {}): DoraOptionInput => ({
  points,
  families: [...families],
  metric: DORA_METRIC.LEAD_TIME,
  tokenMode: TOKEN_MODE.BY_MODEL,
  defects: DEFECT_MODE.BOTH,
  available: { dora: true, tokens: true },
  chart: theme.chart,
  colors: theme.colors,
  ...overrides,
});

const names = (option: ReturnType<typeof buildDoraOption>) => option.series.map(({ name }) => name);

describe('chart heights', () => {
  it.each([
    ['filling, measured above the floor', false, 555, 555],
    ['filling, measured below the floor', false, 100, DORA_CHART.minHeight],
    ['stacked', true, 555, 440],
  ])('chart height, %s', (_name, stacked, measured, expected) => {
    expect(chartHeightFor(stacked, measured, 440)).toBe(expected);
  });

  it('keeps the filling frame at the chart minimum and the stacked frame free', () => {
    expect(frameMinHeight(false)).toBe(DORA_CHART.minHeight);
    expect(frameMinHeight(true)).toBe(0);
  });
});

describe('buildDoraOption', () => {
  it('draws one grid with a category axis and an asterisk on the partial tick', () => {
    const option = buildDoraOption(input());
    expect(option.grid).toMatchObject({ left: 64, top: 24, bottom: 56 });
    expect(option.xAxis.data).toEqual(['11/16', '11/23', '11/30', '12/7*']);
  });

  it.each([
    [DEFECT_MODE.BOTH, 140],
    [DEFECT_MODE.OFF, 72],
  ])('sets the right margin for defects %s', (defects, right) => {
    expect(buildDoraOption(input({ defects })).grid.right).toBe(right);
  });

  it('names three y-axes and shows the defect axis only when defects are on', () => {
    const on = buildDoraOption(input());
    expect(on.yAxis.map((axis) => axis.name)).toEqual([
      COPY.dora.card.metrics.lead_time,
      COPY.dora.card.tokensAxis,
      COPY.dora.card.defectsAxis,
    ]);
    on.yAxis.forEach((axis) => expect(axis.min).toBe(0));
    expect(on.yAxis[0].splitLine).toEqual({ lineStyle: { color: theme.chart.grid } });
    expect(on.yAxis[1].splitLine).toEqual({ show: false });
    expect(on.yAxis[2]).toMatchObject({ show: true, splitLine: { show: false } });
    expect(buildDoraOption(input({ defects: DEFECT_MODE.OFF })).yAxis[2]).toMatchObject({ show: false });
  });

  it('puts the DORA bar, token bars and defect lines on their own axes, with two bar stacks', () => {
    const option = buildDoraOption(input());
    expect(names(option)).toEqual([
      COPY.dora.card.shortMetrics.lead_time,
      'Opus',
      'Sonnet',
      COPY.dora.card.legendDefects.production,
      COPY.dora.card.legendDefects.staging,
    ]);
    expect(option.series.map((item) => item.yAxisIndex)).toEqual([0, 1, 1, 2, 2]);
    expect(option.series.map((item) => ('stack' in item ? item.stack : undefined))).toEqual([
      'dora',
      'tokens',
      'tokens',
      undefined,
      undefined,
    ]);
    expect(option.legend.data).toEqual(names(option));
  });

  it('keeps gaps as nulls and zero counts as zeros', () => {
    const option = buildDoraOption(input());
    expect(option.series[0].data).toEqual([null, null, null, 31]);
    expect(option.series[1].data).toEqual([0, 0, 0, 600]);
  });

  it('draws a single total bar and a production line only', () => {
    const option = buildDoraOption(input({ tokenMode: TOKEN_MODE.TOTAL, defects: DEFECT_MODE.PROD }));
    expect(names(option)).toEqual([
      COPY.dora.card.shortMetrics.lead_time,
      COPY.dora.card.tokensAxis,
      COPY.dora.card.legendDefects.production,
    ]);
    expect(option.series[1].data).toEqual([0, 0, 100, 1000]);
  });

  it('leaves out the series and hides the axes of a query that failed', () => {
    const noDora = buildDoraOption(input({ available: { dora: false, tokens: true } }));
    expect(names(noDora)).toEqual(['Opus', 'Sonnet']);
    expect(noDora.yAxis.map((axis) => axis.show)).toEqual([false, true, false]);
    const noTokens = buildDoraOption(input({ available: { dora: true, tokens: false } }));
    expect(names(noTokens)).toEqual([
      COPY.dora.card.shortMetrics.lead_time,
      COPY.dora.card.legendDefects.production,
      COPY.dora.card.legendDefects.staging,
    ]);
    expect(noTokens.yAxis.map((axis) => axis.show)).toEqual([true, false, true]);
  });

  it('uses the chosen metric for the bars', () => {
    const option = buildDoraOption(input({ metric: DORA_METRIC.CHANGE_FAILURE }));
    expect(option.series[0].data[3]).toBeCloseTo(14, 5);
  });
});

describe('doraTooltip', () => {
  const [, , , last] = points;
  const tooltip = (overrides = {}) =>
    doraTooltip({
      point: last,
      metric: DORA_METRIC.LEAD_TIME,
      tokenMode: TOKEN_MODE.BY_MODEL,
      defects: DEFECT_MODE.BOTH,
      families: [...families],
      available: { dora: true, tokens: true },
      chart: theme.chart,
      colors: theme.colors,
      ...overrides,
    });

  it('shows the heading, partial note, values, families and cost line', () => {
    const html = tooltip();
    expect(html).toContain('Mon 7 Dec 2026');
    expect(html).toContain('Partial: up to 10 Dec 2026');
    expect(html).toContain(COPY.dora.card.clickHint);
    expect(html).toContain('31.0 h');
    expect(html).toContain('Opus');
    expect(html).toContain('600 (60%)');
    expect(html).toContain('10.0 (2)');
    expect(html).toContain(COPY.dora.card.prsTokens);
    expect(html).toContain('20 · 50');
    expect(html).toContain('$60.00 · $3.00');
  });

  it('colours the defect values and hides lines that are off', () => {
    expect(tooltip()).toContain(theme.chart.defectProd);
    const html = tooltip({ defects: DEFECT_MODE.OFF });
    expect(html).not.toContain(COPY.dora.card.escaped('production'));
  });

  it('shows the change in cost per PR against the previous period', () => {
    const [, , previous, current] = points;
    expect(previous.costPerPr).not.toBeNull();
    expect(tooltip({ point: current })).toContain('vs previous');
  });

  it('drops the lines of a failed query', () => {
    const html = tooltip({ available: { dora: true, tokens: false } });
    expect(html).not.toContain(COPY.dora.card.tokensTotal);
    expect(html).not.toContain(COPY.dora.card.costLine);
  });
});
