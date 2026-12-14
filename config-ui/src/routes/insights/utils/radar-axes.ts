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

import type { Axis, Band } from '@/api/insights';

import { AXIS_META, AXIS_STATUS } from '../constants';
import type { AxisStates, AxisStatus } from '../types';

import { AXIS_ORDER, incompleteCount } from './axes';

export type RadarAxis = {
  key: Axis;
  label: string;
  shortLabel: string;
  status: AxisStatus;
  score: number | null;
  previousScore: number | null;
  band: Band | null;
  change: number | null;
  coverage: number | null;
  suppressedReason: string;
  incomplete: boolean;
  failedMetrics: number;
};

export const toRadarAxes = (states: AxisStates): RadarAxis[] =>
  AXIS_ORDER.map((key) => {
    const state = states[key];
    const base = {
      key,
      label: AXIS_META[key].label,
      shortLabel: AXIS_META[key].shortLabel,
      status: state.status,
      score: null,
      previousScore: null,
      band: null,
      change: null,
      coverage: null,
      suppressedReason: '',
      incomplete: false,
      failedMetrics: 0,
    };
    if (state.status !== AXIS_STATUS.READY) return base;
    const { axis } = state;
    return {
      ...base,
      label: axis.label,
      score: axis.score,
      previousScore: axis.previousScore,
      band: axis.band,
      change: axis.change,
      coverage: axis.coverage,
      suppressedReason: axis.suppressedReason,
      incomplete: axis.incomplete,
      failedMetrics: incompleteCount(axis),
    };
  });
