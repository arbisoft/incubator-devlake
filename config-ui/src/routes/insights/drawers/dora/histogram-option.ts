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

import { CYCLE_BUCKET, type CycleTimeBucket, type CycleTimeHistogramRow } from '@/api/insights';
import type { AppTheme } from '@/theme/tokens';

import { HISTOGRAM_CHART } from '../../chart-constants';
import { COPY, PERCENT } from '../../constants';
import { formatCount, formatShare } from '../../utils/format';

const HISTOGRAM_COPY = COPY.dora.drawer.histogram;
const BUCKET_ORDER: CycleTimeBucket[] = Object.values(CYCLE_BUCKET);

export type HistogramOptionInput = {
  rows: CycleTimeHistogramRow[];
  chart: AppTheme['chart'];
  colors: AppTheme['colors'];
};

// First three buckets good, the 1-7d bucket the primary colour, then warning and critical.
export const bucketColor = (bucket: CycleTimeBucket, chart: AppTheme['chart']): string => {
  switch (bucket) {
    case CYCLE_BUCKET.D1_TO_W1:
      return chart.current;
    case CYCLE_BUCKET.W1_TO_W4:
      return chart.status.warning;
    case CYCLE_BUCKET.GTE_4W:
      return chart.status.critical;
    default:
      return chart.status.good;
  }
};

export const buildHistogramOption = ({ rows, chart, colors }: HistogramOptionInput) => {
  const byBucket = new Map(rows.map((row) => [row.bucket, row]));
  const data = BUCKET_ORDER.map((bucket) => {
    const row = byBucket.get(bucket);
    return {
      value: (row?.share ?? 0) * PERCENT,
      prs: row?.prs ?? 0,
      share: row?.share ?? 0,
      itemStyle: {
        color: bucketColor(bucket, chart),
        borderRadius: [HISTOGRAM_CHART.barRadius, HISTOGRAM_CHART.barRadius, 0, 0],
      },
    };
  });
  return {
    aria: { enabled: true, label: { description: HISTOGRAM_COPY.chartLabel } },
    grid: { left: 0, right: 0, top: HISTOGRAM_CHART.labelSize * 2, bottom: HISTOGRAM_CHART.labelSize * 2 },
    tooltip: {
      trigger: 'item',
      confine: true,
      formatter: ({ dataIndex }: { dataIndex: number }) =>
        `<b>${HISTOGRAM_COPY.buckets[BUCKET_ORDER[dataIndex]]}</b><br/>${HISTOGRAM_COPY.tooltip(formatCount(data[dataIndex].prs), formatShare(data[dataIndex].share))}`,
    },
    xAxis: {
      type: 'category',
      data: BUCKET_ORDER.map((bucket) => HISTOGRAM_COPY.buckets[bucket]),
      axisLabel: { color: colors.textSecondary },
      axisTick: { show: false },
    },
    yAxis: { type: 'value', show: false, min: 0 },
    series: [
      {
        type: 'bar',
        barMaxWidth: HISTOGRAM_CHART.barMaxWidth,
        data,
        label: {
          show: true,
          position: 'top',
          color: colors.text,
          fontSize: HISTOGRAM_CHART.labelSize,
          formatter: ({ dataIndex }: { dataIndex: number }) => formatShare(data[dataIndex].share),
        },
      },
    ],
  };
};
