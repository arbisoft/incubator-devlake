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

import type { Axis, HealthAxis, HealthMetric, HealthOverall, HealthResponse } from '@/api/insights';
import type { StatusTone, VerdictTone } from '@/ui';

import type { AXIS_STATUS, AXIS_TAB, DRAWER_KIND, OVERLAY_VALUE, VERDICT_KIND, VERDICT_TARGET } from './constants';

type ValueOf<T> = T[keyof T];

export type AxisStatus = ValueOf<typeof AXIS_STATUS>;
export type AxisTab = ValueOf<typeof AXIS_TAB>;
export type OverlayValue = ValueOf<typeof OVERLAY_VALUE>;
export type ScoreTone = Extract<StatusTone, 'success' | 'warning' | 'error'>;

export type AxisState =
  | { status: typeof AXIS_STATUS.PENDING }
  | { status: typeof AXIS_STATUS.FAILED; error: unknown }
  | { status: typeof AXIS_STATUS.READY; response: HealthResponse; axis: HealthAxis };

export type Overall = HealthOverall & { enabled: number };

export type AxisStates = Record<Axis, AxisState>;

export type DrawerState = { kind: typeof DRAWER_KIND.AXIS; axis: Axis; tab?: AxisTab };

type TextSegment = { strong: boolean; text: string };

export type VerdictTarget = { type: typeof VERDICT_TARGET.AXIS; axis: Axis } | { type: typeof VERDICT_TARGET.TRUST };

export type Verdict = {
  kind: ValueOf<typeof VERDICT_KIND>;
  tone: VerdictTone;
  tag: string;
  segments: TextSegment[];
  target: VerdictTarget;
};

export type MetricLookup =
  | { status: typeof AXIS_STATUS.PENDING }
  | { status: typeof AXIS_STATUS.FAILED }
  | { status: typeof AXIS_STATUS.READY; metric: HealthMetric | undefined };
