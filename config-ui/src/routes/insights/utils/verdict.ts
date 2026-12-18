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

import { AXIS, LIVENESS, type HealthAxis, type Liveness } from '@/api/insights';
import { VERDICT_TONE } from '@/ui';

import {
  COPY,
  LIVENESS_COPY,
  METRIC_KEY,
  PERCENT,
  QUALITY_DROP,
  SHARE_JUMP_PP,
  VERDICT_KIND,
  VERDICT_TARGET,
} from '../constants';
import type { Verdict, VerdictTarget } from '../types';

import { formatSigned } from './format';

const TRUST: VerdictTarget = { type: VERDICT_TARGET.TRUST };

// Percentage-point change of the AI PR share; null when either end is missing or gated.
export const shareChangePp = (axes: HealthAxis[]): number | null => {
  const metric = axes
    .find(({ key }) => key === AXIS.AI_LEVERAGE)
    ?.metrics.find(({ key }) => key === METRIC_KEY.AI_PR_SHARE);
  if (!metric || metric.current.gate || metric.previous.gate) return null;
  const { value: share } = metric.current;
  const { value: previous } = metric.previous;
  return share === null || previous === null ? null : Math.round((share - previous) * PERCENT);
};

const axisChange = (axes: HealthAxis[], key: string): number | null =>
  axes.find((axis) => axis.key === key)?.change ?? null;

export const deriveVerdict = (axes: HealthAxis[], liveness: Liveness): Verdict => {
  const fallback = (kind: Verdict['kind'], tone: Verdict['tone'], tag: string, text: string): Verdict => ({
    kind,
    tone,
    tag,
    segments: [{ strong: false, text }],
    target: TRUST,
  });
  if (liveness === LIVENESS.DORMANT) {
    return fallback(VERDICT_KIND.DORMANT, VERDICT_TONE.ERROR, LIVENESS_COPY.dormant.tag, COPY.verdict.dormantText);
  }
  if (liveness === LIVENESS.UNKNOWN) {
    return fallback(VERDICT_KIND.UNKNOWN, VERDICT_TONE.NEUTRAL, LIVENESS_COPY.unknown.tag, COPY.verdict.unknownText);
  }
  const dShare = shareChangePp(axes);
  const dQuality = axisChange(axes, AXIS.QUALITY);
  const dStability = axisChange(axes, AXIS.STABILITY);
  if (dShare !== null && dShare >= SHARE_JUMP_PP) {
    const share = formatSigned(dShare, 0);
    if ((dQuality !== null && dQuality <= QUALITY_DROP) || (dStability !== null && dStability <= QUALITY_DROP)) {
      return {
        kind: VERDICT_KIND.DIVERGING,
        tone: VERDICT_TONE.ERROR,
        tag: COPY.verdict.divergingTag,
        segments: COPY.verdict.diverging(share, formatSigned(dQuality), formatSigned(dStability)),
        target: { type: VERDICT_TARGET.AXIS, axis: AXIS.QUALITY },
      };
    }
    // Healthy needs both changes known; a failed or suppressed axis is not "holding".
    if (dQuality !== null && dStability !== null && dQuality >= 0 && dStability >= 0) {
      return {
        kind: VERDICT_KIND.HEALTHY,
        tone: VERDICT_TONE.SUCCESS,
        tag: COPY.verdict.healthyTag,
        segments: COPY.verdict.healthy(share),
        target: { type: VERDICT_TARGET.AXIS, axis: AXIS.AI_LEVERAGE },
      };
    }
  }
  return fallback(VERDICT_KIND.STEADY, VERDICT_TONE.NEUTRAL, COPY.verdict.steady, LIVENESS_COPY[liveness].text);
};
