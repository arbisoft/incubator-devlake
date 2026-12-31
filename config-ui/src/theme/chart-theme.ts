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

import type { AppTheme } from './tokens';

type ChartThemeSource = Pick<AppTheme, 'colors' | 'chart' | 'typography'>;

const HEX_RADIX = 16;
const HEX_PAIR = 2;
const HEX_PREFIX = 1;

export const withAlpha = (hex: string, alpha: number): string => {
  const [r, g, b] = [0, 1, 2].map((i) =>
    parseInt(hex.slice(HEX_PREFIX + i * HEX_PAIR, HEX_PREFIX + (i + 1) * HEX_PAIR), HEX_RADIX),
  );
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
};

export const buildChartTheme = ({ colors, chart, typography }: ChartThemeSource) => {
  const axis = {
    axisLine: { lineStyle: { color: colors.border } },
    axisTick: { lineStyle: { color: colors.border } },
    axisLabel: { color: colors.textSecondary },
    splitLine: { lineStyle: { color: chart.grid } },
  };
  return {
    color: [
      chart.models.fable,
      chart.models.opus,
      chart.models.sonnet,
      chart.models.haiku,
      chart.models.mixed,
      chart.models.other,
    ],
    backgroundColor: 'transparent',
    textStyle: { fontFamily: typography.fontFamily, color: colors.text },
    categoryAxis: axis,
    valueAxis: axis,
    timeAxis: axis,
    tooltip: {
      backgroundColor: colors.bgContainer,
      borderColor: colors.border,
      textStyle: { color: colors.text, fontSize: typography.scale.caption.fontSize },
    },
    legend: { textStyle: { color: colors.textSecondary } },
  };
};
