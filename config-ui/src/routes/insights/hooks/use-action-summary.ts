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

import { useState } from 'react';

import API from '@/api';
import { QUERY_ID, type ActionItemRow } from '@/api/insights';
import { useRefreshData } from '@/hooks';

import { QUEUE_PAGE_SIZE } from '../constants';

const FIRST_PAGE = { axis: 'all', limit: QUEUE_PAGE_SIZE, offset: 0 };

export type ActionSummary = { rows: ActionItemRow[] | undefined; failed: boolean; pending: boolean };

// The first action queue page: it carries the urgent count for the queue tile and ignores the end date.
export const useActionSummary = (project: string, reload: number): ActionSummary => {
  const { data, error } = useRefreshData(
    (signal) => API.insights.runQuery<ActionItemRow>(QUERY_ID.ACTION_QUEUE, project, FIRST_PAGE, signal),
    [project, reload],
  );
  const [last, setLast] = useState<{ project: string; rows: ActionItemRow[] }>();
  if (data && error === undefined && (last?.rows !== data.rows || last.project !== project)) {
    setLast({ project, rows: data.rows });
  }
  // A new request for the same project keeps showing the last answer until the new one lands.
  const kept = last?.project === project ? last.rows : undefined;
  const rows = error === undefined ? (data?.rows ?? kept) : undefined;
  return { rows, failed: error !== undefined, pending: rows === undefined && error === undefined };
};
