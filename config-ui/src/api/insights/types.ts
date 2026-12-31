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

import type {
  AXIS,
  BAND,
  DATA_TRUST_CHECK,
  DATA_TRUST_NOTE,
  DATA_TRUST_STATUS,
  GATE_TYPE,
  HEALTH_SETTING_KIND,
  KIND,
  LIVENESS,
  METRIC_STATE,
  PART_STATE,
} from './constants';
import type { AiAttributionRow, BranchProtectionRow } from './query-types';

type ValueOf<T> = T[keyof T];

export type Axis = ValueOf<typeof AXIS>;
export type Band = ValueOf<typeof BAND>;
export type MetricState = ValueOf<typeof METRIC_STATE>;
export type GateType = ValueOf<typeof GATE_TYPE>;
export type Liveness = ValueOf<typeof LIVENESS>;
export type MetricKind = ValueOf<typeof KIND>;
export type DataTrustCheck = ValueOf<typeof DATA_TRUST_CHECK>;
export type DataTrustStatus = ValueOf<typeof DATA_TRUST_STATUS>;
export type DataTrustNote = ValueOf<typeof DATA_TRUST_NOTE>;
export type HealthSettingKind = ValueOf<typeof HEALTH_SETTING_KIND>;
export type PartState = ValueOf<typeof PART_STATE>;

// models/query.go ProjectSummary
export type ProjectSummary = { name: string };

// models/health.go HealthGateOutcome
export type HealthGateOutcome = { type: GateType; reason: string };

// models/health.go HealthPeriod
export type HealthPeriod = {
  end: string;
  value: number | null;
  n: number;
  numerator: number | null;
  denominator: number | null;
  extras: Record<string, number | null> | null;
  score: number | null;
  band: Band | null;
  gate: HealthGateOutcome | null;
  state: MetricState;
  error: string;
};

// models/health.go HealthMetric
export type HealthMetric = {
  key: string;
  label: string;
  unit: string;
  direction: number;
  kind: MetricKind;
  approximate: boolean;
  windowDays: number;
  formula: string;
  source: string;
  minN: number;
  current: HealthPeriod;
  previous: HealthPeriod;
};

// models/health.go HealthAxis
export type HealthAxis = {
  key: Axis;
  label: string;
  weight: number;
  disabled: boolean;
  score: number | null;
  previousScore: number | null;
  band: Band | null;
  coverage: number;
  suppressedReason: string;
  incomplete: boolean;
  change: number | null;
  comparableMetrics: string[];
  metrics: HealthMetric[];
};

// models/health.go HealthOverall
export type HealthOverall = {
  score: number | null;
  change: number | null;
  axesScored: number;
  suppressedReason: string;
};

// models/health.go HealthLastRun
export type HealthLastRun = { finishedAt: string; status: string };

// models/health.go HealthWindow
export type HealthWindow = { end: string; asOf: string | null };

// models/health.go HealthResponse
export type HealthResponse = {
  project: string;
  computedAt: string;
  tookMs: number;
  cached: boolean;
  refreshing: boolean;
  lastRun: HealthLastRun | null;
  window: HealthWindow;
  liveness: Liveness;
  target: number;
  overall: HealthOverall | null;
  axes: HealthAxis[];
};

// models/health.go TrendMetric
export type TrendMetric = {
  key: string;
  value: number | null;
  n: number;
  score: number | null;
  band: Band | null;
  gate: HealthGateOutcome | null;
  state: MetricState;
  error: string;
};

// models/health.go TrendPoint
export type TrendPoint = {
  end: string;
  score: number | null;
  band: Band | null;
  coverage: number;
  suppressedReason: string;
  incomplete: boolean;
  metrics: TrendMetric[];
};

// models/health.go TrendResponse
export type TrendResponse = {
  project: string;
  axis: Axis;
  computedAt: string;
  tookMs: number;
  refreshing: boolean;
  lastRun: HealthLastRun | null;
  points: TrendPoint[];
};

// models/health.go HealthAxisSetting
export type HealthAxisSetting = { key: Axis; weight: number; defaultWeight: number; overridden: boolean };

// models/health.go HealthMetricValues
export type HealthMetricValues = {
  weight: number;
  enabled: boolean;
  anchors: [number, number, number, number];
  minN: number;
};

// models/health.go HealthMetricOverridden
export type HealthMetricOverridden = { weight: boolean; enabled: boolean; anchors: boolean; minN: boolean };

// models/health.go HealthMetricSetting (embeds HealthMetricValues)
export type HealthMetricSetting = HealthMetricValues & {
  key: string;
  axis: Axis;
  label: string;
  direction: number;
  defaults: HealthMetricValues;
  overridden: HealthMetricOverridden;
};

// models/health.go HealthGateThreshold
export type HealthGateThreshold = {
  key: string;
  value: number;
  default: number;
  min: number;
  max: number;
  overridden: boolean;
};

// models/health.go HealthSettingsResponse
export type HealthSettingsResponse = {
  axes: HealthAxisSetting[];
  metrics: HealthMetricSetting[];
  gateThresholds: HealthGateThreshold[];
};

// models/health.go HealthMetricPatch (a missing or null field leaves the value as is)
export type HealthMetricPatch = {
  weight?: number | null;
  enabled?: boolean | null;
  anchors?: number[] | null;
  minN?: number | null;
};

// models/health.go HealthSettingsRequest (every part is optional)
export type HealthSettingsRequest = {
  axisWeights?: Partial<Record<Axis, number>>;
  metrics?: Record<string, HealthMetricPatch>;
  gateThresholds?: Record<string, number>;
};

// models/project_setting.go ProjectSettingsResponse
export type ProjectSettingsResponse = {
  project: string;
  timezone: string;
  productionEnvironments: string[];
  isDefault: boolean;
  updatedBy: string;
  updatedAt: string | null;
};

// api/project_settings.go projectSettingsRequest (both fields are required)
export type ProjectSettingsRequest = { timezone: string; productionEnvironments: string[] };

// models/data_trust.go DataTrustCheckRow
export type DataTrustCheckRow = {
  check: DataTrustCheck;
  status: DataTrustStatus;
  value: number | null;
  sample: number;
  lastSeen: string | null;
  note: DataTrustNote;
  partState?: PartState;
  error?: string;
};

// models/data_trust.go DataTrustWindow
export type DataTrustWindow = { end: string; days: number };

// models/data_trust.go DataTrustVolumes
export type DataTrustVolumes = {
  commits: number;
  prs: number;
  ci: number;
  deploys: number;
  issues: number;
  prompts: number;
};

// models/data_trust.go DataTrustLiveness
export type DataTrustLiveness = {
  state: Liveness;
  volumes: DataTrustVolumes;
  partState: PartState;
  error?: string;
};

// models/data_trust.go DataTrustChecks
export type DataTrustChecks = {
  passing: number;
  total: number;
  rows: DataTrustCheckRow[];
  partState: PartState;
  error?: string;
};

// models/data_trust.go DataTrustAttribution
export type DataTrustAttribution = {
  row: AiAttributionRow;
  repoShare: number | null;
  orgShare: number | null;
  partState: PartState;
  error?: string;
};

// models/data_trust.go DataTrustProtection
export type DataTrustProtection = {
  row: BranchProtectionRow;
  shareWithoutApproval: number | null;
  partState: PartState;
  error?: string;
};

// models/data_trust.go DataTrustResponse
export type DataTrustResponse = {
  project: string;
  computedAt: string;
  tookMs: number;
  refreshing: boolean;
  window: DataTrustWindow;
  liveness: DataTrustLiveness;
  checks: DataTrustChecks;
  attribution: DataTrustAttribution;
  protection: DataTrustProtection;
};
