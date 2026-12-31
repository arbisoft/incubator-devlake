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

import { fireEvent, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { AXIS } from '@/api/insights';
import { VERDICT_TONE } from '@/ui';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY, VERDICT_KIND, VERDICT_TARGET } from '../constants';
import type { Verdict } from '../types';

import { VerdictChip } from './verdict-chip';

const healthy: Verdict = {
  kind: VERDICT_KIND.HEALTHY,
  tone: VERDICT_TONE.SUCCESS,
  tag: COPY.verdict.healthyTag,
  segments: COPY.verdict.healthy('+12'),
  target: { type: VERDICT_TARGET.AXIS, axis: AXIS.AI_LEVERAGE },
};
const diverging: Verdict = {
  kind: VERDICT_KIND.DIVERGING,
  tone: VERDICT_TONE.ERROR,
  tag: COPY.verdict.divergingTag,
  segments: COPY.verdict.diverging('+12', ['Quality -9']),
  target: { type: VERDICT_TARGET.AXIS, axis: AXIS.QUALITY },
};
const dormant: Verdict = {
  kind: VERDICT_KIND.DORMANT,
  tone: VERDICT_TONE.ERROR,
  tag: 'Dormant',
  segments: [{ strong: false, text: COPY.verdict.dormantText }],
  target: { type: VERDICT_TARGET.TRUST },
};

const sentence = (verdict: Verdict) => verdict.segments.map(({ text }) => text).join('');

describe('VerdictChip', () => {
  it.each([
    ['healthy', healthy, AXIS.AI_LEVERAGE],
    ['diverging', diverging, AXIS.QUALITY],
  ])('%s opens its axis and is labelled with the tag and sentence', (_name, verdict, axis) => {
    const onOpenAxis = vi.fn();
    const onOpenTrust = vi.fn();
    renderWithTheme(<VerdictChip verdict={verdict} settled onOpenAxis={onOpenAxis} onOpenTrust={onOpenTrust} />);
    fireEvent.click(screen.getByRole('button', { name: COPY.verdict.chipLabel(verdict.tag, sentence(verdict)) }));
    expect(onOpenAxis).toHaveBeenCalledWith(axis);
    expect(onOpenTrust).not.toHaveBeenCalled();
  });

  it('opens Data Trust when the verdict has no axis', () => {
    const onOpenTrust = vi.fn();
    renderWithTheme(<VerdictChip verdict={dormant} settled onOpenAxis={vi.fn()} onOpenTrust={onOpenTrust} />);
    fireEvent.click(screen.getByRole('button'));
    expect(onOpenTrust).toHaveBeenCalledTimes(1);
  });

  it('renders nothing once settled without a verdict', () => {
    const { container } = renderWithTheme(
      <VerdictChip verdict={undefined} settled onOpenAxis={vi.fn()} onOpenTrust={vi.fn()} />,
    );
    expect(container.textContent).toBe('');
  });
});
