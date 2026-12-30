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

import type { DoraStagesRow } from '@/api/insights';
import { VERDICT_TONE, type VerdictTone } from '@/ui';

import { COPY, PERCENT } from '../constants';

const STAGES_COPY = COPY.dora.drawer.stages;
const CODING_FELL_PCT = -10;
const TOTAL_FELL_PCT = -5;

export type StageInsight = { tone: VerdictTone; tag: string; text: string };

export const stageHours = (row: DoraStagesRow) => [row.codingH, row.pickupH, row.reviewH, row.deployH];

export const stageTotal = (row: DoraStagesRow): number =>
  stageHours(row).reduce<number>((sum, hours) => sum + (hours ?? 0), 0);

const change = (current: number, previous: number): number | null =>
  previous > 0 ? ((current - previous) / previous) * PERCENT : null;

const rounded = (value: number) => String(Math.round(Math.abs(value)));

// The waiting or review stage that added the most hours; the earlier one wins a tie.
const slowedStage = (current: DoraStagesRow, previous: DoraStagesRow): string => {
  const growth = (key: 'pickupH' | 'reviewH' | 'deployH') => (current[key] ?? 0) - (previous[key] ?? 0);
  const pickup: { name: string; hours: number } = { name: STAGES_COPY.names.pickup, hours: growth('pickupH') };
  const later = [
    { name: STAGES_COPY.names.review, hours: growth('reviewH') },
    { name: STAGES_COPY.names.deploy, hours: growth('deployH') },
  ];
  return later.reduce((most, stage) => (stage.hours > most.hours ? stage : most), pickup).name;
};

// The concept's rules: a fall in coding against the total decides between "queue, not speed" and "real gain".
export const stageInsight = (
  current: DoraStagesRow | undefined,
  previous: DoraStagesRow | undefined,
): StageInsight | null => {
  if (!current || current.n === 0) return null;
  const total = stageTotal(current);
  if (total === 0) return null;
  const codingChange = previous ? change(current.codingH ?? 0, previous.codingH ?? 0) : null;
  const totalChange = previous ? change(total, stageTotal(previous)) : null;
  if (previous && codingChange !== null && totalChange !== null && codingChange <= CODING_FELL_PCT) {
    if (totalChange > 0) {
      return {
        tone: VERDICT_TONE.ERROR,
        tag: STAGES_COPY.bottleneckTag,
        text: STAGES_COPY.bottleneckText(rounded(codingChange), rounded(totalChange), slowedStage(current, previous)),
      };
    }
    if (totalChange <= TOTAL_FELL_PCT) {
      return {
        tone: VERDICT_TONE.SUCCESS,
        tag: STAGES_COPY.gainTag,
        text: STAGES_COPY.gainText(rounded(codingChange), rounded(totalChange)),
      };
    }
  }
  const share = rounded((((current.pickupH ?? 0) + (current.deployH ?? 0)) / total) * PERCENT);
  return { tone: VERDICT_TONE.NEUTRAL, tag: STAGES_COPY.queueTag(share), text: STAGES_COPY.queueText(share) };
};
