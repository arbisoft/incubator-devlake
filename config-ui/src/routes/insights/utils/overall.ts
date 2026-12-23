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

import type { HealthAxis } from '@/api/insights';

import { MIN_AXES_FOR_OVERALL } from '../constants';
import type { Overall } from '../types';

type Weighted = { value: number; weight: number };

const weightedMean = (items: Weighted[]): number | null => {
  const total = items.reduce((sum, { weight }) => sum + weight, 0);
  if (items.length === 0 || total === 0) return null;
  return items.reduce((sum, { value, weight }) => sum + value * weight, 0) / total;
};

// The backend's overall(): per-axis requests carry none, so the page computes it from the axes it has.
export const computeOverall = (axes: HealthAxis[], totalAxes: number): Overall => {
  const live = axes.filter((axis) => !axis.disabled);
  const enabled = live.length + (totalAxes - axes.length);
  const scored = live.flatMap(({ score, weight }) => (score === null ? [] : [{ value: score, weight }]));
  const changes = live.flatMap(({ change, weight }) => (change === null ? [] : [{ value: change, weight }]));
  const enough = scored.length >= MIN_AXES_FOR_OVERALL;
  return {
    score: enough ? weightedMean(scored) : null,
    change: weightedMean(changes),
    axesScored: scored.length,
    enabled,
    suppressedReason: enough ? '' : `${scored.length} of ${enabled} axes scored`,
  };
};
