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

import { COPY } from '../constants';
import { actionDetail, actionLabel, severityLabel } from '../utils/action-detail';
import { formatCount } from '../utils/format';

import { Caption, Cell, SeverityChip, Strong } from './styled';

const Q = COPY.drawer.queue;

type ActionTableProps = { rows: ActionItemRow[]; loading: boolean };

export const ActionTable = ({ rows, loading }: ActionTableProps) => {
  const columns = useMemo<TableColumnsType<ActionItemRow>>(
    () => [
      {
        key: 'severity',
        render: (_, row) => (
          <SeverityChip $severity={row.severity} role="img" aria-label={severityLabel(row.severity)}>
            {row.severity}
          </SeverityChip>
        ),
      },
      {
        title: Q.columns.item,
        key: 'item',
        render: (_, row) => (
          <Cell>
            {row.url ? <ExternalLink href={row.url}>{row.title}</ExternalLink> : <Strong>{row.title}</Strong>}
            <Caption>{actionDetail(row)}</Caption>
          </Cell>
        ),
      },
      { title: Q.columns.type, key: 'type', render: (_, row) => <Caption>{actionLabel(row)}</Caption> },
      {
        title: Q.columns.age,
        key: 'age',
        align: 'right',
        render: (_, row) => (row.ageDays === null ? COPY.emptyValue : Q.age(formatCount(row.ageDays))),
      },
      { title: Q.columns.owner, key: 'owner', render: (_, row) => row.owner || COPY.emptyValue },
    ],
    [],
  );
  return (
    <DataTable<ActionItemRow>
      rowKey={(row) => `${row.type}:${row.entityId}`}
      ariaLabel={Q.tableLabel}
      loading={loading}
      columns={columns}
      dataSource={rows}
      pagination={false}
      empty={{ title: Q.emptyTable, size: EMPTY_STATE_SIZE.SECTION }}
    />
  );
};
