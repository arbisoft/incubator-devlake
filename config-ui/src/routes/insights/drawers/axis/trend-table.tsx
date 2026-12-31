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

import type { TableColumnsType } from 'antd';
import dayjs from 'dayjs';
import { useMemo } from 'react';

import type { TrendPoint } from '@/api/insights';
import { DataTable, EMPTY_STATE_SIZE } from '@/ui';

import { TREND } from '../../chart-constants';
import { COPY } from '../../constants';
import { formatScore, formatValue } from '../../utils/format';

import { trendLabel } from './trend-option';

const TREND_COPY = COPY.drawer.trend;

type TrendTableProps = { points: TrendPoint[]; metricKey: string | null; unit: string; name: string };

type Row = { id: string; week: string; text: string };

// One row per week: the axis score, or the chosen metric's value.
const trendRows = (points: TrendPoint[], metricKey: string | null, unit: string): Row[] =>
  points.map((point, index) => {
    const value =
      metricKey === null
        ? formatScore(point.score)
        : formatValue(point.metrics.find((metric) => metric.key === metricKey)?.value, unit);
    return {
      id: point.end,
      week: `${trendLabel(index, points.length)} · ${dayjs(point.end).format(TREND.dateFormat)}`,
      text: value,
    };
  });

export const TrendTable = ({ points, metricKey, unit, name }: TrendTableProps) => {
  const rows = useMemo(() => trendRows(points, metricKey, unit), [points, metricKey, unit]);
  const columns = useMemo<TableColumnsType<Row>>(
    () => [
      { title: TREND_COPY.columns.week, dataIndex: 'week', key: 'week' },
      {
        title: metricKey === null ? TREND_COPY.columns.score : TREND_COPY.columns.value,
        dataIndex: 'text',
        key: 'value',
        align: 'right',
      },
    ],
    [metricKey],
  );
  return (
    <DataTable<Row>
      rowKey="id"
      ariaLabel={TREND_COPY.tableLabel(name)}
      loading={false}
      columns={columns}
      dataSource={rows}
      pagination={false}
      empty={{ title: TREND_COPY.noHistory, size: EMPTY_STATE_SIZE.SECTION }}
    />
  );
};
