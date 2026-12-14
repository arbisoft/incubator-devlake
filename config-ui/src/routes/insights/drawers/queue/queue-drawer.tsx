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

import { Button } from 'antd';
import { isAxiosError } from 'axios';
import { useState } from 'react';

import API from '@/api';
import { BUSY_STATUS, QUERY_ID, type ActionItemRow } from '@/api/insights';
import { useRefreshData } from '@/hooks';
import { EMPTY_STATE_SIZE, EmptyState, FILTER_TABS_VARIANT, FilterTabs, useRefreshVersion } from '@/ui';

import { COPY, QUEUE_PAGE_SIZE } from '../../constants';
import type { ActionSummary } from '../../hooks/use-action-summary';
import { QUEUE_ALL } from '../../trust-constants';
import type { QueueAxis, QueueFilter } from '../../types';
import { filterCount, filterItems, isQueueFilter } from '../../utils/queue';
import { ActionTable } from '../action-table';
import { Hint, Stack } from '../styled';

const Q = COPY.drawer.queue;

type QueueDrawerProps = { project: string; initialAxis?: QueueAxis; summary: ActionSummary };

export const QueueDrawer = ({ project, initialAxis, summary }: QueueDrawerProps) => {
  const [filter, setFilter] = useState<QueueFilter>(initialAxis ?? QUEUE_ALL);
  const [page, setPage] = useState(1);
  const { version, refresh } = useRefreshVersion();
  const { data, error } = useRefreshData(
    (signal) =>
      API.insights.runQuery<ActionItemRow>(
        QUERY_ID.ACTION_QUEUE,
        project,
        { axis: filter, limit: QUEUE_PAGE_SIZE, offset: (page - 1) * QUEUE_PAGE_SIZE },
        signal,
      ),
    [project, filter, page, version],
  );
  const rows = data?.rows ?? [];
  const countRow = summary.rows?.[0] ?? rows[0];
  const onFilter = (key: string) => {
    if (!isQueueFilter(key)) return;
    setFilter(key);
    setPage(1);
  };

  return (
    <Stack>
      <div role="group" aria-label={COPY.drawer.queueDrawer.filterLabel}>
        <FilterTabs
          items={filterItems(countRow)}
          value={filter}
          onChange={onFilter}
          variant={FILTER_TABS_VARIANT.PILL}
        />
      </div>
      {error === undefined ? (
        <ActionTable
          rows={rows}
          loading={data === undefined}
          paging={{ page, total: filterCount(countRow, filter) ?? rows.length, onPageChange: setPage }}
        />
      ) : (
        <EmptyState
          size={EMPTY_STATE_SIZE.SECTION}
          title={Q.failed}
          description={isAxiosError(error) && error.response?.status === BUSY_STATUS ? Q.busy : undefined}
          action={<Button onClick={refresh}>{Q.retry}</Button>}
        />
      )}
      <Hint>{COPY.drawer.queueDrawer.note}</Hint>
    </Stack>
  );
};
