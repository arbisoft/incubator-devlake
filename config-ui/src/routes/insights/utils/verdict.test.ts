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

import { describe, expect, it } from 'vitest';

import { AXIS, GATE_TYPE, LIVENESS, type HealthAxis, type Liveness } from '@/api/insights';
import { VERDICT_TONE } from '@/ui';

import { axis, metric, period } from '../__tests__/fixtures';
import { AXIS_META, VERDICT_KIND, VERDICT_TARGET } from '../constants';
import { VERDICT_COPY } from '../verdict-copy';

import { deriveVerdict, shareChangePp } from './verdict';

const shareAxis = (share: number | null, previous: number | null, gated = false): HealthAxis =>
  axis(AXIS.AI_LEVERAGE, {
    metrics: [
      metric({
        key: 'ai_pr_share',
        unit: 'ratio',
        current: period({
          value: share,
          gate: gated ? { type: GATE_TYPE.INSUFFICIENT, reason: 'few PRs' } : null,
        }),
        previous: period({ value: previous }),
      }),
    ],
  });

const build = (share: number | null, previous: number | null, dQ: number | null, dS: number | null, gated = false) => [
  shareAxis(share, previous, gated),
  axis(AXIS.QUALITY, { change: dQ }),
  axis(AXIS.STABILITY, { change: dS }),
];

const text = (axes: HealthAxis[], liveness: Liveness = LIVENESS.ACTIVE) =>
  deriveVerdict(axes, liveness)
    .segments.map(({ text: part }) => part)
    .join('');

describe('shareChangePp', () => {
  it.each([
    ['rounds to whole points', build(0.46, 0.33, 0, 0), 13],
    ['is null when a value is missing', build(null, 0.33, 0, 0), null],
    ['is null when the previous value is missing', build(0.46, null, 0, 0), null],
    ['is null when the metric is gated', build(0.46, 0.33, 0, 0, true), null],
    ['is null without the AI axis', [axis(AXIS.QUALITY)], null],
  ])('%s', (_name, axes, expected) => {
    expect(shareChangePp(axes)).toBe(expected);
  });
});

describe('deriveVerdict', () => {
  it.each([
    [
      'dormant',
      build(0.5, 0.2, 0, 0),
      LIVENESS.DORMANT,
      VERDICT_KIND.DORMANT,
      VERDICT_TONE.ERROR,
      VERDICT_TARGET.TRUST,
    ],
    [
      'unknown',
      build(0.5, 0.2, 0, 0),
      LIVENESS.UNKNOWN,
      VERDICT_KIND.UNKNOWN,
      VERDICT_TONE.NEUTRAL,
      VERDICT_TARGET.TRUST,
    ],
    [
      'share up, quality down',
      build(0.5, 0.4, -6, 1),
      LIVENESS.ACTIVE,
      VERDICT_KIND.DIVERGING,
      VERDICT_TONE.ERROR,
      VERDICT_TARGET.AXIS,
    ],
    [
      'share up, stability down',
      build(0.5, 0.4, 2, -5),
      LIVENESS.ACTIVE,
      VERDICT_KIND.DIVERGING,
      VERDICT_TONE.ERROR,
      VERDICT_TARGET.AXIS,
    ],
    [
      'share up, both holding',
      build(0.5, 0.4, 0, 3),
      LIVENESS.ACTIVE,
      VERDICT_KIND.HEALTHY,
      VERDICT_TONE.SUCCESS,
      VERDICT_TARGET.AXIS,
    ],
    [
      'share up, both changes unknown',
      build(0.5, 0.4, null, null),
      LIVENESS.ACTIVE,
      VERDICT_KIND.STEADY,
      VERDICT_TONE.NEUTRAL,
      VERDICT_TARGET.TRUST,
    ],
    [
      'share up, Quality change unknown',
      build(0.5, 0.4, null, 2),
      LIVENESS.ACTIVE,
      VERDICT_KIND.STEADY,
      VERDICT_TONE.NEUTRAL,
      VERDICT_TARGET.TRUST,
    ],
    [
      'share up, a small drop',
      build(0.5, 0.4, -3, 0),
      LIVENESS.LOW,
      VERDICT_KIND.STEADY,
      VERDICT_TONE.NEUTRAL,
      VERDICT_TARGET.TRUST,
    ],
    [
      'share barely up',
      build(0.44, 0.4, -9, -9),
      LIVENESS.ACTIVE,
      VERDICT_KIND.STEADY,
      VERDICT_TONE.NEUTRAL,
      VERDICT_TARGET.TRUST,
    ],
    [
      'share null',
      build(null, null, -9, -9),
      LIVENESS.ACTIVE,
      VERDICT_KIND.STEADY,
      VERDICT_TONE.NEUTRAL,
      VERDICT_TARGET.TRUST,
    ],
  ])('%s', (_name, axes, liveness, kind, tone, target) => {
    const verdict = deriveVerdict(axes, liveness);
    expect(verdict.kind).toBe(kind);
    expect(verdict.tone).toBe(tone);
    expect(verdict.target.type).toBe(target);
  });

  it('opens the Quality drawer when diverging and the AI Leverage drawer when healthy', () => {
    expect(deriveVerdict(build(0.5, 0.4, -6, 0), LIVENESS.ACTIVE).target).toEqual({ type: 'axis', axis: AXIS.QUALITY });
    expect(deriveVerdict(build(0.5, 0.4, 0, 0), LIVENESS.ACTIVE).target).toEqual({
      type: 'axis',
      axis: AXIS.AI_LEVERAGE,
    });
  });

  it('writes the numbers into the sentence', () => {
    expect(text(build(0.5, 0.4, -6.2, 1))).toBe(
      'AI-assisted PRs +10 pp while Quality -6.2: output is outrunning review and quality guardrails.',
    );
    expect(text(build(0.5, 0.4, 0, 0))).toContain('AI-assisted PRs +10 pp with Quality and Stability holding');
  });

  it.each([AXIS.AI_LEVERAGE, AXIS.QUALITY, AXIS.STABILITY])('is unavailable when %s failed', (failed) => {
    const verdict = deriveVerdict([], LIVENESS.ACTIVE, [failed]);
    expect(verdict).toMatchObject({
      kind: VERDICT_KIND.UNAVAILABLE,
      tone: VERDICT_TONE.NEUTRAL,
      tag: VERDICT_COPY.unavailableTag,
      target: { type: VERDICT_TARGET.TRUST },
    });
  });

  it('names the failed axes the verdict needs, and only those', () => {
    const failed = [AXIS.FLOW, AXIS.AI_LEVERAGE, AXIS.QUALITY, AXIS.STABILITY];
    const names = [AXIS.AI_LEVERAGE, AXIS.QUALITY, AXIS.STABILITY].map((key) => AXIS_META[key].label);
    expect(deriveVerdict([], LIVENESS.ACTIVE, failed).segments).toEqual([
      { strong: false, text: VERDICT_COPY.unavailableText(names) },
    ]);
  });

  it('stays steady when an axis it does not need failed', () => {
    expect(deriveVerdict(build(null, null, 0, 0), LIVENESS.ACTIVE, [AXIS.FLOW]).kind).toBe(VERDICT_KIND.STEADY);
  });

  it.each([
    [LIVENESS.DORMANT, VERDICT_KIND.DORMANT],
    [LIVENESS.UNKNOWN, VERDICT_KIND.UNKNOWN],
  ])('puts %s ahead of a failed axis', (liveness, kind) => {
    expect(deriveVerdict([], liveness, [AXIS.QUALITY]).kind).toBe(kind);
  });

  it('keeps a Diverging the loaded axes already prove', () => {
    const axes = [shareAxis(0.5, 0.4), axis(AXIS.STABILITY, { change: -8 })];
    expect(deriveVerdict(axes, LIVENESS.ACTIVE, [AXIS.QUALITY]).kind).toBe(VERDICT_KIND.DIVERGING);
  });

  it.each([
    ['only Stability fell', 3, -8, ['Stability -8.0']],
    ['both fell, Stability more', -6, -8, ['Quality -6.0', 'Stability -8.0']],
  ])('names what fell and opens the biggest drop: %s', (_name, dQ, dS, drops) => {
    const verdict = deriveVerdict(build(0.5, 0.4, dQ, dS), LIVENESS.ACTIVE);
    expect(verdict.segments).toEqual(VERDICT_COPY.diverging('+10', drops));
    expect(verdict.target).toEqual({ type: VERDICT_TARGET.AXIS, axis: AXIS.STABILITY });
  });

  it('uses the liveness sentence for a steady verdict', () => {
    expect(text(build(null, null, 0, 0), LIVENESS.SHIPPING_UNTRACKED)).toContain('a tracking gap, not a delivery gap');
  });
});
