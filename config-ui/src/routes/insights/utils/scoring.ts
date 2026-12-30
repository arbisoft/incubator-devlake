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
  Axis,
  HealthAxisSetting,
  HealthGateThreshold,
  HealthMetricPatch,
  HealthMetricSetting,
  HealthSettingsRequest,
} from '@/api/insights';

import { ANCHOR_COUNT, SCORING_LIMITS } from '../scoring/scoring-constants';
import { SCORING_COPY } from '../scoring/scoring-copy';

const { weightMin, weightMax, minNMin } = SCORING_LIMITS;
const PROBLEMS_COPY = SCORING_COPY.problems;

export type MetricDraft = { enabled: boolean; weight: number | null; anchors: (number | null)[]; minN: number | null };
export type MetricProblems = { weight?: string; anchors?: string; minN?: string };

const inRange = (value: number | null, min: number, max: number): value is number =>
  value !== null && Number.isFinite(value) && value >= min && value <= max;

export const draftOf = (setting: HealthMetricSetting): MetricDraft => ({
  enabled: setting.enabled,
  weight: setting.weight,
  anchors: [...setting.anchors],
  minN: setting.minN,
});

export const validateWeight = (value: number | null): string | undefined =>
  inRange(value, weightMin, weightMax) ? undefined : PROBLEMS_COPY.weight(weightMin, weightMax);

export const validateGate = (value: number | null, gate: Pick<HealthGateThreshold, 'min' | 'max'>) =>
  inRange(value, gate.min, gate.max) ? undefined : PROBLEMS_COPY.gate(gate.min, gate.max);

const validateAnchors = (anchors: (number | null)[], direction: number): string | undefined => {
  const numbers = anchors.filter((anchor): anchor is number => anchor !== null && Number.isFinite(anchor));
  const order = direction < 0 ? PROBLEMS_COPY.increasing : PROBLEMS_COPY.decreasing;
  if (numbers.length !== ANCHOR_COUNT) return PROBLEMS_COPY.anchors(order);
  const ordered = numbers.every((anchor, index) => index === 0 || direction * numbers[index - 1] > direction * anchor);
  return ordered ? undefined : PROBLEMS_COPY.anchors(order);
};

// Mirrors the backend rules: weight 0 to 5, anchors strictly best to worst, sample floor a whole number from 0.
export const validateMetricDraft = (draft: MetricDraft, direction: number): MetricProblems => {
  const descriptive = direction === 0;
  const weight = descriptive ? undefined : validateWeight(draft.weight);
  const anchors = descriptive ? undefined : validateAnchors(draft.anchors, direction);
  const minN =
    draft.minN !== null && Number.isInteger(draft.minN) && draft.minN >= minNMin ? undefined : PROBLEMS_COPY.minN;
  return {
    ...(weight && { weight }),
    ...(anchors && { anchors }),
    ...(minN && { minN }),
  };
};

export const hasKeys = (problems: object): boolean => Object.keys(problems).length > 0;

const sameAnchors = (a: (number | null)[], b: number[]) => a.length === b.length && a.every((v, i) => v === b[i]);

// Only the parts that differ from the current setting; a descriptive metric never sends weight or anchors.
export const buildMetricPatch = (setting: HealthMetricSetting, draft: MetricDraft): HealthMetricPatch | undefined => {
  const descriptive = setting.direction === 0;
  const patch: HealthMetricPatch = {};
  if (draft.enabled !== setting.enabled) patch.enabled = draft.enabled;
  if (!descriptive && draft.weight !== null && draft.weight !== setting.weight) patch.weight = draft.weight;
  if (!descriptive && !sameAnchors(draft.anchors, setting.anchors)) patch.anchors = draft.anchors as number[];
  if (draft.minN !== null && draft.minN !== setting.minN) patch.minN = draft.minN;
  return hasKeys(patch) ? patch : undefined;
};

type PatchParts = {
  axisWeights?: Partial<Record<Axis, number>>;
  metrics?: Record<string, HealthMetricPatch | undefined>;
  gateThresholds?: Record<string, number>;
};

// One request body with only the non-empty parts; undefined when nothing changed.
export const buildPatch = ({ axisWeights, metrics, gateThresholds }: PatchParts): HealthSettingsRequest | undefined => {
  const request: HealthSettingsRequest = {};
  if (axisWeights && hasKeys(axisWeights)) request.axisWeights = axisWeights;
  const changed = Object.entries(metrics ?? {}).filter((entry): entry is [string, HealthMetricPatch] => !!entry[1]);
  if (changed.length > 0) request.metrics = Object.fromEntries(changed);
  if (gateThresholds && hasKeys(gateThresholds)) request.gateThresholds = gateThresholds;
  return hasKeys(request) ? request : undefined;
};

export const axisWeightPatch = (setting: HealthAxisSetting, value: number | null) =>
  buildPatch({ axisWeights: value !== null && value !== setting.weight ? { [setting.key]: value } : {} });

export const gatePatch = (gates: HealthGateThreshold[], drafts: Record<string, number | null>) =>
  buildPatch({
    gateThresholds: Object.fromEntries(
      gates.flatMap((gate) => {
        const value = drafts[gate.key];
        return value !== null && value !== undefined && value !== gate.value ? [[gate.key, value]] : [];
      }),
    ),
  });

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null;

// The server's joined 400 message, when it sent one.
export const serverMessage = (error: unknown): string | undefined => {
  const response = isRecord(error) && isRecord(error.response) ? error.response : undefined;
  const data = response && isRecord(response.data) ? response.data : undefined;
  return response?.status === 400 && typeof data?.message === 'string' && data.message ? data.message : undefined;
};
