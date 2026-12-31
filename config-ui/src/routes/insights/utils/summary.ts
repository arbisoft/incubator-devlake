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

import { LIVENESS, type Axis, type HealthAxis, type HealthResponse, type Liveness } from '@/api/insights';

import { AXIS_STATUS } from '../constants';
import type { AxisStates } from '../types';

import { AXIS_ORDER } from './axes';

export type StatesSummary = {
  axes: HealthAxis[];
  settled: boolean;
  failed: Axis[];
  liveness: Liveness | undefined;
  refreshingSince: string | undefined;
  oldest: HealthResponse | undefined;
};

// What the page shows from the eight axis states: who settled, who failed, and the freshest facts.
export const summarizeStates = (states: AxisStates): StatesSummary => {
  const ready = AXIS_ORDER.flatMap((key) => {
    const state = states[key];
    return state.status === AXIS_STATUS.READY ? [state] : [];
  });
  const responses = ready.map(({ response }) => response);
  return {
    axes: ready.map(({ axis }) => axis),
    settled: AXIS_ORDER.every((key) => states[key].status !== AXIS_STATUS.PENDING),
    failed: AXIS_ORDER.filter((key) => states[key].status === AXIS_STATUS.FAILED),
    // An axis that reads nothing reports unknown, which says nothing about the project.
    liveness: (responses.find(({ liveness }) => liveness !== LIVENESS.UNKNOWN) ?? responses[0])?.liveness,
    refreshingSince: responses.find(({ refreshing }) => refreshing)?.computedAt,
    oldest: responses.reduce<HealthResponse | undefined>(
      (oldest, response) => (oldest === undefined || response.computedAt < oldest.computedAt ? response : oldest),
      undefined,
    ),
  };
};
