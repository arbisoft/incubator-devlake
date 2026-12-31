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

import dayjs from 'dayjs';

import type { TrendMetric, TrendPoint } from '@/api/insights';
import { withAlpha } from '@/theme/chart-theme';
import type { AppTheme } from '@/theme/tokens';

import { TREND } from '../../chart-constants';
import { COPY, DEFAULT_TARGET } from '../../constants';
import { escapeHtml } from '../../utils/escape-html';
import { formatCoverage, formatScore, formatValue, formatBand } from '../../utils/format';

export type TrendOptionInput = {
  points: TrendPoint[];
  metricKey: string | null;
  unit: string;
  name: string;
  target?: number;
  bandAlpha: number;
  chart: AppTheme['chart'];
  colors: AppTheme['colors'];
};

const TREND_COPY = COPY.drawer.trend;

export const trendLabel = (index: number, count: number): string =>
  index === count - 1 ? TREND.label.current : `${TREND.label.prefix}${count - 1 - index}`;

const metricOf = (point: TrendPoint, key: string | null): TrendMetric | undefined =>
  key === null ? undefined : point.metrics.find((metric) => metric.key === key);

const pointValue = (point: TrendPoint, key: string | null): number | null =>
  key === null ? point.score : (metricOf(point, key)?.value ?? null);

export const trendTooltip = (
  point: TrendPoint,
  index: number,
  count: number,
  key: string | null,
  unit: string,
): string => {
  const head = `<b>${trendLabel(index, count)} · ${dayjs(point.end).format(TREND.dateFormat)}</b>`;
  const metric = metricOf(point, key);
  const score = key === null ? point : metric;
  const band = formatBand(score?.band);
  const lines = [
    head,
    ...(key === null ? [] : [TREND_COPY.tooltipValue(formatValue(metric?.value, unit))]),
    TREND_COPY.tooltipScore(formatScore(score?.score), band),
    TREND_COPY.tooltipCoverage(formatCoverage(point.coverage)),
    ...(point.score === null && point.suppressedReason ? [escapeHtml(point.suppressedReason)] : []),
    ...(point.incomplete ? [TREND_COPY.tooltipIncomplete] : []),
  ];
  return lines.join('<br/>');
};

const bands = ({ chart, bandAlpha }: Pick<TrendOptionInput, 'chart' | 'bandAlpha'>) => {
  const { status } = chart;
  return [
    [0, TREND.bandErrorTo, status.critical],
    [TREND.bandErrorTo, TREND.bandWarningTo, status.warning],
    [TREND.bandWarningTo, TREND.axisMax, status.good],
  ].map(([from, to, color]) => [
    { yAxis: from, itemStyle: { color: withAlpha(color as string, bandAlpha) } },
    { yAxis: to },
  ]);
};

export const buildTrendOption = (input: TrendOptionInput) => {
  const { points, metricKey, unit, name, target = DEFAULT_TARGET, chart, colors } = input;
  const axisMode = metricKey === null;
  const labels = points.map((_, index) => trendLabel(index, points.length));
  const data = points.map((point) =>
    axisMode && point.incomplete && point.score !== null
      ? { value: point.score, symbol: 'emptyCircle', itemStyle: { color: chart.status.warning } }
      : pointValue(point, metricKey),
  );
  return {
    aria: { enabled: true, label: { description: TREND_COPY.chartLabel(name) } },
    grid: TREND.grid,
    tooltip: {
      trigger: 'axis',
      confine: true,
      formatter: (params: { dataIndex: number }[]) =>
        trendTooltip(points[params[0].dataIndex], params[0].dataIndex, points.length, metricKey, unit),
    },
    xAxis: { type: 'category', data: labels, boundaryGap: false },
    yAxis: axisMode ? { type: 'value', min: 0, max: TREND.axisMax } : { type: 'value', scale: true },
    series: [
      {
        type: 'line',
        name,
        data,
        connectNulls: false,
        symbol: 'circle',
        symbolSize: TREND.symbolSize,
        lineStyle: { width: TREND.lineWidth, color: chart.current },
        itemStyle: { color: chart.current },
        ...(axisMode
          ? {
              markLine: {
                silent: true,
                symbol: 'none',
                lineStyle: { type: 'dashed', width: TREND.targetWidth, color: chart.target },
                label: {
                  formatter: TREND_COPY.target,
                  position: 'insideEndTop',
                  color: colors.textSecondary,
                  fontSize: TREND.markLabelSize,
                },
                data: [{ yAxis: target }],
              },
              markArea: { silent: true, data: bands(input) },
            }
          : {}),
      },
    ],
  };
};
