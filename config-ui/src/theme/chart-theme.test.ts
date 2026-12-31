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

import { buildChartTheme, withAlpha } from './chart-theme';
import { getTheme } from './tokens';

describe('withAlpha', () => {
  it.each([
    ['#473D99', 0.14, 'rgba(71, 61, 153, 0.14)'],
    ['#FFFFFF', 1, 'rgba(255, 255, 255, 1)'],
    ['#000000', 0.06, 'rgba(0, 0, 0, 0.06)'],
  ])('turns %s at %s into %s', (hex, alpha, expected) => {
    expect(withAlpha(hex, alpha)).toBe(expected);
  });
});

describe('buildChartTheme', () => {
  it.each(['light', 'dark'] as const)('%s: takes colours and font from the theme', (mode) => {
    const theme = getTheme(mode);
    const built = buildChartTheme(theme);
    expect(built.color).toEqual([
      theme.chart.models.fable,
      theme.chart.models.opus,
      theme.chart.models.sonnet,
      theme.chart.models.haiku,
      theme.chart.models.mixed,
      theme.chart.models.other,
    ]);
    expect(built.backgroundColor).toBe('transparent');
    expect(built.textStyle).toEqual({ fontFamily: theme.typography.fontFamily, color: theme.colors.text });
    expect(built.valueAxis.splitLine.lineStyle.color).toBe(theme.chart.grid);
    expect(built.valueAxis.axisLabel.color).toBe(theme.colors.textSecondary);
    expect(built.tooltip.backgroundColor).toBe(theme.colors.bgContainer);
    expect(built.tooltip.borderColor).toBe(theme.colors.border);
    expect(built.legend.textStyle.color).toBe(theme.colors.textSecondary);
  });
});
