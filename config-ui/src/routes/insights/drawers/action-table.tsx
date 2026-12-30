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

import type { ActionItemRow } from '@/api/insights';
import { DataTable, EMPTY_STATE_SIZE, ExternalLink } from '@/ui';

import { COPY, QUEUE_PAGE_SIZE } from '../constants';
import { actionDetail, actionLabel, severityLabel } from '../utils/action-detail';
import { formatCount } from '../utils/format';

import { Caption, Cell, SeverityChip, Strong } from './styled';
import { QUEUE_COLUMN_WIDTH } from './table-constants';

const QUEUE_COPY = COPY.drawer.queue;

type ActionPaging = { page: number; total: number; onPageChange: (page: number) => void };

type ActionTableProps = { rows: ActionItemRow[]; loading: boolean; paging?: ActionPaging };

const PAGE_SIZE_OPTIONS = [QUEUE_PAGE_SIZE];
const IGNORE_PAGE_SIZE = () => undefined;

export const ActionTable = ({ rows, loading, paging }: ActionTableProps) => {
  const columns = useMemo<TableColumnsType<ActionItemRow>>(
    () => [
      {
        key: 'severity',
        width: QUEUE_COLUMN_WIDTH.severity,
        render: (_, row) => (
          <SeverityChip $severity={row.severity} role="img" aria-label={severityLabel(row.severity)}>
            {row.severity}
          </SeverityChip>
        ),
      },
      {
        title: QUEUE_COPY.columns.item,
        key: 'item',
        render: (_, row) => (
          <Cell>
            {row.url ? <ExternalLink href={row.url}>{row.title}</ExternalLink> : <Strong>{row.title}</Strong>}
            <Caption>{actionDetail(row)}</Caption>
          </Cell>
        ),
      },
      {
        title: QUEUE_COPY.columns.type,
        key: 'type',
        width: QUEUE_COLUMN_WIDTH.type,
        render: (_, row) => <Caption>{actionLabel(row)}</Caption>,
      },
      {
        title: QUEUE_COPY.columns.age,
        key: 'age',
        width: QUEUE_COLUMN_WIDTH.age,
        align: 'right',
        render: (_, row) => (row.ageDays === null ? COPY.emptyValue : QUEUE_COPY.age(formatCount(row.ageDays))),
      },
      {
        title: QUEUE_COPY.columns.owner,
        key: 'owner',
        width: QUEUE_COLUMN_WIDTH.owner,
        ellipsis: true,
        render: (_, row) => row.owner || COPY.emptyValue,
      },
    ],
    [],
  );
  return (
    <DataTable<ActionItemRow>
      rowKey={(row) => `${row.type}:${row.entityId}`}
      ariaLabel={QUEUE_COPY.tableLabel}
      loading={loading}
      columns={columns}
      fitWidth
      dataSource={rows}
      pagination={
        paging && {
          page: paging.page,
          pageSize: QUEUE_PAGE_SIZE,
          total: paging.total,
          pageSizeOptions: PAGE_SIZE_OPTIONS,
          onPageChange: paging.onPageChange,
          onPageSizeChange: IGNORE_PAGE_SIZE,
        }
      }
      empty={{ title: QUEUE_COPY.emptyTable, size: EMPTY_STATE_SIZE.SECTION }}
    />
  );
};
