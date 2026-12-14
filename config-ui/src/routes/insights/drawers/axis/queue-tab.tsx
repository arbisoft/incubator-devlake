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

import API from '@/api';
import { BUSY_STATUS, QUERY_ID, type ActionItemRow, type Axis } from '@/api/insights';
import { useRefreshData } from '@/hooks';
import { EMPTY_STATE_SIZE, EmptyState, useRefreshVersion } from '@/ui';

import { AXIS_META, COPY, QUEUE_PAGE_SIZE } from '../../constants';
import { axisItemCount } from '../../utils/action-detail';
import { ActionTable } from '../action-table';
import { Hint, Stack } from '../styled';

const Q = COPY.drawer.queue;

type QueueTabProps = { project: string; axis: Axis; label: string; onShowAll?: (axis: Axis) => void };

const QueueBody = ({ project, axis, label, onShowAll }: QueueTabProps) => {
  const { version, refresh } = useRefreshVersion();
  const { data, error } = useRefreshData(
    (signal) =>
      API.insights.runQuery<ActionItemRow>(
        QUERY_ID.ACTION_QUEUE,
        project,
        { axis, limit: QUEUE_PAGE_SIZE, offset: 0 },
        signal,
      ),
    [project, axis, version],
  );
  if (error !== undefined) {
    const busy = isAxiosError(error) && error.response?.status === BUSY_STATUS;
    return (
      <EmptyState
        size={EMPTY_STATE_SIZE.SECTION}
        title={Q.failed}
        description={busy ? Q.busy : undefined}
        action={<Button onClick={refresh}>{Q.retry}</Button>}
      />
    );
  }
  const rows = data?.rows ?? [];
  const total = axisItemCount(rows[0], axis);
  return (
    <Stack>
      {data && rows.length === 0 ? (
        <Hint>{Q.empty(label)}</Hint>
      ) : (
        <ActionTable rows={rows} loading={data === undefined} />
      )}
      {onShowAll && total !== null && total > 0 && (
        <Button type="link" onClick={() => onShowAll(axis)}>
          {Q.showAll(total)}
        </Button>
      )}
    </Stack>
  );
};

export const QueueTab = (props: QueueTabProps) =>
  AXIS_META[props.axis].queue ? <QueueBody {...props} /> : <Hint>{Q.noTypes(props.label)}</Hint>;
