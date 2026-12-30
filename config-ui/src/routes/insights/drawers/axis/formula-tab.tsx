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
import { useMemo } from 'react';

import type { HealthAxis, HealthMetric } from '@/api/insights';
import { DataTable, EMPTY_STATE_SIZE } from '@/ui';

import { COPY } from '../../constants';
import { windowLabel } from '../../utils/metrics';
import { Caption, Cell, Mono, Strong } from '../styled';
import { FORMULA_COLUMN_WIDTH } from '../table-constants';

const FORMULA_COPY = COPY.drawer.formula;

export const FormulaTab = ({ axis }: { axis: HealthAxis }) => {
  const columns = useMemo<TableColumnsType<HealthMetric>>(
    () => [
      {
        title: FORMULA_COPY.columns.metric,
        key: 'metric',
        width: FORMULA_COLUMN_WIDTH.metric,
        render: (_, metric) => <Strong>{metric.label}</Strong>,
      },
      {
        title: FORMULA_COPY.columns.window,
        key: 'window',
        width: FORMULA_COLUMN_WIDTH.window,
        render: (_, metric) => (
          <Cell>
            <span>{windowLabel(metric)}</span>
            <Caption>{FORMULA_COPY.floor(metric.minN)}</Caption>
          </Cell>
        ),
      },
      {
        title: FORMULA_COPY.columns.source,
        key: 'source',
        render: (_, metric) => (
          <Cell>
            <Mono>{metric.source}</Mono>
            <Caption>{metric.formula}</Caption>
          </Cell>
        ),
      },
    ],
    [],
  );
  return (
    <DataTable<HealthMetric>
      rowKey="key"
      fitWidth
      ariaLabel={FORMULA_COPY.tableLabel(axis.label)}
      loading={false}
      columns={columns}
      dataSource={axis.metrics}
      pagination={false}
      empty={{ title: COPY.drawer.metrics.empty, size: EMPTY_STATE_SIZE.SECTION }}
    />
  );
};
