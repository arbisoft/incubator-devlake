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

import type { DataTrustCheckRow, DataTrustChecks } from '@/api/insights';
import { DataTable, EMPTY_STATE_SIZE, STATUS_BADGE_VARIANT, StatusBadge } from '@/ui';

import { TRUST_COPY } from '../../trust-copy';
import { checkChip, checkDetail, checkLabel, sortChecks } from '../../utils/trust';
import { Caption, Strong } from '../styled';

import { Part } from './part-notice';

const CHECK_COLUMNS_COPY = TRUST_COPY.checkColumns;

export const ChecksPart = ({ checks }: { checks: DataTrustChecks }) => {
  const columns = useMemo<TableColumnsType<DataTrustCheckRow>>(
    () => [
      { title: CHECK_COLUMNS_COPY.check, key: 'check', render: (_, row) => <Strong>{checkLabel(row)}</Strong> },
      { title: CHECK_COLUMNS_COPY.detail, key: 'detail', render: (_, row) => <Caption>{checkDetail(row)}</Caption> },
      {
        title: CHECK_COLUMNS_COPY.status,
        key: 'status',
        render: (_, row) => {
          const { label, tone } = checkChip(row);
          return <StatusBadge tone={tone} label={label} variant={STATUS_BADGE_VARIANT.DOT} />;
        },
      },
    ],
    [],
  );
  return (
    <Part state={checks.partState} error={checks.error}>
      <DataTable<DataTrustCheckRow>
        rowKey="check"
        ariaLabel={TRUST_COPY.checksLabel}
        loading={false}
        columns={columns}
        dataSource={sortChecks(checks.rows)}
        pagination={false}
        empty={{ title: TRUST_COPY.noChecks, size: EMPTY_STATE_SIZE.SECTION }}
      />
    </Part>
  );
};
