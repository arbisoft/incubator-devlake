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

import { Skeleton } from 'antd';
import { useMemo } from 'react';
import { useTheme } from 'styled-components';

import API from '@/api';
import { QUERY_ID, type CycleTimeHistogramRow } from '@/api/insights';
import { useRefreshData } from '@/hooks';
import { useRefreshVersion } from '@/ui';
import { EChart } from '@/ui/echart';

import { COPY } from '../../constants';
import { DAYS_28, DAY_MS } from '../../dora-constants';
import { toRfc3339 } from '../../utils/periods';
import { Heading, Hint, Section } from '../styled';

import { BlockFailed } from './block-parts';
import { buildHistogramOption } from './histogram-option';

const HISTOGRAM_COPY = COPY.dora.drawer.histogram;

export const HistogramBlock = ({ project, end }: { project: string; end: string }) => {
  const { version, refresh } = useRefreshVersion();
  const endMs = Date.parse(end);
  const theme = useTheme();
  const { data, error } = useRefreshData(
    (signal) =>
      API.insights.runQuery<CycleTimeHistogramRow>(
        QUERY_ID.CYCLE_TIME_HISTOGRAM,
        project,
        { from: toRfc3339(endMs - DAYS_28 * DAY_MS), to: toRfc3339(endMs) },
        signal,
      ),
    [project, end, version],
  );
  const rows = data?.rows;
  const option = useMemo(
    () => rows && buildHistogramOption({ rows, chart: theme.chart, colors: theme.colors }),
    [rows, theme],
  );

  return (
    <Section>
      <Heading>{HISTOGRAM_COPY.heading}</Heading>
      {error !== undefined && <BlockFailed error={error} onRetry={refresh} />}
      {error === undefined && !data && <Skeleton active />}
      {rows?.length === 0 && <Hint>{HISTOGRAM_COPY.empty}</Hint>}
      {option && rows && rows.length > 0 && (
        <EChart
          option={option}
          height={theme.layout.insightsChartHeight.histogram}
          ariaLabel={HISTOGRAM_COPY.chartLabel}
        />
      )}
    </Section>
  );
};
