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

import { CODE_LANGUAGE, CodeBlock, DataTable, EMPTY_STATE_SIZE, STATUS_BADGE_VARIANT, StatusBadge } from '@/ui';

import { GateThresholds } from '../../scoring/gate-thresholds';
import { TRUST_COPY } from '../../trust-copy';
import type { AxisStates } from '../../types';
import { summarizeSuppressed, suppressedChip, type SuppressedRow } from '../../utils/suppressed';
import { Caption, Cell, Hint, Mono, Stack, Strong } from '../styled';

const S = TRUST_COPY.suppressed;

export const SuppressedTab = ({ states }: { states: AxisStates }) => {
  const { rows, total, waiting } = summarizeSuppressed(states);
  const columns = useMemo<TableColumnsType<SuppressedRow>>(
    () => [
      {
        title: S.columns.metric,
        key: 'metric',
        render: (_, row) => (
          <Cell>
            <Strong>{row.label}</Strong>
            <Mono>{row.metricKey}</Mono>
          </Cell>
        ),
      },
      { title: S.columns.axis, key: 'axis', render: (_, row) => <Caption>{row.axisLabel}</Caption> },
      {
        title: S.columns.state,
        key: 'state',
        render: (_, row) => {
          const { label, tone } = suppressedChip(row.state);
          return <StatusBadge tone={tone} label={label} variant={STATUS_BADGE_VARIANT.DOT} />;
        },
      },
      {
        title: S.columns.reason,
        key: 'reason',
        render: (_, row) => (
          <Cell>
            <Caption>{row.reason}</Caption>
            {row.error && (
              <CodeBlock value={row.error} copyLabel={TRUST_COPY.copyError} language={CODE_LANGUAGE.SHELL} singleLine />
            )}
          </Cell>
        ),
      },
    ],
    [],
  );
  return (
    <Stack>
      {waiting > 0 && <Hint>{S.waiting(waiting)}</Hint>}
      {rows.length > 0 && <Hint>{S.intro(rows.length, total)}</Hint>}
      {(rows.length > 0 || waiting === 0) && (
        <DataTable<SuppressedRow>
          rowKey="key"
          ariaLabel={S.tableLabel}
          loading={false}
          columns={columns}
          dataSource={rows}
          pagination={false}
          empty={{ title: S.none, size: EMPTY_STATE_SIZE.SECTION }}
        />
      )}
      <GateThresholds />
    </Stack>
  );
};
