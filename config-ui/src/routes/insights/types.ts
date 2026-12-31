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

import type { ReactNode } from 'react';

import type { Axis, DataTrustResponse, HealthAxis, HealthMetric, HealthOverall, HealthResponse } from '@/api/insights';
import type { StatusTone, VerdictTone } from '@/ui';

import type { AXIS_STATUS, AXIS_TAB, DRAWER_KIND, OVERLAY_VALUE, VERDICT_KIND, VERDICT_TARGET } from './constants';
import type { BUCKET, CADENCE, DEFECT_MODE, DORA_METRIC, MODEL_FAMILY, TOKEN_MODE } from './dora-constants';
import type { QUEUE_ALL, TRUST_TAB } from './trust-constants';

type ValueOf<T> = T[keyof T];

export type AxisStatus = ValueOf<typeof AXIS_STATUS>;
export type AxisTab = ValueOf<typeof AXIS_TAB>;
export type OverlayValue = ValueOf<typeof OVERLAY_VALUE>;
export type ScoreTone = Extract<StatusTone, 'success' | 'warning' | 'error'>;

export type AxisState =
  | { status: typeof AXIS_STATUS.PENDING }
  | { status: typeof AXIS_STATUS.FAILED; error: unknown }
  | { status: typeof AXIS_STATUS.READY; response: HealthResponse; axis: HealthAxis };

// Which of the two chart queries have answered; a missing one reads as unknown, not zero.
export type ChartAvailability = { dora: boolean; tokens: boolean };
export type PeriodAvailability = ChartAvailability & { tokensFailed: boolean };

export type Overall = HealthOverall & { enabled: number };

export type AxisStates = Record<Axis, AxisState>;

export type TrustTab = ValueOf<typeof TRUST_TAB>;
export type QueueAxis = Extract<Axis, 'stability' | 'quality' | 'ci_health' | 'flow' | 'ai_leverage'>;
export type QueueFilter = QueueAxis | typeof QUEUE_ALL;

export type TrustState =
  | { status: typeof AXIS_STATUS.PENDING }
  | { status: typeof AXIS_STATUS.FAILED; error: unknown }
  | { status: typeof AXIS_STATUS.READY; data: DataTrustResponse };

export type DoraMetric = ValueOf<typeof DORA_METRIC>;
export type TokenMode = ValueOf<typeof TOKEN_MODE>;
export type Cadence = ValueOf<typeof CADENCE>;
export type DefectMode = ValueOf<typeof DEFECT_MODE>;
export type Bucket = ValueOf<typeof BUCKET>;
export type ModelFamily = ValueOf<typeof MODEL_FAMILY>;

export type DrawerState =
  | { kind: typeof DRAWER_KIND.AXIS; axis: Axis; tab?: AxisTab }
  | { kind: typeof DRAWER_KIND.PERIOD; period: string }
  | { kind: typeof DRAWER_KIND.DORA }
  | { kind: typeof DRAWER_KIND.QUEUE; axis?: QueueAxis }
  | { kind: typeof DRAWER_KIND.TRUST; tab?: TrustTab };

export type DrawerFrame = {
  title: string;
  eyebrow: string;
  extra?: ReactNode;
  footer: ReactNode;
  body: ReactNode;
};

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
