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

import type { Axis } from '@/api/insights';
import { withAlpha } from '@/theme/chart-theme';
import type { AppTheme } from '@/theme/tokens';

import { RADAR, RADAR_RICH, RADAR_SERIES } from '../chart-constants';
import { AXIS_STATUS, COPY, DEFAULT_TARGET } from '../constants';
import { formatCoverage, formatScore, formatSigned, formatBand } from '../utils/format';
import type { RadarAxis } from '../utils/radar-axes';

export type RadarOptionInput = {
  axes: RadarAxis[];
  overlay: boolean;
  compact: boolean;
  dormant: boolean;
  size?: { width: number; height: number };
  target?: number;
  chart: AppTheme['chart'];
  colors: AppTheme['colors'];
  fontFamily: string;
};

type RadarClick = { componentType?: string; value?: number; data?: { axis?: Axis } };

const escapeHtml = (text: string) =>
  text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

const isComplete = (axes: RadarAxis[]) =>
  axes.every((axis) => axis.status === AXIS_STATUS.READY && axis.score !== null);

const isSuppressed = (axis: RadarAxis, dormant: boolean) =>
  dormant || (axis.status === AXIS_STATUS.READY && axis.score === null);

const ring = (axes: RadarAxis[], pick: (axis: RadarAxis) => number | null) => [
  ...axes.map((axis, index) => [pick(axis), index]),
  [pick(axes[0]), RADAR.loopAngle],
];

export const radarDescription = (axes: RadarAxis[]): string => {
  const scored = axes.filter((axis) => axis.score !== null);
  const lowest = scored.reduce<RadarAxis | undefined>(
    (min, axis) => (min === undefined || (axis.score ?? 0) < (min.score ?? 0) ? axis : min),
    undefined,
  );
  return COPY.radar.ariaDescription(
    lowest ? COPY.radar.ariaLowest(lowest.label, formatScore(lowest.score)) : COPY.radar.ariaNone,
  );
};

// The two-line axis label in ECharts rich text; the second line depends on the axis state.
export const axisLabelText = (axis: RadarAxis, compact: boolean): string => {
  const name = `{${RADAR_RICH.NAME}|${compact ? axis.shortLabel : axis.label}}`;
  let line: string;
  if (axis.status === AXIS_STATUS.PENDING) line = `{${RADAR_RICH.MUTED}|${COPY.radar.loading}}`;
  else if (axis.status === AXIS_STATUS.FAILED) line = `{${RADAR_RICH.MUTED}|${COPY.radar.failed}}`;
  else if (axis.score === null) line = `{${RADAR_RICH.MUTED}|${COPY.radar.suppressed}}`;
  else {
    const change = compact || axis.change === null ? '' : ` {${RADAR_RICH.CHANGE}|${formatSigned(axis.change)}}`;
    const incomplete = axis.incomplete ? ` {${RADAR_RICH.WARN}|${COPY.radar.incomplete}}` : '';
    line = `{${RADAR_RICH.SCORE}|${formatScore(axis.score)}}${change}${incomplete}`;
  }
  return `${name}\n${line}`;
};

export const tooltipText = (axis: RadarAxis): string => {
  const score =
    axis.score === null
      ? COPY.radar.tooltipSuppressed(axis.suppressedReason)
      : COPY.radar.tooltipScore(formatScore(axis.score), formatBand(axis.band));
  const lines = [
    `<b>${escapeHtml(axis.label)}</b>`,
    escapeHtml(score),
    COPY.radar.tooltipCoverage(formatCoverage(axis.coverage ?? 0), formatSigned(axis.change)),
    ...(axis.incomplete ? [COPY.radar.tooltipIncomplete(axis.failedMetrics)] : []),
    COPY.radar.tooltipClick,
  ];
  return lines.join('<br/>');
};

// A click on an axis label or on a point, resolved to the axis it names.
export const axisFromClick = (params: unknown, axes: RadarAxis[]): Axis | undefined => {
  const click = params as RadarClick;
  if (click.componentType === 'angleAxis' && typeof click.value === 'number') {
    return axes[Math.round(click.value) % axes.length]?.key;
  }
  return click.data?.axis;
};

const PERCENT_DIVISOR = 100;
const share = (value: string | number) => parseFloat(String(value)) / PERCENT_DIVISOR;

// Dormant note drawn at the polar centre, wrapped to fit inside the rings.
const dormantNote = (
  { width, height }: { width: number; height: number },
  compact: boolean,
  colors: AppTheme['colors'],
  fontFamily: string,
) => {
  const radius = (share(compact ? RADAR.radiusCompact : RADAR.radius) * Math.min(width, height)) / 2;
  const boxWidth = radius * RADAR.captionWidthFactor;
  const [cx, cy] = RADAR.center;
  return {
    type: 'text',
    silent: true,
    x: share(cx) * width,
    y: share(cy) * height,
    style: {
      text: COPY.radar.dormant,
      width: boxWidth,
      overflow: 'break',
      align: 'center',
      verticalAlign: 'middle',
      fill: colors.textSecondary,
      fontFamily,
    },
  };
};

export const buildRadarOption = ({
  axes,
  overlay,
  compact,
  dormant,
  size,
  target = DEFAULT_TARGET,
  chart,
  colors,
  fontFamily,
}: RadarOptionInput) => {
  const count = axes.length;
  const complete = !dormant && isComplete(axes);
  const labelBase = { fontFamily, fontSize: RADAR.labelSize };
  const current = axes.map((axis, index) => ({ value: [axis.score, index], axis: axis.key }));
  const closing = { value: [axes[0].score, RADAR.loopAngle], symbolSize: 0, silent: true };
  const polarLine = { type: 'line', coordinateSystem: 'polar', connectNulls: false };

  return {
    aria: { enabled: true, label: { description: radarDescription(axes) } },
    graphic: dormant && size && size.width > 0 ? [dormantNote(size, compact, colors, fontFamily)] : [],
    polar: { radius: compact ? RADAR.radiusCompact : RADAR.radius, center: RADAR.center },
    angleAxis: {
      type: 'value',
      min: 0,
      max: count,
      interval: 1,
      startAngle: 90,
      clockwise: true,
      triggerEvent: true,
      axisLine: { show: false },
      axisTick: { show: false },
      splitLine: { lineStyle: { color: withAlpha(chart.gridStrong, RADAR.angleSplitAlpha) } },
      axisLabel: {
        margin: RADAR.labelMargin,
        formatter: (value: number) => (value >= count ? '' : axisLabelText(axes[Math.round(value)], compact)),
        rich: {
          [RADAR_RICH.NAME]: { ...labelBase, fontWeight: RADAR.labelWeight, color: colors.text },
          [RADAR_RICH.SCORE]: { ...labelBase, fontWeight: RADAR.labelWeight, color: colors.text },
          [RADAR_RICH.CHANGE]: { ...labelBase, fontSize: RADAR.changeSize, color: colors.textSecondary },
          [RADAR_RICH.MUTED]: { ...labelBase, fontStyle: 'italic', color: colors.textTertiary },
          [RADAR_RICH.WARN]: { ...labelBase, fontSize: RADAR.changeSize, color: colors.warningText },
        },
      },
    },
    radiusAxis: {
      min: 0,
      max: RADAR.ringMax,
      splitNumber: RADAR.ringSplits,
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { show: false },
      splitLine: { lineStyle: { color: withAlpha(chart.gridStrong, RADAR.radiusSplitAlpha) } },
    },
    tooltip: {
      trigger: 'item',
      confine: true,
      formatter: (params: { data?: { axis?: Axis } }) => {
        const axis = axes.find(({ key }) => key === params.data?.axis);
        return axis ? tooltipText(axis) : '';
      },
    },
    series: [
      {
        ...polarLine,
        id: RADAR_SERIES.TARGET,
        silent: true,
        symbol: 'none',
        lineStyle: { type: RADAR.targetDash, width: RADAR.targetWidth, color: chart.target },
        data: ring(axes, () => target),
      },
      ...(overlay && !dormant
        ? [
            {
              ...polarLine,
              id: RADAR_SERIES.PREVIOUS,
              silent: true,
              symbol: 'none',
              lineStyle: { type: RADAR.previousDash, width: RADAR.previousWidth, color: chart.previous },
              data: ring(axes, (axis) => axis.previousScore),
            },
          ]
        : []),
      ...(dormant
        ? []
        : [
            {
              ...polarLine,
              id: RADAR_SERIES.CURRENT,
              symbol: 'circle',
              symbolSize: RADAR.symbolSize,
              lineStyle: { width: RADAR.currentWidth, color: chart.current },
              itemStyle: { color: chart.current, borderColor: colors.bgContainer, borderWidth: RADAR.symbolBorder },
              ...(complete ? { areaStyle: { color: withAlpha(chart.current, RADAR.fillAlpha) } } : {}),
              data: [...current, closing],
            },
          ]),
      {
        type: 'scatter',
        coordinateSystem: 'polar',
        id: RADAR_SERIES.SUPPRESSED,
        symbol: 'emptyCircle',
        symbolSize: RADAR.suppressedSize,
        itemStyle: { color: chart.muted },
        data: axes.flatMap((axis, index) =>
          isSuppressed(axis, dormant) ? [{ value: [RADAR.ringMax, index], axis: axis.key }] : [],
        ),
      },
    ],
  };
};
