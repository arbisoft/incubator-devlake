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

import { AXIS, type ActionItemRow, type Axis } from '@/api/insights';

import { AXIS_META, COPY } from '../constants';
import { QUEUE_ALL } from '../trust-constants';
import type { QueueAxis, QueueFilter } from '../types';

import { axisItemCount } from './action-detail';

const FILTER_AXES: QueueAxis[] = [AXIS.FLOW, AXIS.QUALITY, AXIS.STABILITY, AXIS.CI_HEALTH, AXIS.AI_LEVERAGE];

export const toQueueAxis = (axis: Axis): QueueAxis | undefined => FILTER_AXES.find((key) => key === axis);

export const isQueueFilter = (key: string): key is QueueFilter =>
  key === QUEUE_ALL || FILTER_AXES.some((axis) => axis === key);

// Counts cover all items before the axis filter, so every pill reads them from the same row.
export const filterCount = (row: ActionItemRow | undefined, filter: QueueFilter): number | null =>
  filter === QUEUE_ALL ? (row?.itemsTotal ?? null) : axisItemCount(row, filter);

export const filterItems = (row: ActionItemRow | undefined) => [
  { key: QUEUE_ALL, label: COPY.drawer.queueDrawer.all, count: row?.itemsTotal },
  ...FILTER_AXES.map((axis) => ({
    key: axis,
    label: AXIS_META[axis].shortLabel,
    count: filterCount(row, axis) ?? undefined,
    disabled: filterCount(row, axis) === 0,
  })),
];

export const queueTitle = (rows: ActionItemRow[] | undefined): string => {
  const QUEUE_DRAWER_COPY = COPY.drawer.queueDrawer;
  if (rows === undefined) return QUEUE_DRAWER_COPY.titleLoading;
  return QUEUE_DRAWER_COPY.title(rows[0]?.itemsTotal ?? 0, rows[0]?.urgent ?? 0);
};
