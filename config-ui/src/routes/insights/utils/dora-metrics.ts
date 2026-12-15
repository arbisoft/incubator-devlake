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

import type { HealthMetric } from '@/api/insights';

import { AXIS_STATUS, COPY } from '../constants';
import { DORA_HEALTH_KEY, DORA_METRIC } from '../dora-constants';
import type { AxisStates, DoraMetric } from '../types';

import { AXIS_ORDER, lookupMetric } from './axes';
import type { PeriodPoint } from './dora-series';
import { formatFixed } from './format';

const ONE_DECIMAL = 1;

export const doraLabel = (metric: DoraMetric): string => COPY.dora.card.metrics[metric];
export const doraShortLabel = (metric: DoraMetric): string => COPY.dora.card.shortMetrics[metric];
export const doraHealthKey = (metric: DoraMetric): string => DORA_HEALTH_KEY[metric];

export const doraValue = (metric: DoraMetric, point: PeriodPoint): number | null => {
  switch (metric) {
    case DORA_METRIC.CHANGE_FAILURE:
      return point.changeFailurePct;
    case DORA_METRIC.DEPLOY_FREQ:
      return point.deployFreqPerWeek;
    case DORA_METRIC.RECOVERY:
      return point.recoveryP50H;
    default:
      return point.leadTimeP50H;
  }
};

// '31.0 h', '14.0%', '7.0'; a gap reads as an em dash.
export const formatDoraValue = (metric: DoraMetric, value: number | null): string => {
  if (value === null) return COPY.emptyValue;
  const text = formatFixed(value, ONE_DECIMAL);
  if (metric === DORA_METRIC.CHANGE_FAILURE) return `${text}%`;
  return metric === DORA_METRIC.DEPLOY_FREQ ? text : `${text} h`;
};

// The health metric behind a key, wherever its axis put it.
export const findHealthMetric = (states: AxisStates, key: string): HealthMetric | undefined => {
  for (const axis of AXIS_ORDER) {
    const lookup = lookupMetric(states[axis], key);
    if (lookup.status === AXIS_STATUS.READY && lookup.metric) return lookup.metric;
  }
  return undefined;
};
