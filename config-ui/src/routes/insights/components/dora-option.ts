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

import type { AppTheme } from '@/theme/tokens';

import { DORA_CHART, DORA_PANEL } from '../chart-constants';
import { COPY } from '../constants';
import { DEFECT_MODE, FAMILY_ORDER, TOKEN_MODE } from '../dora-constants';
import type { DefectMode, DoraMetric, ModelFamily, TokenMode } from '../types';
import { doraLabel, doraShortLabel, doraValue } from '../utils/dora-metrics';
import type { PeriodPoint } from '../utils/dora-series';
import { formatTokens } from '../utils/format';
import { formatTick } from '../utils/periods';

import { doraTooltip, tooltipMinWidthCss } from './dora-tooltip';

type PanelId = (typeof DORA_PANEL)[keyof typeof DORA_PANEL];
export type PanelBox = { id: PanelId; top: number; height: number };

export type DoraOptionInput = {
  points: PeriodPoint[];
  families: ModelFamily[];
  metric: DoraMetric;
  tokenMode: TokenMode;
  defects: DefectMode;
  height: number;
  available: { dora: boolean; tokens: boolean };
  chart: AppTheme['chart'];
  colors: AppTheme['colors'];
};

const C = COPY.dora.card;
const NO_REVEAL = { emphasis: { focus: 'none' } } as const;

export const panelIds = (defects: DefectMode): PanelId[] =>
  defects === DEFECT_MODE.OFF
    ? [DORA_PANEL.DORA, DORA_PANEL.TOKENS]
    : [DORA_PANEL.DORA, DORA_PANEL.TOKENS, DORA_PANEL.DEFECTS];

// Grid boxes in pixels: each panel gets its minimum, the rest of the height splits 130/150/90.
export const panelLayout = (height: number, ids: PanelId[]): PanelBox[] => {
  const { weights, minHeights, topPad, titleLineHeight, titleGap, panelGap, legendHeight, tickHeight } = DORA_CHART;
  const band = titleLineHeight + titleGap;
  const minTotal = ids.reduce((sum, id) => sum + minHeights[id], 0);
  const room = height - topPad - legendHeight - tickHeight - ids.length * (band + panelGap) - minTotal;
  const extra = Math.max(0, room);
  const weightTotal = ids.reduce((sum, id) => sum + weights[id], 0);
  let top = topPad;
  return ids.map((id) => {
    const panelHeight = minHeights[id] + (extra * weights[id]) / weightTotal;
    const box = { id, top: top + band, height: panelHeight };
    top += band + panelHeight + panelGap;
    return box;
  });
};

// The smallest chart that keeps every panel at its minimum height.
export const minChartHeight = (ids: PanelId[]): number => {
  const { topPad, legendHeight, tickHeight, titleLineHeight, titleGap, panelGap, minHeights } = DORA_CHART;
  const panels = ids.reduce((sum, id) => sum + minHeights[id] + titleLineHeight + titleGap + panelGap, 0);
  return topPad + legendHeight + tickHeight + panels;
};

export const chartHeightFor = (stacked: boolean, measured: number, stackedHeight: number, defects: DefectMode) => {
  if (!stacked) return Math.max(measured, minChartHeight(panelIds(defects)));
  return defects === DEFECT_MODE.OFF ? stackedHeight - DORA_CHART.weights.defects : stackedHeight;
};

// The filling frame never shrinks below the chart's minimum, so the card grows instead of overlapping its caption.
export const frameMinHeight = (stacked: boolean, defects: DefectMode): number =>
  stacked ? 0 : minChartHeight(panelIds(defects));

const panelTitle = (id: PanelId, metric: DoraMetric): string => {
  if (id === DORA_PANEL.DORA) return doraLabel(metric);
  return id === DORA_PANEL.TOKENS ? C.tokensPanel : C.defectsPanel;
};

const titleFor = (box: PanelBox, input: DoraOptionInput) => {
  const { gridLeft, titleSize, titleWeight, titleLineHeight, titleGap } = DORA_CHART;
  return {
    text: panelTitle(box.id, input.metric),
    left: gridLeft,
    top: box.top - titleLineHeight - titleGap,
    textStyle: {
      fontSize: titleSize,
      fontWeight: titleWeight,
      lineHeight: titleLineHeight,
      color: input.colors.textSecondary,
    },
  };
};

const yAxisFor = (box: PanelBox, index: number, input: DoraOptionInput) => ({
  type: 'value',
  gridIndex: index,
  min: 0,
  splitNumber: DORA_CHART.splitNumber,
  axisLabel: {
    color: input.colors.textSecondary,
    formatter: box.id === DORA_PANEL.TOKENS ? (value: number) => formatTokens(value) : undefined,
  },
  splitLine: { lineStyle: { color: input.chart.grid } },
});

const barBase = (index: number) => ({
  type: 'bar',
  xAxisIndex: index,
  yAxisIndex: index,
  barMaxWidth: DORA_CHART.barMaxWidth,
  ...NO_REVEAL,
});

const doraSeries = ({ points, metric, chart }: DoraOptionInput) => ({
  ...barBase(0),
  name: doraShortLabel(metric),
  data: points.map((point) => doraValue(metric, point)),
  itemStyle: { color: chart.dora, borderRadius: [DORA_CHART.barRadius, DORA_CHART.barRadius, 0, 0] },
});

const seam = (colors: AppTheme['colors']) => ({ borderColor: colors.bgContainer, borderWidth: DORA_CHART.seam });

const tokenSeries = ({ points, families, tokenMode, chart, colors }: DoraOptionInput) => {
  if (tokenMode === TOKEN_MODE.TOTAL) {
    return [
      {
        ...barBase(1),
        name: C.tokensPanel,
        data: points.map((point) => point.tokens),
        itemStyle: { color: chart.models.total },
      },
    ];
  }
  return FAMILY_ORDER.filter((family) => families.includes(family)).map((family) => ({
    ...barBase(1),
    name: C.families[family],
    stack: DORA_PANEL.TOKENS,
    data: points.map((point) => point.byFamily[family]),
    itemStyle: { color: chart.models[family], ...seam(colors) },
  }));
};

const defectLine = (name: string, data: (number | null)[], color: string, width: number, dash?: readonly number[]) => ({
  type: 'line',
  xAxisIndex: 2,
  yAxisIndex: 2,
  name,
  data,
  connectNulls: false,
  symbol: 'circle',
  symbolSize: DORA_CHART.symbolSize,
  lineStyle: { width, color, type: dash ? [...dash] : 'solid' },
  itemStyle: { color },
});

const defectSeries = ({ points, defects, chart }: DoraOptionInput) => [
  defectLine(
    C.legendDefects.production,
    points.map((point) => point.defectsProdPer100),
    chart.defectProd,
    DORA_CHART.prodWidth,
  ),
  ...(defects === DEFECT_MODE.BOTH
    ? [
        defectLine(
          C.legendDefects.staging,
          points.map((point) => point.defectsStagingPer100),
          chart.defectStaging,
          DORA_CHART.stagingWidth,
          DORA_CHART.stagingDash,
        ),
      ]
    : []),
];

const hasValue = (values: (number | null)[]) => values.some((value) => value !== null);

// Which panels have something to draw in this range.
const panelHasData = (id: PanelId, { points, metric, defects }: DoraOptionInput): boolean => {
  if (id === DORA_PANEL.DORA) return hasValue(points.map((point) => doraValue(metric, point)));
  if (id === DORA_PANEL.TOKENS) return points.some((point) => point.tokens > 0);
  const staging = defects === DEFECT_MODE.BOTH ? points.map((point) => point.defectsStagingPer100) : [];
  return hasValue([...points.map((point) => point.defectsProdPer100), ...staging]);
};

const emptyNotes = (boxes: PanelBox[], input: DoraOptionInput) => {
  const { available, colors } = input;
  const { noteSize, noteLineHeight } = DORA_CHART;
  return boxes
    .filter(({ id }) => (id === DORA_PANEL.TOKENS ? available.tokens : available.dora) && !panelHasData(id, input))
    .map(({ id, top, height: boxHeight }) => ({
      id: `empty-${id}`,
      type: 'text',
      silent: true,
      left: 'center',
      top: top + (boxHeight - noteLineHeight) / 2,
      style: { text: C.panelEmpty, fontSize: noteSize, lineHeight: noteLineHeight, fill: colors.textTertiary },
    }));
};

export const buildDoraOption = (input: DoraOptionInput) => {
  const { points, defects, height, available, colors, chart } = input;
  const boxes = panelLayout(height, panelIds(defects));
  const series = [
    ...(available.dora ? [doraSeries(input)] : []),
    ...(available.tokens ? tokenSeries(input) : []),
    ...(available.dora && defects !== DEFECT_MODE.OFF ? defectSeries(input) : []),
  ];
  const ticks = points.map(({ period }) => formatTick(period, C.partialTick));
  const last = boxes.length - 1;
  return {
    aria: { enabled: true, label: { description: C.chartLabel } },
    graphic: emptyNotes(boxes, input),
    title: boxes.map((box) => titleFor(box, input)),
    grid: boxes.map(({ top, height: boxHeight }) => ({
      left: DORA_CHART.gridLeft,
      right: DORA_CHART.gridRight,
      top,
      height: boxHeight,
    })),
    xAxis: boxes.map((_, index) => ({
      type: 'category',
      gridIndex: index,
      data: ticks,
      axisLabel: { show: index === last, color: colors.textSecondary },
      axisTick: { show: index === last },
      axisPointer: { type: 'shadow' },
    })),
    yAxis: boxes.map((box, index) => yAxisFor(box, index, input)),
    axisPointer: { link: [{ xAxisIndex: 'all' }] },
    tooltip: {
      trigger: 'axis',
      confine: true,
      axisPointer: { type: 'shadow' },
      extraCssText: tooltipMinWidthCss,
      formatter: (params: { dataIndex: number }[]) =>
        doraTooltip({
          point: points[params[0].dataIndex],
          metric: input.metric,
          tokenMode: input.tokenMode,
          defects,
          families: input.families,
          available,
          chart,
          colors,
        }),
    },
    legend: {
      type: 'scroll',
      bottom: 0,
      icon: 'roundRect',
      itemWidth: DORA_CHART.legendIconWidth,
      itemHeight: DORA_CHART.legendIconHeight,
      textStyle: { fontSize: DORA_CHART.legendSize, color: colors.textSecondary },
      data: series.map(({ name }) => name),
    },
    series,
  };
};
