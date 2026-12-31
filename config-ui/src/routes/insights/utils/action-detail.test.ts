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

import { AXIS } from '@/api/insights';

import { actionRow } from '../__tests__/fixtures';

import { actionDetail, actionLabel, axisItemCount, severityLabel } from './action-detail';

describe('actionDetail and actionLabel', () => {
  it.each([
    [{ type: 'pr_awaiting_review', hours: 31, lines: 120 }, 'PR awaiting review', '31h unreviewed, 120 lines'],
    [{ type: 'aging_work_item', ageDays: 12, hours: 72 }, 'Aging work item', '12d open, 3d untouched'],
    [{ type: 'failing_pipeline', failed: 4, total: 10, share: 0.4 }, 'Failing pipeline', '4 of 10 runs failed (40%)'],
    [{ type: 'merged_without_review', lines: 800 }, 'Merged without review', '800 lines, no review'],
    [{ type: 'merged_with_red_ci', severity: 2 }, 'Merged with red CI', 'Merged while CI was failing'],
    [
      { type: 'merged_with_red_ci', severity: 1 },
      'Merged with red CI',
      'Merged while CI was failing; already deployed',
    ],
    [
      { type: 'ai_pr_reworked', share: 0.3 },
      'AI PR reworked',
      'AI-assisted; 30% of its commits came after the first review',
    ],
    [
      { type: 'dominant_author', owner: 'asha', share: 0.7, total: 50 },
      'Dominant author',
      'asha wrote 70% of 50 commits',
    ],
    [{ type: 'open_failed_deployment', hours: 6 }, 'Failed deployment, not recovered', 'Failed 6h ago'],
    [
      { type: 'recovered_failed_deployment', failed: 3, hours: 14 },
      'Failed deployments, recovered',
      '3 failures; worst recovery 14h',
    ],
    [
      { type: 'ai_pr_failed_deployment' },
      'AI PR in a failed deployment',
      'AI-assisted; shipped in a failed deployment',
    ],
  ] as const)('%j', (overrides, label, detail) => {
    const row = actionRow(overrides);
    expect(actionLabel(row)).toBe(label);
    expect(actionDetail(row)).toBe(detail);
  });

  it('shows a dash for a missing number', () => {
    expect(actionDetail(actionRow({ type: 'open_failed_deployment', hours: null }))).toBe('Failed —h ago');
  });
});

describe('severityLabel', () => {
  it.each([
    [1, 'Severity 1, urgent'],
    [2, 'Severity 2'],
    [3, 'Severity 3'],
  ])('severity %s', (severity, expected) => {
    expect(severityLabel(severity)).toBe(expected);
  });
});

describe('axisItemCount', () => {
  const row = actionRow();
  it.each([
    [AXIS.FLOW, 4],
    [AXIS.QUALITY, 2],
    [AXIS.STABILITY, 1],
    [AXIS.CI_HEALTH, 3],
    [AXIS.AI_LEVERAGE, 2],
    [AXIS.THROUGHPUT, null],
  ])('counts %s', (axis, expected) => {
    expect(axisItemCount(row, axis)).toBe(expected);
  });

  it('is null without a row', () => {
    expect(axisItemCount(undefined, AXIS.FLOW)).toBeNull();
  });
});
