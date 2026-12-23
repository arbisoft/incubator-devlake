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

import { BAND, type Band } from '@/api/insights';
import {
  METRIC_TILE_TONE,
  STATUS_TONE,
  VERDICT_TONE,
  type MetricTileTone,
  type StatusTone,
  type VerdictTone,
} from '@/ui';

import { LEAD_TIME_THRESHOLD_H, SCORE_THRESHOLD } from '../constants';
import type { ScoreTone } from '../types';

export const scoreTone = (score: number | null | undefined): ScoreTone | null => {
  if (score === null || score === undefined) return null;
  if (score >= SCORE_THRESHOLD.SUCCESS) return STATUS_TONE.SUCCESS;
  return score >= SCORE_THRESHOLD.WARNING ? STATUS_TONE.WARNING : STATUS_TONE.ERROR;
};

export const leadTimeTone = (hours: number | null | undefined): ScoreTone | null => {
  if (hours === null || hours === undefined) return null;
  if (hours <= LEAD_TIME_THRESHOLD_H.SUCCESS) return STATUS_TONE.SUCCESS;
  return hours <= LEAD_TIME_THRESHOLD_H.WARNING ? STATUS_TONE.WARNING : STATUS_TONE.ERROR;
};

export const bandTone = (band: Band | null | undefined): StatusTone => {
  if (band === BAND.ELITE || band === BAND.HIGH) return STATUS_TONE.SUCCESS;
  if (band === BAND.MEDIUM) return STATUS_TONE.WARNING;
  return band === BAND.LOW ? STATUS_TONE.ERROR : STATUS_TONE.NEUTRAL;
};

export const stripeTone = (tone: ScoreTone | null): MetricTileTone | undefined => {
  if (tone === null) return undefined;
  if (tone === STATUS_TONE.WARNING) return METRIC_TILE_TONE.WARNING;
  return tone === STATUS_TONE.ERROR ? METRIC_TILE_TONE.DANGER : METRIC_TILE_TONE.SUCCESS;
};

export const summaryTone = (score: number | null): VerdictTone => {
  const tone = scoreTone(score);
  return tone === null ? VERDICT_TONE.WARNING : tone;
};
