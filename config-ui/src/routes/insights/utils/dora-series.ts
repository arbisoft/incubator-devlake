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

import type { DoraSeriesRow, TokensByModelRow } from '@/api/insights';

import { PERCENT } from '../constants';
import { BUCKET, ISO_DATE_LENGTH, PERCENT_CHANGE_DIGITS, WEEK_DAYS } from '../dora-constants';
import type { ModelFamily } from '../types';

import { emptyByFamily, familyOf, tokensOf } from './models';
import { daysCovered, type Period } from './periods';

type ModelTokens = { model: string; family: ModelFamily; tokens: number };

export type PeriodPoint = {
  period: Period;
  deploys: number;
  prsMerged: number;
  defectsProd: number;
  defectsStaging: number;
  leadTimeP50H: number | null;
  changeFailurePct: number | null;
  recoveryP50H: number | null;
  defectsProdPer100: number | null;
  defectsStagingPer100: number | null;
  deployFreqPerWeek: number;
  tokens: number;
  byFamily: Record<ModelFamily, number>;
  models: ModelTokens[];
  costUsd: number;
  tokensPerPr: number | null;
  costPerPr: number | null;
  costChangePct: number | null;
};

const sameKey = (period: string, key: string) => period.slice(0, ISO_DATE_LENGTH) === key;

// Weekly: the deploys; monthly: deploys per 7 days, over the days the month has run.
export const deploymentFrequency = (deploys: number, period: Period): number =>
  period.bucket === BUCKET.WEEK ? deploys : deploys / (daysCovered(period) / WEEK_DAYS);

// The backend sends the failure rate as a ratio.
export const changeFailurePct = (ratio: number | null): number | null => (ratio === null ? null : ratio * PERCENT);

export const perPr = (value: number, prs: number): number | null => (prs > 0 ? value / prs : null);

export const percentChange = (current: number | null, previous: number | null): number | null =>
  current === null || previous === null || previous === 0 ? null : ((current - previous) / previous) * PERCENT;

export const formatPercentChange = (change: number | null): string => {
  if (change === null) return '';
  const rounded = Number(change.toFixed(PERCENT_CHANGE_DIGITS));
  return `${rounded >= 0 ? '+' : ''}${rounded}%`;
};

const tokenPart = (rows: TokensByModelRow[]) => {
  const byFamily = emptyByFamily();
  const byModel = new Map<string, number>();
  rows.forEach((row) => {
    const tokens = tokensOf(row);
    byFamily[familyOf(row.model)] += tokens;
    byModel.set(row.model, (byModel.get(row.model) ?? 0) + tokens);
  });
  const models = [...byModel].map(([model, tokens]) => ({ model, family: familyOf(model), tokens }));
  return {
    byFamily,
    models,
    tokens: models.reduce((sum, item) => sum + item.tokens, 0),
    costUsd: rows.reduce((sum, row) => sum + row.costUsd, 0),
  };
};

// One point per period; a period without rows gets zero counts and null rates.
export const buildPoints = (
  periods: Period[],
  doraRows: DoraSeriesRow[],
  tokenRows: TokensByModelRow[],
): PeriodPoint[] => {
  const points = periods.map((period) => {
    const dora = doraRows.find((row) => sameKey(row.period, period.key));
    const part = tokenPart(tokenRows.filter((row) => sameKey(row.period, period.key)));
    const deploys = dora?.deploys ?? 0;
    const prsMerged = dora?.prsMerged ?? 0;
    return {
      period,
      deploys,
      prsMerged,
      defectsProd: dora?.defectsProd ?? 0,
      defectsStaging: dora?.defectsStaging ?? 0,
      leadTimeP50H: dora?.leadTimeP50H ?? null,
      changeFailurePct: changeFailurePct(dora?.changeFailureRate ?? null),
      recoveryP50H: dora?.recoveryP50H ?? null,
      defectsProdPer100: dora?.defectsProdPer100 ?? null,
      defectsStagingPer100: dora?.defectsStagingPer100 ?? null,
      deployFreqPerWeek: deploymentFrequency(deploys, period),
      ...part,
      tokensPerPr: perPr(part.tokens, prsMerged),
      costPerPr: perPr(part.costUsd, prsMerged),
      costChangePct: null as number | null,
    };
  });
  return points.map((point, index) => ({
    ...point,
    costChangePct: index === 0 ? null : percentChange(point.costPerPr, points[index - 1].costPerPr),
  }));
};
