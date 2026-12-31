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

import type { AppTheme } from '@/theme/tokens';

import { DORA_CHART } from '../chart-constants';
import { COPY, PERCENT } from '../constants';
import { DEFECT_MODE, FAMILY_ORDER, TOKEN_MODE } from '../dora-constants';
import type { DefectMode, DoraMetric, ModelFamily, TokenMode } from '../types';
import { doraLabel, doraValue, formatDoraValue } from '../utils/dora-metrics';
import { formatPercentChange, perPr, type PeriodPoint } from '../utils/dora-series';
import { formatCount, formatFixed, formatTokens, formatValue } from '../utils/format';
import { formatPeriodHeading, formatShortDay } from '../utils/periods';

const CARD_COPY = COPY.dora.card;
const DECIMALS = 1;

export type TooltipInput = {
  point: PeriodPoint;
  metric: DoraMetric;
  tokenMode: TokenMode;
  defects: DefectMode;
  families: ModelFamily[];
  available: { dora: boolean; tokens: boolean };
  chart: AppTheme['chart'];
  colors: AppTheme['colors'];
};

const row = (label: string, value: string, color?: string) => {
  const style = color ? ` style="color:${color}"` : '';
  return `<tr><td>${label}</td><td align="right"><b${style}>${value}</b></td></tr>`;
};

const defectValue = (rate: number | null, count: number) =>
  rate === null ? COPY.emptyValue : `${formatFixed(rate, DECIMALS)} (${formatCount(count)})`;

const familyRows = ({ point, families, chart }: TooltipInput) =>
  FAMILY_ORDER.filter((family) => families.includes(family)).map((family) => {
    const tokens = point.byFamily[family];
    const share = point.tokens > 0 ? Math.round((tokens / point.tokens) * PERCENT) : 0;
    return `<tr><td style="color:${chart.models[family]}">│ <span>${CARD_COPY.families[family]}</span></td><td align="right">${formatTokens(tokens)} (${share}%)</td></tr>`;
  });

const tokenRows = (input: TooltipInput) => [
  row(CARD_COPY.tokensTotal, formatTokens(input.point.tokens)),
  ...(input.tokenMode === TOKEN_MODE.BY_MODEL ? familyRows(input) : []),
];

const defectRows = ({ point, defects, chart }: TooltipInput) =>
  defects === DEFECT_MODE.OFF
    ? []
    : [
        row(
          CARD_COPY.escaped(CARD_COPY.production),
          defectValue(point.defectsProdPer100, point.defectsProd),
          chart.defectProd,
        ),
        ...(defects === DEFECT_MODE.BOTH
          ? [
              row(
                CARD_COPY.escaped(CARD_COPY.staging),
                defectValue(point.defectsStagingPer100, point.defectsStaging),
                chart.defectStaging,
              ),
            ]
          : []),
      ];

const costRow = ({ point }: TooltipInput) => {
  const perPrCost = point.costPerPr === null ? COPY.emptyValue : formatValue(point.costPerPr, 'USD');
  const change = formatPercentChange(point.costChangePct);
  const suffix = change ? ` (${CARD_COPY.costChange(change)})` : '';
  return row(CARD_COPY.costLine, `${formatValue(point.costUsd, 'USD')} · ${perPrCost}${suffix}`);
};

export const doraTooltip = (input: TooltipInput): string => {
  const { point, metric, available } = input;
  const { period } = point;
  const partial = period.partial ? ` · ${CARD_COPY.partial(formatShortDay(period.endMs))}` : '';
  const tokensPerPr = perPr(point.tokens, point.prsMerged);
  const body = [
    ...(available.dora ? [row(doraLabel(metric), formatDoraValue(metric, doraValue(metric, point)))] : []),
    ...(available.tokens ? tokenRows(input) : []),
    ...(available.dora ? ['<tr><td colspan="2"><hr/></td></tr>', ...defectRows(input)] : []),
    ...(available.dora
      ? [
          row(
            CARD_COPY.prsTokens,
            `${formatCount(point.prsMerged)} · ${tokensPerPr === null ? COPY.emptyValue : formatTokens(tokensPerPr)}`,
          ),
        ]
      : []),
    ...(available.tokens ? [costRow(input)] : []),
  ];
  return `<div><b>${formatPeriodHeading(period)}${partial}</b> <span>${CARD_COPY.clickHint}</span></div><table width="100%" cellspacing="0" cellpadding="2">${body.join('')}</table>`;
};

export const tooltipMinWidthCss = `min-width:${DORA_CHART.tooltipMinWidth}px`;
