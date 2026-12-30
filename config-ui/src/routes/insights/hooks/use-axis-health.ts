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

import { useCallback, useMemo, useState } from 'react';

import API from '@/api';
import { AXIS, type Axis, type HealthResponse } from '@/api/insights';
import { useRefreshData } from '@/hooks';

import { AXIS_STATUS } from '../constants';
import type { AxisState, AxisStates } from '../types';
import { AXIS_ORDER } from '../utils/axes';

import { useRefreshingPoll } from './use-refreshing-poll';

type Retries = Record<Axis, number>;
type Scope = { project: string; asOf: string | undefined; reload: number };

const INITIAL_RETRIES = Object.fromEntries(AXIS_ORDER.map((axis) => [axis, 0])) as Retries;

const useAxisState = (axis: Axis, { project, asOf, reload }: Scope, retry: number): AxisState => {
  const { data, error } = useRefreshData(
    (signal) => API.insights.getHealth(project, { axis, asOf }, signal),
    [project, axis, asOf, reload, retry],
  );
  const polled = useRefreshingPoll(
    data?.refreshing === true,
    (signal) => API.insights.getHealth(project, { axis, asOf }, signal),
    [project, axis, asOf, reload, retry].join('|'),
  );
  const response = polled ?? data;
  const scopeKey = `${project}|${asOf ?? ''}`;
  const [last, setLast] = useState<{ key: string; response: HealthResponse }>();
  if (response && error === undefined && (last?.response !== response || last.key !== scopeKey)) {
    setLast({ key: scopeKey, response });
  }
  // A reload or a re-score keeps showing the last answer for the same project and date until the new one lands.
  const stale = error === undefined && last?.key === scopeKey ? last.response : undefined;
  const shown = response ?? stale;
  return useMemo(() => toState(axis, shown, error), [axis, shown, error]);
};

const toState = (axis: Axis, response: HealthResponse | undefined, error: unknown): AxisState => {
  if (error !== undefined) return { status: AXIS_STATUS.FAILED, error };
  if (!response) return { status: AXIS_STATUS.PENDING };
  const found = response.axes.find((item) => item.key === axis);
  return found
    ? { status: AXIS_STATUS.READY, response, axis: found }
    : { status: AXIS_STATUS.FAILED, error: new Error(`axis ${axis} missing from the response`) };
};

// One health request per axis, in radar order; a reload re-requests all, a retry only the failed ones.
export const useAxisHealth = (project: string, asOf: string | undefined, reload: number) => {
  const [retries, setRetries] = useState<Retries>(INITIAL_RETRIES);
  const scope = { project, asOf, reload };

  const throughput = useAxisState(AXIS.THROUGHPUT, scope, retries.throughput);
  const stability = useAxisState(AXIS.STABILITY, scope, retries.stability);
  const quality = useAxisState(AXIS.QUALITY, scope, retries.quality);
  const ciHealth = useAxisState(AXIS.CI_HEALTH, scope, retries.ci_health);
  const flow = useAxisState(AXIS.FLOW, scope, retries.flow);
  const predictability = useAxisState(AXIS.PREDICTABILITY, scope, retries.predictability);
  const sustainability = useAxisState(AXIS.SUSTAINABILITY, scope, retries.sustainability);
  const aiLeverage = useAxisState(AXIS.AI_LEVERAGE, scope, retries.ai_leverage);

  const states: AxisStates = useMemo(
    () => ({
      throughput,
      stability,
      quality,
      ci_health: ciHealth,
      flow,
      predictability,
      sustainability,
      ai_leverage: aiLeverage,
    }),
    [throughput, stability, quality, ciHealth, flow, predictability, sustainability, aiLeverage],
  );

  const retryAxes = useCallback(
    (axes: Axis[]) =>
      setRetries((current) => ({ ...current, ...Object.fromEntries(axes.map((axis) => [axis, current[axis] + 1])) })),
    [],
  );

  return { states, retryAxes };
};
