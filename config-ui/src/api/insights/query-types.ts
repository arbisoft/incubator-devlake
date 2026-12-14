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

import type { ACTION_TYPE, AI_VS_OTHER_METRIC, CYCLE_BUCKET, PR_OUTCOME, QUERY_ID, STAGE_WINDOW } from './constants';
import type { Axis } from './types';

type ValueOf<T> = T[keyof T];

export type QueryId = ValueOf<typeof QUERY_ID>;
export type ActionType = ValueOf<typeof ACTION_TYPE>;
export type PrOutcome = ValueOf<typeof PR_OUTCOME>;
export type CycleTimeBucket = ValueOf<typeof CYCLE_BUCKET>;
export type StageWindow = ValueOf<typeof STAGE_WINDOW>;
export type AiVsOtherMetric = ValueOf<typeof AI_VS_OTHER_METRIC>;

// models/query.go Meta
export type QueryMeta = { cached: boolean; tookMs: number; truncated: boolean };

// service/registry.go Result
export type QueryResult<Row> = { rows: Row[]; meta: QueryMeta };

// models/query.go TokensByModelRow
export type TokensByModelRow = {
  period: string;
  model: string;
  inputTokens: number;
  outputTokens: number;
  cacheReadTokens: number;
  cacheCreationTokens: number;
  costUsd: number;
};

// models/query.go DoraSeriesRow
export type DoraSeriesRow = {
  period: string;
  deploys: number;
  failures: number;
  changeFailureRate: number | null;
  leadTimeP50H: number | null;
  recoveryP50H: number | null;
  prsMerged: number;
  defectsProd: number;
  defectsStaging: number;
  defectsProdPer100: number | null;
  defectsStagingPer100: number | null;
};

// models/query.go DoraStagesRow
export type DoraStagesRow = {
  window: StageWindow;
  codingH: number | null;
  pickupH: number | null;
  reviewH: number | null;
  deployH: number | null;
  n: number;
};

// models/query.go CycleTimeHistogramRow
export type CycleTimeHistogramRow = { bucket: CycleTimeBucket; prs: number; share: number };

// models/query.go RecoverySummaryRow
export type RecoverySummaryRow = {
  meanH: number | null;
  medianH: number | null;
  worstH: number | null;
  n: number;
};

// models/query.go PeriodPrRow
export type PeriodPrRow = {
  id: string;
  key: string;
  title: string;
  url: string;
  repo: string;
  ai: boolean;
  model: string;
  leadTimeH: number | null;
  outcome: PrOutcome;
  total: number;
};

// models/query.go AiVsOtherRow
export type AiVsOtherRow = {
  metric: AiVsOtherMetric;
  ai: number | null;
  other: number | null;
  aiN: number;
  otherN: number;
};

// models/query.go ActionItemRow
export type ActionItemRow = {
  type: ActionType;
  axis: Axis;
  severity: number;
  entityId: string;
  title: string;
  url: string;
  ageDays: number | null;
  owner: string;
  hours: number | null;
  lines: number | null;
  failed: number | null;
  total: number | null;
  share: number | null;
  itemsTotal: number;
  urgent: number;
  flowCount: number;
  qualityCount: number;
  stabilityCount: number;
  ciHealthCount: number;
  aiLeverageCount: number;
};

// models/query.go AiAttributionRow
export type AiAttributionRow = {
  byRepo: number;
  byConnection: number;
  attributed: number;
  orgPrompts: number;
  orgAttributed: number;
};

// models/query.go BranchProtectionRow
export type BranchProtectionRow = {
  directPushes: number;
  mergedPrs: number;
  mergedWithoutApproval: number;
  meanApprovers: number | null;
};
