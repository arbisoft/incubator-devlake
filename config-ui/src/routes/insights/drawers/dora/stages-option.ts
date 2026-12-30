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

import type { DoraStagesRow } from '@/api/insights';
import type { AppTheme } from '@/theme/tokens';

import { STAGES_CHART } from '../../chart-constants';
import { COPY, PERCENT } from '../../constants';
import { formatFixed, formatValue } from '../../utils/format';
import { stageHours, stageTotal } from '../../utils/stage-insight';

const STAGES_COPY = COPY.dora.drawer.stages;
export const STAGE_KEYS = ['coding', 'pickup', 'review', 'deploy'] as const;
const ROWS = [STAGES_COPY.previous, STAGES_COPY.current] as const;
const TOTAL_SERIES = 'total';
const HOUR_DECIMALS = 1;

export type StagesOptionInput = {
  current: DoraStagesRow | undefined;
  previous: DoraStagesRow | undefined;
  chart: AppTheme['chart'];
  colors: AppTheme['colors'];
};

const hoursOf = (row: DoraStagesRow | undefined, index: number): number | null =>
  row && row.n > 0 ? (stageHours(row)[index] ?? 0) : null;

const totalLabel = (row: DoraStagesRow | undefined): string =>
  row && row.n > 0 ? formatValue(stageTotal(row), 'hours') : STAGES_COPY.noData;

// Whether a segment is wide enough, as a share of its own row, to carry its hours.
export const showsLabel = (hours: number | null, total: number): boolean =>
  hours !== null && total > 0 && hours / total >= STAGES_CHART.labelMinShare;

export const stageTooltip = (name: string, hours: number, total: number): string =>
  `${name}: ${formatFixed(hours, HOUR_DECIMALS)} h (${Math.round((hours / total) * PERCENT)}%)`;

export const buildStagesOption = ({ current, previous, chart, colors }: StagesOptionInput) => {
  const rows = [previous, current];
  const totals = rows.map((row) => (row ? stageTotal(row) : 0));
  const stageSeries = STAGE_KEYS.map((key, index) => ({
    type: 'bar',
    name: STAGES_COPY.names[key],
    stack: 'stages',
    barWidth: STAGES_CHART.barHeight,
    data: rows.map((row) => hoursOf(row, index)),
    itemStyle: { color: chart.stages[key] },
    label: {
      show: true,
      color: colors.textInverse,
      fontSize: STAGES_CHART.labelSize,
      formatter: ({ value, dataIndex }: { value: number | null; dataIndex: number }) =>
        showsLabel(value, totals[dataIndex]) ? formatValue(value, 'hours') : '',
    },
  }));
  return {
    aria: { enabled: true, label: { description: STAGES_COPY.chartLabel } },
    grid: { left: STAGES_CHART.labelWidth, right: STAGES_CHART.totalWidth, top: 0, bottom: 0 },
    tooltip: {
      trigger: 'item',
      confine: true,
      formatter: ({ seriesName, value, dataIndex }: { seriesName: string; value: number; dataIndex: number }) =>
        seriesName === TOTAL_SERIES ? '' : stageTooltip(seriesName, value, totals[dataIndex]),
    },
    xAxis: { type: 'value', show: false, max: Math.max(...totals, 1) },
    yAxis: {
      type: 'category',
      data: ROWS,
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: colors.textSecondary, fontSize: STAGES_CHART.labelSize },
    },
    series: [
      ...stageSeries,
      {
        type: 'bar',
        name: TOTAL_SERIES,
        stack: 'stages',
        data: rows.map((row) => (row ? 0 : null)),
        silent: true,
        label: {
          show: true,
          position: 'right',
          color: colors.text,
          fontSize: STAGES_CHART.labelSize,
          formatter: ({ dataIndex }: { dataIndex: number }) => totalLabel(rows[dataIndex]),
        },
      },
    ],
  };
};
