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

import { DORA_CHART } from '../chart-constants';
import { COPY } from '../constants';
import { DEFECT_MODE, FAMILY_ORDER, TOKEN_MODE } from '../dora-constants';
import type { DefectMode, DoraMetric, ModelFamily, TokenMode } from '../types';
import { doraLabel, doraShortLabel, doraValue } from '../utils/dora-metrics';
import type { PeriodPoint } from '../utils/dora-series';
import { formatTokens } from '../utils/format';
import { formatTick } from '../utils/periods';

import { doraTooltip, tooltipMinWidthCss } from './dora-tooltip';

export type DoraOptionInput = {
  points: PeriodPoint[];
  families: ModelFamily[];
  metric: DoraMetric;
  tokenMode: TokenMode;
  defects: DefectMode;
  available: { dora: boolean; tokens: boolean };
  chart: AppTheme['chart'];
  colors: AppTheme['colors'];
};

const CARD_COPY = COPY.dora.card;
const TOP_RADIUS = [DORA_CHART.barRadius, DORA_CHART.barRadius, 0, 0];
const NO_REVEAL = { emphasis: { focus: 'none' } } as const;

export const chartHeightFor = (stacked: boolean, measured: number, stackedHeight: number) =>
  stacked ? stackedHeight : Math.max(measured, DORA_CHART.minHeight);

// The filling frame never shrinks below the chart's minimum, so the card grows instead of overlapping its caption.
export const frameMinHeight = (stacked: boolean): number => (stacked ? 0 : DORA_CHART.minHeight);

const axisBase = (colors: AppTheme['colors']) => ({
  type: 'value',
  min: 0,
  axisLabel: { color: colors.textSecondary },
  nameTextStyle: {
    color: colors.textSecondary,
    fontSize: DORA_CHART.axisNameSize,
    fontWeight: DORA_CHART.axisNameWeight,
  },
});

// An axis shows only when its series loaded, so a failed query leaves no empty scale behind.
const yAxes = ({ metric, defects, available, chart, colors }: DoraOptionInput) => [
  {
    ...axisBase(colors),
    show: available.dora,
    name: doraLabel(metric),
    nameLocation: 'middle',
    nameGap: DORA_CHART.leftNameGap,
    splitLine: { lineStyle: { color: chart.grid } },
  },
  {
    ...axisBase(colors),
    show: available.tokens,
    name: CARD_COPY.tokensAxis,
    nameLocation: 'middle',
    nameGap: DORA_CHART.rightNameGap,
    splitLine: { show: false },
    axisLabel: { color: colors.textSecondary, formatter: (value: number) => formatTokens(value) },
  },
  {
    ...axisBase(colors),
    name: CARD_COPY.defectsAxis,
    offset: DORA_CHART.defectAxisOffset,
    show: available.dora && defects !== DEFECT_MODE.OFF,
    splitLine: { show: false },
  },
];

const barBase = (yAxisIndex: number) => ({
  type: 'bar',
  yAxisIndex,
  barMaxWidth: DORA_CHART.barMaxWidth,
  ...NO_REVEAL,
});

const doraSeries = ({ points, metric, chart }: DoraOptionInput) => ({
  ...barBase(0),
  name: doraShortLabel(metric),
  stack: 'dora',
  data: points.map((point) => doraValue(metric, point)),
  itemStyle: { color: chart.dora, borderRadius: TOP_RADIUS },
});

const seam = (colors: AppTheme['colors']) => ({ borderColor: colors.bgContainer, borderWidth: DORA_CHART.seam });

const tokenSeries = ({ points, families, tokenMode, chart, colors }: DoraOptionInput) => {
  if (tokenMode === TOKEN_MODE.TOTAL) {
    return [
      {
        ...barBase(1),
        name: CARD_COPY.tokensAxis,
        stack: 'tokens',
        data: points.map((point) => point.tokens),
        itemStyle: { color: chart.models.total, borderRadius: TOP_RADIUS },
      },
    ];
  }
  const active = FAMILY_ORDER.filter((family) => families.includes(family));
  return active.map((family, index) => ({
    ...barBase(1),
    name: CARD_COPY.families[family],
    stack: 'tokens',
    data: points.map((point) => point.byFamily[family]),
    itemStyle: {
      color: chart.models[family],
      ...seam(colors),
      borderRadius: index === active.length - 1 ? TOP_RADIUS : 0,
    },
  }));
};

const defectLine = (name: string, data: (number | null)[], color: string, width: number, dash?: readonly number[]) => ({
  type: 'line',
  yAxisIndex: 2,
  z: DORA_CHART.defectZ,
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
    CARD_COPY.legendDefects.production,
    points.map((point) => point.defectsProdPer100),
    chart.defectProd,
    DORA_CHART.prodWidth,
  ),
  ...(defects === DEFECT_MODE.BOTH
    ? [
        defectLine(
          CARD_COPY.legendDefects.staging,
          points.map((point) => point.defectsStagingPer100),
          chart.defectStaging,
          DORA_CHART.stagingWidth,
          DORA_CHART.stagingDash,
        ),
      ]
    : []),
];

export const buildDoraOption = (input: DoraOptionInput) => {
  const { points, defects, available, colors, chart } = input;
  const series = [
    ...(available.dora ? [doraSeries(input)] : []),
    ...(available.tokens ? tokenSeries(input) : []),
    ...(available.dora && defects !== DEFECT_MODE.OFF ? defectSeries(input) : []),
  ];
  const ticks = points.map(({ period }) => formatTick(period, CARD_COPY.partialTick));
  return {
    aria: { enabled: true, label: { description: CARD_COPY.chartLabel } },
    grid: {
      left: DORA_CHART.gridLeft,
      right: available.dora && defects !== DEFECT_MODE.OFF ? DORA_CHART.gridRightDefects : DORA_CHART.gridRight,
      top: DORA_CHART.gridTop,
      bottom: DORA_CHART.gridBottom,
    },
    xAxis: {
      type: 'category',
      data: ticks,
      axisLabel: { color: colors.textSecondary },
      axisPointer: { type: 'shadow' },
    },
    yAxis: yAxes(input),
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
