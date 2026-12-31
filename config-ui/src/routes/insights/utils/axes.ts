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

import { AXIS, METRIC_STATE, type Axis, type HealthAxis, type HealthMetric } from '@/api/insights';

import { AXIS_META, AXIS_STATUS } from '../constants';
import type { AxisState, AxisStates, MetricLookup } from '../types';

export const AXIS_ORDER: Axis[] = Object.values(AXIS);

export const axisLabel = (axis: Axis, state?: AxisState): string =>
  state?.status === AXIS_STATUS.READY ? state.axis.label : AXIS_META[axis].label;

export const readyAxes = (states: AxisStates): HealthAxis[] =>
  AXIS_ORDER.flatMap((key) => {
    const state = states[key];
    return state.status === AXIS_STATUS.READY ? [state.axis] : [];
  });

export const countByStatus = (states: AxisStates, status: AxisState['status']): number =>
  AXIS_ORDER.filter((key) => states[key].status === status).length;

export const lookupMetric = (state: AxisState, key: string): MetricLookup => {
  if (state.status !== AXIS_STATUS.READY) return { status: state.status };
  return { status: AXIS_STATUS.READY, metric: state.axis.metrics.find((metric) => metric.key === key) };
};

const isMetricFailed = ({ current }: HealthMetric): boolean =>
  current.state === METRIC_STATE.TIMED_OUT || current.state === METRIC_STATE.ERROR;

export const incompleteCount = (axis: HealthAxis): number => axis.metrics.filter(isMetricFailed).length;

export const weakestAxis = (axes: HealthAxis[]): HealthAxis | undefined =>
  axes.reduce<HealthAxis | undefined>(
    (lowest, axis) =>
      axis.score !== null && (lowest === undefined || axis.score < (lowest.score ?? Infinity)) ? axis : lowest,
    undefined,
  );
