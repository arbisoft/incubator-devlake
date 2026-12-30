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

import { useMemo, useState } from 'react';

import { AXIS, type HealthAxis, type HealthMetric, type HealthMetricSetting, type Liveness } from '@/api/insights';
import { DataTable, EMPTY_STATE_SIZE } from '@/ui';

import { COPY } from '../../constants';
import { SettingsNotice } from '../../scoring/settings-notice';
import { TurnedOffMetrics } from '../../scoring/turned-off-metrics';
import { Hint, Stack } from '../styled';

import { AiTiles } from './ai-tiles';
import { AiVsOther } from './ai-vs-other';
import { buildMetricColumns, type MetricRow } from './metric-columns';
import { MetricDetail } from './metric-detail';

type AiContext = { project: string; end: string; liveness: Liveness };

type MetricsTabProps = { axis: HealthAxis; settings: Map<string, HealthMetricSetting>; ai?: AiContext };

const METRICS_COPY = COPY.drawer.metrics;
const DETAIL_SUFFIX = ':detail';

// Rows in backend order; the expanded metric gets a second, full-width row right after it.
const toRows = (metrics: HealthMetric[], expanded: string | undefined): MetricRow[] =>
  metrics.flatMap((metric) => {
    const row: MetricRow = { id: metric.key, kind: 'metric', metric };
    return metric.key === expanded
      ? [row, { id: `${metric.key}${DETAIL_SUFFIX}`, kind: 'detail' as const, metric }]
      : [row];
  });

export const MetricsTab = ({ axis, settings, ai }: MetricsTabProps) => {
  const [expanded, setExpanded] = useState<string>();
  const rows = useMemo(() => toRows(axis.metrics, expanded), [axis.metrics, expanded]);
  const columns = useMemo(
    () =>
      buildMetricColumns({
        axis,
        settings,
        expanded,
        onToggle: (key) => setExpanded((current) => (current === key ? undefined : key)),
        renderDetail: (metric) => <MetricDetail metric={metric} setting={settings.get(metric.key)} />,
      }),
    [axis, settings, expanded],
  );

  return (
    <Stack>
      <Hint>{METRICS_COPY.hint}</Hint>
      {axis.key === AXIS.AI_LEVERAGE && <AiTiles axis={axis} />}
      {axis.key === AXIS.AI_LEVERAGE && ai && <AiVsOther axis={axis} {...ai} />}
      <SettingsNotice />
      <DataTable<MetricRow>
        rowKey="id"
        fitWidth
        ariaLabel={METRICS_COPY.tableLabel(axis.label)}
        loading={false}
        columns={columns}
        dataSource={rows}
        pagination={false}
        empty={{ title: METRICS_COPY.empty, size: EMPTY_STATE_SIZE.SECTION }}
      />
      <TurnedOffMetrics axis={axis} settings={settings} />
    </Stack>
  );
};
