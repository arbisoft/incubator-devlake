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

import { Button, type TableColumnsType } from 'antd';
import { useMemo } from 'react';

import { DataTable, EMPTY_STATE_SIZE, EmptyState } from '@/ui';

import { COPY } from '../constants';
import { FAMILY_ORDER } from '../dora-constants';
import type { LandingCharts } from '../hooks/use-landing-charts';
import type { ChartAvailability, DoraMetric, ModelFamily } from '../types';
import { doraLabel, doraValue, formatDoraValue } from '../utils/dora-metrics';
import type { PeriodPoint } from '../utils/dora-series';
import { formatCount, formatFixed, formatTokens, formatValue } from '../utils/format';
import { periodOpenLabel } from '../utils/period-labels';
import { formatPeriodHeading } from '../utils/periods';

import { Notice, OverlayText, OverlayTitle } from './dora-styled';
import { KeyboardAnchor, KeyboardList } from './radar-styled';

const CARD_COPY = COPY.dora.card;
const DECIMALS = 1;

export const DoraKeyboardList = ({
  points,
  onOpenPeriod,
}: {
  points: PeriodPoint[];
  onOpenPeriod: (period: string) => void;
}) => (
  <KeyboardAnchor>
    <KeyboardList aria-label={CARD_COPY.keyboardLabel}>
      {points.map(({ period }) => (
        <li key={period.key}>
          <button type="button" onClick={() => onOpenPeriod(period.key)}>
            {periodOpenLabel(period)}
          </button>
        </li>
      ))}
    </KeyboardList>
  </KeyboardAnchor>
);

type FailedNoticeProps = {
  failed: { dora: boolean; tokens: boolean };
  busy: boolean;
  charts: Pick<LandingCharts, 'retryDora' | 'retryTokens'>;
};

export const FailedNotice = ({ failed, busy, charts }: FailedNoticeProps) => {
  if (!failed.dora && !failed.tokens) return null;
  return (
    <Notice role="status">
      <OverlayTitle>{failed.dora ? CARD_COPY.failedDora : CARD_COPY.failedTokens}</OverlayTitle>
      {busy && <OverlayText>{CARD_COPY.busy}</OverlayText>}
      <Button size="small" onClick={failed.dora ? charts.retryDora : charts.retryTokens}>
        {CARD_COPY.retry}
      </Button>
    </Notice>
  );
};

export const FailedBoth = ({ busy, onRetry }: { busy: boolean; onRetry: () => void }) => (
  <EmptyState
    size={EMPTY_STATE_SIZE.SECTION}
    title={CARD_COPY.failedChart}
    description={busy ? CARD_COPY.busy : undefined}
    action={<Button onClick={onRetry}>{CARD_COPY.retry}</Button>}
  />
);

type DoraTableProps = {
  points: PeriodPoint[];
  families: ModelFamily[];
  metric: DoraMetric;
  available: ChartAvailability;
};

const defects = (rate: number | null, count: number) =>
  rate === null ? COPY.emptyValue : `${formatFixed(rate, DECIMALS)} (${formatCount(count)})`;

export const DoraTable = ({ points, families, metric, available }: DoraTableProps) => {
  const columns = useMemo<TableColumnsType<PeriodPoint>>(
    () => [
      { title: CARD_COPY.columns.period, key: 'period', render: (_, point) => formatPeriodHeading(point.period) },
      {
        title: doraLabel(metric),
        key: 'metric',
        align: 'right',
        render: (_, point) => (available.dora ? formatDoraValue(metric, doraValue(metric, point)) : COPY.emptyValue),
      },
      ...FAMILY_ORDER.filter((family) => families.includes(family)).map((family) => ({
        title: CARD_COPY.families[family],
        key: family,
        align: 'right' as const,
        render: (_: unknown, point: PeriodPoint) =>
          available.tokens ? formatTokens(point.byFamily[family]) : COPY.emptyValue,
      })),
      {
        title: CARD_COPY.columns.prod,
        key: 'prod',
        align: 'right',
        render: (_, point) => (available.dora ? defects(point.defectsProdPer100, point.defectsProd) : COPY.emptyValue),
      },
      {
        title: CARD_COPY.columns.staging,
        key: 'staging',
        align: 'right',
        render: (_, point) =>
          available.dora ? defects(point.defectsStagingPer100, point.defectsStaging) : COPY.emptyValue,
      },
      {
        title: CARD_COPY.columns.prs,
        key: 'prs',
        align: 'right',
        render: (_, point) => (available.dora ? formatCount(point.prsMerged) : COPY.emptyValue),
      },
      {
        title: CARD_COPY.columns.cost,
        key: 'cost',
        align: 'right',
        render: (_, point) => (available.tokens ? formatValue(point.costUsd, 'USD') : COPY.emptyValue),
      },
    ],
    [families, metric, available],
  );
  return (
    <DataTable<PeriodPoint>
      rowKey={(point) => point.period.key}
      ariaLabel={CARD_COPY.tableLabel}
      loading={false}
      columns={columns}
      dataSource={points}
      pagination={false}
      empty={{ title: CARD_COPY.emptyTable, size: EMPTY_STATE_SIZE.SECTION }}
    />
  );
};
