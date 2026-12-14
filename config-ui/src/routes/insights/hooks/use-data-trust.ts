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

import { useCallback, useState } from 'react';

import API from '@/api';
import { useRefreshData } from '@/hooks';

import { AXIS_STATUS } from '../constants';
import type { TrustState } from '../types';

import { useRefreshingPoll } from './use-refreshing-poll';

// Data Trust ignores the end date, so only the project and a reload re-request it.
export const useDataTrust = (project: string, reload: number): { state: TrustState; retry: () => void } => {
  const [retries, setRetries] = useState(0);
  const { data, error } = useRefreshData(
    (signal) => API.insights.getDataTrust(project, signal),
    [project, reload, retries],
  );
  const polled = useRefreshingPoll(
    data?.refreshing === true,
    (signal) => API.insights.getDataTrust(project, signal),
    [project, reload, retries].join('|'),
  );
  const retry = useCallback(() => setRetries((count) => count + 1), []);
  const response = polled ?? data;
  if (error !== undefined) return { state: { status: AXIS_STATUS.FAILED, error }, retry };
  if (!response) return { state: { status: AXIS_STATUS.PENDING }, retry };
  return { state: { status: AXIS_STATUS.READY, data: response }, retry };
};
