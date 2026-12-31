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
import { Caption, Cell, Hint, Stack, Strong } from '../styled';

const SUPPRESSED_COPY = TRUST_COPY.suppressed;

export const SuppressedTab = ({ states }: { states: AxisStates }) => {
  const { rows, total, waiting, failed } = summarizeSuppressed(states);
  const columns = useMemo<TableColumnsType<SuppressedRow>>(
    () => [
      {
        title: SUPPRESSED_COPY.columns.metric,
        key: 'metric',
        render: (_, row) => <Strong>{row.label}</Strong>,
      },
      { title: SUPPRESSED_COPY.columns.axis, key: 'axis', render: (_, row) => <Caption>{row.axisLabel}</Caption> },
      {
        title: SUPPRESSED_COPY.columns.state,
        key: 'state',
        render: (_, row) => {
          const { label, tone } = suppressedChip(row.state);
          return <StatusBadge tone={tone} label={label} variant={STATUS_BADGE_VARIANT.DOT} />;
        },
      },
      {
        title: SUPPRESSED_COPY.columns.reason,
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
      {waiting > 0 && <Hint>{SUPPRESSED_COPY.waiting(waiting)}</Hint>}
      {failed > 0 && <Hint>{SUPPRESSED_COPY.failed(failed)}</Hint>}
      {rows.length > 0 && <Hint>{SUPPRESSED_COPY.intro(rows.length, total)}</Hint>}
      {(rows.length > 0 || (waiting === 0 && failed === 0)) && (
        <DataTable<SuppressedRow>
          rowKey="key"
          ariaLabel={SUPPRESSED_COPY.tableLabel}
          loading={false}
          columns={columns}
          dataSource={rows}
          pagination={false}
          empty={{ title: SUPPRESSED_COPY.none, size: EMPTY_STATE_SIZE.SECTION }}
        />
      )}
      <GateThresholds />
    </Stack>
  );
};
