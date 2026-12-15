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

import {
  buildDoraOption,
  chartHeightFor,
  frameMinHeight,
  minChartHeight,
  panelIds,
  panelLayout,
  type DoraOptionInput,
} from './dora-option';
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
  height: 440,
  available: { dora: true, tokens: true },
  chart: theme.chart,
  colors: theme.colors,
  ...overrides,
});

const names = (option: ReturnType<typeof buildDoraOption>) => option.series.map(({ name }) => name);

describe('panelLayout', () => {
  const band = DORA_CHART.titleLineHeight + DORA_CHART.titleGap;
  const fixed = DORA_CHART.topPad + DORA_CHART.legendHeight + DORA_CHART.tickHeight;
  const { dora: minDora, tokens: minTokens, defects: minDefects } = DORA_CHART.minHeights;
  const minTotal = minDora + minTokens + minDefects;

  it('gives each panel its minimum plus a 130/150/90 share of the rest, without overlap', () => {
    const [dora, tokens, defects] = panelLayout(440, panelIds(DEFECT_MODE.BOTH));
    const extra = 440 - fixed - 3 * (band + DORA_CHART.panelGap) - minTotal;
    expect(dora.height).toBeCloseTo(minDora + (extra * 130) / 370, 5);
    expect(tokens.height).toBeCloseTo(minTokens + (extra * 150) / 370, 5);
    expect(defects.height).toBeCloseTo(minDefects + (extra * 90) / 370, 5);
    expect(tokens.top - band).toBeGreaterThanOrEqual(dora.top + dora.height);
    expect(defects.top + defects.height).toBeLessThanOrEqual(440 - DORA_CHART.legendHeight - DORA_CHART.tickHeight);
  });

  it('falls back to the minimum heights when the measured height is too small', () => {
    const boxes = panelLayout(100, panelIds(DEFECT_MODE.BOTH));
    expect(boxes.map(({ height }) => height)).toEqual([minDora, minTokens, minDefects]);
  });

  it('drops the third panel when defects are off', () => {
    expect(panelIds(DEFECT_MODE.OFF)).toEqual(['dora', 'tokens']);
    expect(panelLayout(440, panelIds(DEFECT_MODE.OFF))).toHaveLength(2);
  });

  it.each([
    ['stacked, defects on', true, DEFECT_MODE.BOTH, 440],
    ['stacked, defects off', true, DEFECT_MODE.OFF, 350],
    ['filling, defects off', false, DEFECT_MODE.OFF, 555],
  ])('chart height, %s', (_name, stacked, defects, expected) => {
    expect(chartHeightFor(stacked, 555, 440, defects)).toBe(expected);
  });

  it('never fills below the height the panel minimums need', () => {
    const ids = panelIds(DEFECT_MODE.BOTH);
    expect(chartHeightFor(false, 100, 440, DEFECT_MODE.BOTH)).toBe(minChartHeight(ids));
    const boxes = panelLayout(minChartHeight(ids), ids);
    const last = boxes[boxes.length - 1];
    expect(last.top + last.height).toBeLessThanOrEqual(
      minChartHeight(ids) - DORA_CHART.legendHeight - DORA_CHART.tickHeight,
    );
  });
});

describe('frameMinHeight', () => {
  it.each([
    ['filling, defects on', false, DEFECT_MODE.BOTH],
    ['filling, defects off', false, DEFECT_MODE.OFF],
  ])('is the chart minimum so the card grows, %s', (_name, stacked, defects) => {
    expect(frameMinHeight(stacked, defects)).toBe(minChartHeight(panelIds(defects)));
  });

  it('is zero when stacked, where the chart sets its own height', () => {
    expect(frameMinHeight(true, DEFECT_MODE.BOTH)).toBe(0);
  });
});

describe('buildDoraOption', () => {
  it('draws three aligned grids sharing the x categories, with an asterisk on the partial tick', () => {
    const option = buildDoraOption(input());
    expect(option.grid).toHaveLength(3);
    option.xAxis.forEach((axis) => expect(axis.data).toEqual(['11/16', '11/23', '11/30', '12/7*']));
    expect(option.xAxis.map((axis) => axis.axisLabel.show)).toEqual([false, false, true]);
    expect(option.title.map((title) => title.text)).toEqual([
      COPY.dora.card.metrics.lead_time,
      COPY.dora.card.tokensPanel,
      COPY.dora.card.defectsPanel,
    ]);
  });

  it('keeps each title inside the band above its grid and limits the y ticks', () => {
    const option = buildDoraOption(input());
    option.title.forEach((title, index) => {
      expect(title.top + DORA_CHART.titleLineHeight).toBeLessThanOrEqual(option.grid[index].top);
    });
    option.yAxis.forEach((axis) => expect(axis).toMatchObject({ min: 0, splitNumber: 2 }));
  });

  it('stacks one bar per active model family, with a series per defect line', () => {
    const option = buildDoraOption(input());
    expect(names(option)).toEqual([
      COPY.dora.card.shortMetrics.lead_time,
      'Opus',
      'Sonnet',
      COPY.dora.card.legendDefects.production,
      COPY.dora.card.legendDefects.staging,
    ]);
    expect(option.series.filter((item) => 'stack' in item && item.stack === 'tokens')).toHaveLength(2);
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
      COPY.dora.card.tokensPanel,
      COPY.dora.card.legendDefects.production,
    ]);
    expect(option.series[1].data).toEqual([0, 0, 100, 1000]);
  });

  it('removes the defect grid and lines when defects are off', () => {
    const option = buildDoraOption(input({ defects: DEFECT_MODE.OFF }));
    expect(option.grid).toHaveLength(2);
    expect(names(option)).not.toContain(COPY.dora.card.legendDefects.production);
  });

  it('leaves out the series of a query that failed', () => {
    expect(names(buildDoraOption(input({ available: { dora: false, tokens: true } })))).toEqual(['Opus', 'Sonnet']);
    expect(names(buildDoraOption(input({ available: { dora: true, tokens: false } })))).toEqual([
      COPY.dora.card.shortMetrics.lead_time,
      COPY.dora.card.legendDefects.production,
      COPY.dora.card.legendDefects.staging,
    ]);
  });

  it('uses the chosen metric for the bars', () => {
    const option = buildDoraOption(input({ metric: DORA_METRIC.CHANGE_FAILURE }));
    expect(option.series[0].data[3]).toBeCloseTo(14, 5);
  });
});

describe('empty panel notes', () => {
  const blank = (change: Partial<(typeof points)[number]>) => points.map((point) => ({ ...point, ...change }));
  const notes = (option: ReturnType<typeof buildDoraOption>) => option.graphic.map(({ id, style }) => [id, style.text]);

  it('draws no note when every panel has data', () => {
    expect(buildDoraOption(input()).graphic).toEqual([]);
  });

  it.each([
    ['dora', { leadTimeP50H: null }],
    ['tokens', { tokens: 0 }],
    ['defects', { defectsProdPer100: null, defectsStagingPer100: null }],
  ])('draws the %s panel note when that panel has no value in the range', (panel, change) => {
    const option = buildDoraOption(input({ points: blank(change) }));
    expect(notes(option)).toEqual([[`empty-${panel}`, COPY.dora.card.panelEmpty]]);
  });

  it('draws no note for a panel whose query failed', () => {
    const option = buildDoraOption(
      input({ points: blank({ leadTimeP50H: null }), available: { dora: false, tokens: true } }),
    );
    expect(option.graphic).toEqual([]);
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
