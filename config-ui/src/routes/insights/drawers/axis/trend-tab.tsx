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

import { TableOutlined } from '@ant-design/icons';
import { Button, Select, Skeleton } from 'antd';
import { useMemo, useState } from 'react';
import { useTheme } from 'styled-components';

import API from '@/api';
import { KIND, METRIC_STATE, type HealthAxis, type TrendResponse } from '@/api/insights';
import { useRefreshData } from '@/hooks';
import {
  EMPTY_STATE_SIZE,
  EmptyState,
  IconButton,
  STATUS_BADGE_VARIANT,
  STATUS_TONE,
  StatusBadge,
  useRefreshVersion,
} from '@/ui';
import { EChart } from '@/ui/echart';

import { TREND } from '../../chart-constants';
import { COPY, TREND_SERIES_AXIS } from '../../constants';
import { isBusy } from '../../utils/busy';
import { Caption, Controls, Hint, Stack } from '../styled';

import { buildTrendOption } from './trend-option';
import { TrendTable } from './trend-table';

const TREND_COPY = COPY.drawer.trend;

type TrendTabProps = { project: string; axis: HealthAxis; asOf: string | undefined; reload?: number };

const hasNoHistory = (trend: TrendResponse, key: string) =>
  trend.points.every((point) => point.metrics.find((metric) => metric.key === key)?.state !== METRIC_STATE.OK);

export const TrendTab = ({ project, axis, asOf, reload = 0 }: TrendTabProps) => {
  const theme = useTheme();
  const { version, refresh } = useRefreshVersion();
  const [selected, setSelected] = useState(TREND_SERIES_AXIS);
  const [tableView, setTableView] = useState(false);
  const { data, error } = useRefreshData(
    (signal) => API.insights.getTrend(project, axis.key, { asOf }, signal),
    [project, axis.key, asOf, version, reload],
  );
  const metric = axis.metrics.find((item) => item.key === selected);
  const name = metric?.label ?? TREND_COPY.axisScore;
  const options = [
    { label: TREND_COPY.axisScore, value: TREND_SERIES_AXIS },
    ...axis.metrics.map((item) => ({ label: item.label, value: item.key })),
  ];
  const option = useMemo(
    () =>
      data &&
      buildTrendOption({
        points: data.points,
        metricKey: metric ? metric.key : null,
        unit: metric?.unit ?? '',
        name,
        bandAlpha: theme.mode === 'dark' ? TREND.bandAlphaDark : TREND.bandAlphaLight,
        chart: theme.chart,
        colors: theme.colors,
      }),
    [data, metric, name, theme],
  );
  const stored = metric?.kind === KIND.STORED;
  const empty = stored && data !== undefined && metric !== undefined && hasNoHistory(data, metric.key);
  let note: string | undefined;
  if (metric?.approximate) note = TREND_COPY.approximateNote;
  else if (stored && !empty) note = TREND_COPY.storedNote;

  if (error !== undefined) {
    return (
      <EmptyState
        size={EMPTY_STATE_SIZE.SECTION}
        title={TREND_COPY.failed}
        description={isBusy(error) ? TREND_COPY.busy : undefined}
        action={<Button onClick={refresh}>{TREND_COPY.retry}</Button>}
      />
    );
  }

  return (
    <Stack>
      <Controls>
        <Select aria-label={TREND_COPY.selectLabel} options={options} value={selected} onChange={setSelected} />
        {metric?.approximate && (
          <StatusBadge tone={STATUS_TONE.NEUTRAL} label={TREND_COPY.approximate} variant={STATUS_BADGE_VARIANT.CHIP} />
        )}
        <IconButton
          icon={<TableOutlined />}
          label={tableView ? TREND_COPY.viewAsChart : TREND_COPY.viewAsTable}
          onClick={() => setTableView((current) => !current)}
        />
      </Controls>
      {note && <Hint>{note}</Hint>}
      {!data && (
        <>
          <Skeleton active />
          <Caption>{TREND_COPY.loading}</Caption>
        </>
      )}
      {empty && (
        <EmptyState size={EMPTY_STATE_SIZE.SECTION} title={TREND_COPY.noHistory} description={TREND_COPY.storedNote} />
      )}
      {data && !empty && tableView && (
        <TrendTable points={data.points} metricKey={metric ? metric.key : null} unit={metric?.unit ?? ''} name={name} />
      )}
      {option && !empty && !tableView && (
        <EChart
          option={option}
          height={theme.layout.insightsChartHeight.trend}
          ariaLabel={TREND_COPY.chartLabel(name)}
        />
      )}
    </Stack>
  );
};
