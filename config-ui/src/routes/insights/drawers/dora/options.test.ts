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

import { histogramRow, stagesRow } from '../../__tests__/fixtures';

import { bucketColor, buildHistogramOption } from './histogram-option';
import { buildStagesOption, showsLabel, stageTooltip } from './stages-option';

const { chart, colors } = getTheme('light');

describe('buildStagesOption', () => {
  const option = buildStagesOption({
    current: stagesRow({ codingH: 20, pickupH: 5, reviewH: 5, deployH: 10 }),
    previous: stagesRow({ n: 0 }),
    chart,
    colors,
  });

  it('labels the two rows Previous and Current on the y axis', () => {
    expect(option.yAxis.data).toEqual(['Previous', 'Current']);
    expect(option.yAxis.axisLabel).toBeDefined();
  });

  it('stacks the four stages in one row per window, with a total series at the end', () => {
    expect(option.series.map(({ name }) => name)).toEqual([
      'Coding',
      'Pickup (wait)',
      'Review',
      'Deploy (wait)',
      'total',
    ]);
    expect(option.series[0].data).toEqual([null, 20]);
    expect(option.series[4].data).toEqual([0, 0]);
    expect(option.xAxis.max).toBe(40);
  });

  it('labels the total at the right, or says there is no stage data', () => {
    const { formatter } = option.series[4].label;
    expect(formatter({ value: 0, dataIndex: 1 })).toBe('40h');
    expect(formatter({ value: 0, dataIndex: 0 })).toBe('No stage data');
  });

  it.each([
    [14, 100, true],
    [13.9, 100, false],
    [null, 100, false],
    [5, 0, false],
  ])('segment %s of %s shows its label: %s', (hours, total, expected) => {
    expect(showsLabel(hours, total)).toBe(expected);
  });

  it('describes a segment in the tooltip', () => {
    expect(stageTooltip('Coding', 14.2, 40)).toBe('Coding: 14.2 h (36%)');
  });
});

describe('buildHistogramOption', () => {
  it('draws the six buckets in order and fills missing ones with zero', () => {
    const option = buildHistogramOption({
      rows: [histogramRow({ bucket: '1d_7d', prs: 9, share: 0.4 })],
      chart,
      colors,
    });
    expect(option.series[0].data.map((item) => item.value)).toEqual([0, 0, 0, 40, 0, 0]);
    expect(option.xAxis.data).toEqual(['<1h', '1–8h', '8–24h', '1–7d', '1–4w', '≥4w']);
    expect(option.series[0].label.formatter({ dataIndex: 3 })).toBe('40%');
  });

  it.each([
    ['lt_1h', chart.status.good],
    ['8h_24h', chart.status.good],
    ['1d_7d', chart.current],
    ['1w_4w', chart.status.warning],
    ['gte_4w', chart.status.critical],
  ] as const)('%s colour', (bucket, color) => {
    expect(bucketColor(bucket, chart)).toBe(color);
  });
});
