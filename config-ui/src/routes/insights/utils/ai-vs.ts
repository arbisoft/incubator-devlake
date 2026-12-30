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

import { AI_VS_OTHER_METRIC, LIVENESS, type AiVsOtherRow, type HealthMetric, type Liveness } from '@/api/insights';
import type { AppTheme } from '@/theme/tokens';

import { AI_VS_CHART } from '../chart-constants';
import { COPY } from '../constants';

import { formatFixed, formatValue } from './format';

const AI_VS_COPY = COPY.dora.aiVs;
const HOURS_WHOLE = 10;

export const AI_VS_ORDER = Object.values(AI_VS_OTHER_METRIC);

const UNIT: Record<AiVsOtherRow['metric'], string> = {
  lead_time_p50_h: 'hours',
  rework: 'ratio',
  failed_deploy_per_100: 'per 100 PRs',
  review_rounds_p50: 'rounds',
  pr_size_loc_p50: 'lines',
};

// AI value over the other value; no ratio when either is missing or the other is zero.
export const ratioOf = ({ ai, other }: AiVsOtherRow): number | null =>
  ai === null || other === null || other === 0 ? null : ai / other;

export const ratioColor = (ratio: number, chart: AppTheme['chart']): string => {
  if (ratio <= AI_VS_CHART.watchRatio) return chart.status.good;
  return ratio <= AI_VS_CHART.warnRatio ? chart.status.warning : chart.status.critical;
};

// The data maximum rounded up to the next half step, never below the minimum.
export const axisMax = (ratios: (number | null)[]): number => {
  const top = Math.max(...ratios.map((ratio) => ratio ?? 0));
  return Math.max(AI_VS_CHART.axisMin, Math.ceil(top / AI_VS_CHART.axisStep) * AI_VS_CHART.axisStep);
};

export const formatAiVsValue = (metric: AiVsOtherRow['metric'], value: number | null): string => {
  if (value === null) return COPY.emptyValue;
  if (UNIT[metric] === 'hours') return `${formatFixed(value, value >= HOURS_WHOLE ? 0 : 1)} h`;
  return formatValue(value, UNIT[metric]);
};

type SuppressionInput = { rows: AiVsOtherRow[]; liveness: Liveness; ratioMetric: HealthMetric | undefined };

// The first rule that applies: a dormant window, a gated ratio, or too few AI-assisted PRs.
export const suppressionReason = ({ rows, liveness, ratioMetric }: SuppressionInput): string | null => {
  if (liveness === LIVENESS.DORMANT) return AI_VS_COPY.dormant;
  const gate = ratioMetric?.current.gate;
  if (gate) return gate.reason;
  const aiN = rows.find((row) => row.metric === AI_VS_OTHER_METRIC.LEAD_TIME_P50_H)?.aiN;
  if (ratioMetric && aiN !== undefined && aiN < ratioMetric.minN) return AI_VS_COPY.belowFloor(aiN, ratioMetric.minN);
  return null;
};
