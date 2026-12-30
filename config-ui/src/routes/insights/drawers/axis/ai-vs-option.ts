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

import type { AiVsOtherRow } from '@/api/insights';
import type { AppTheme } from '@/theme/tokens';

import { AI_VS_CHART } from '../../chart-constants';
import { COPY } from '../../constants';
import { AI_VS_ORDER, axisMax, formatAiVsValue, ratioColor, ratioOf } from '../../utils/ai-vs';
import { formatRatioTimes } from '../../utils/format';

const AI_VS_COPY = COPY.dora.aiVs;

export type AiVsOptionInput = { rows: AiVsOtherRow[]; chart: AppTheme['chart']; colors: AppTheme['colors'] };

export const orderRows = (rows: AiVsOtherRow[]): AiVsOtherRow[] =>
  AI_VS_ORDER.flatMap((metric) => rows.filter((row) => row.metric === metric));

export const aiVsTooltip = (row: AiVsOtherRow): string => {
  const ratio = ratioOf(row);
  return [
    `<b>${AI_VS_COPY.labels[row.metric]}</b>`,
    AI_VS_COPY.ai(formatAiVsValue(row.metric, row.ai)),
    AI_VS_COPY.other(formatAiVsValue(row.metric, row.other)),
    ...(ratio === null ? [] : [AI_VS_COPY.ratio(formatRatioTimes(ratio), ratio <= 1)]),
  ].join('<br/>');
};

export const buildAiVsOption = ({ rows, chart, colors }: AiVsOptionInput) => {
  const ordered = orderRows(rows);
  const ratios = ordered.map(ratioOf);
  return {
    aria: { enabled: true, label: { description: AI_VS_COPY.chartLabel } },
    grid: {
      left: AI_VS_CHART.gridLeft,
      right: AI_VS_CHART.gridRight,
      top: AI_VS_CHART.gridTop,
      bottom: AI_VS_CHART.gridBottom,
    },
    tooltip: {
      trigger: 'item',
      confine: true,
      formatter: ({ dataIndex }: { dataIndex: number }) => aiVsTooltip(ordered[dataIndex]),
    },
    xAxis: {
      type: 'value',
      min: 0,
      max: axisMax(ratios),
      interval: AI_VS_CHART.axisStep,
      axisLabel: { color: colors.textSecondary, formatter: AI_VS_COPY.axisTick },
      splitLine: { lineStyle: { color: chart.grid } },
    },
    yAxis: {
      type: 'category',
      inverse: true,
      data: ordered.map((row) => AI_VS_COPY.labels[row.metric]),
      axisLabel: { color: colors.text, width: AI_VS_CHART.gridLeft, overflow: 'break' },
      axisTick: { show: false },
    },
    series: [
      {
        type: 'bar',
        barMaxWidth: AI_VS_CHART.barMaxHeight,
        data: ratios.map((ratio) => ({
          value: ratio ?? 0,
          itemStyle: {
            color: ratio === null ? chart.muted : ratioColor(ratio, chart),
            borderRadius: [0, AI_VS_CHART.barRadius, AI_VS_CHART.barRadius, 0],
          },
        })),
        label: {
          show: true,
          position: 'right',
          color: colors.text,
          fontSize: AI_VS_CHART.labelSize,
          formatter: ({ dataIndex }: { dataIndex: number }) => formatRatioTimes(ratios[dataIndex]),
        },
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { type: 'dashed', width: AI_VS_CHART.parityWidth, color: chart.target },
          label: {
            formatter: AI_VS_COPY.parity,
            position: 'start',
            color: colors.textSecondary,
            fontSize: AI_VS_CHART.labelSize,
          },
          data: [{ xAxis: AI_VS_CHART.parity }],
        },
      },
    ],
  };
};
