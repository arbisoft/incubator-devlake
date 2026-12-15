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

import { getTheme } from '@/theme/tokens';

import { aiVsRow } from '../../__tests__/fixtures';

import { aiVsTooltip, buildAiVsOption, orderRows } from './ai-vs-option';

const { chart, colors } = getTheme('light');
const rows = [
  aiVsRow({ metric: 'rework', ai: 0.1, other: 0.2 }),
  aiVsRow({ metric: 'lead_time_p50_h', ai: 27, other: 35 }),
  aiVsRow({ metric: 'pr_size_loc_p50', ai: null, other: 40 }),
  aiVsRow({ metric: 'review_rounds_p50', ai: 3, other: 2 }),
];

describe('buildAiVsOption', () => {
  const option = buildAiVsOption({ rows, chart, colors });

  it('orders the rows, labels them and keeps the 170 px label column', () => {
    expect(orderRows(rows).map((row) => row.metric)).toEqual([
      'lead_time_p50_h',
      'rework',
      'review_rounds_p50',
      'pr_size_loc_p50',
    ]);
    expect(option.yAxis.data).toEqual([
      'Lead time p50',
      'Rework (21-day churn)',
      'Review rounds p50',
      'PR size p50 (lines)',
    ]);
    expect(option.grid.left).toBe(170);
  });

  it('colours bars by ratio and draws nothing for a row with a missing side', () => {
    const [lead, rework, review, size] = option.series[0].data;
    expect(lead.itemStyle.color).toBe(chart.status.good);
    expect(rework.itemStyle.color).toBe(chart.status.good);
    expect(review.itemStyle.color).toBe(chart.status.critical);
    expect(size.value).toBe(0);
    expect(option.series[0].label.formatter({ dataIndex: 3 })).toBe('—');
    expect(option.series[0].label.formatter({ dataIndex: 0 })).toBe('0.77×');
  });

  it('sets the axis from 0 to the data max rounded up to 0.5 and marks parity at the top end', () => {
    expect(option.xAxis.min).toBe(0);
    expect(option.xAxis.max).toBe(1.5);
    expect(
      buildAiVsOption({ rows: [aiVsRow({ metric: 'rework', ai: 2.16, other: 1 })], chart, colors }).xAxis.max,
    ).toBe(2.5);
    expect(option.series[0].markLine.data).toEqual([{ xAxis: 1 }]);
    expect(option.series[0].markLine.label.formatter).toBe('parity');
    expect(option.series[0].markLine.label.position).toBe('start');
  });
});

describe('aiVsTooltip', () => {
  it.each([
    [aiVsRow(), 'Ratio 0.77× (AI better or equal)', 'AI-assisted: 27 h', 'Other PRs: 35 h'],
    [aiVsRow({ ai: 40, other: 35 }), 'Ratio 1.14× (AI worse)', 'AI-assisted: 40 h', 'Other PRs: 35 h'],
  ])('%#', (row, ratio, ai, other) => {
    const html = aiVsTooltip(row);
    expect(html).toContain('Lead time p50');
    expect(html).toContain(ratio);
    expect(html).toContain(ai);
    expect(html).toContain(other);
  });

  it('shows no ratio when a side is missing', () => {
    expect(aiVsTooltip(aiVsRow({ ai: null }))).not.toContain('Ratio');
  });
});
