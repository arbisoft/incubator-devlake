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
import { Skeleton, type TableColumnsType } from 'antd';
import { useMemo, useState } from 'react';
import { useTheme } from 'styled-components';

import API from '@/api';
import { AI_VS_OTHER_METRIC, QUERY_ID, type AiVsOtherRow, type HealthAxis, type Liveness } from '@/api/insights';
import { useRefreshData } from '@/hooks';
import {
  DataTable,
  EMPTY_STATE_SIZE,
  IconButton,
  STATUS_BADGE_VARIANT,
  STATUS_TONE,
  StatusBadge,
  useRefreshVersion,
} from '@/ui';
import { EChart } from '@/ui/echart';

import { COPY, METRIC_KEY } from '../../constants';
import { DAYS_28, DAY_MS } from '../../dora-constants';
import { formatAiVsValue, ratioOf, suppressionReason } from '../../utils/ai-vs';
import { formatRatioTimes } from '../../utils/format';
import { toRfc3339 } from '../../utils/periods';
import { BlockFailed } from '../dora/block-parts';
import { Caption, Controls, Heading, Hint, Section, Strong } from '../styled';

import { buildAiVsOption, orderRows } from './ai-vs-option';
import { Suppressed } from './ai-vs-styled';

const AI_VS_COPY = COPY.dora.aiVs;

type AiVsOtherProps = { project: string; axis: HealthAxis; end: string; liveness: Liveness };

const columns: TableColumnsType<AiVsOtherRow> = [
  { title: AI_VS_COPY.columns.metric, key: 'metric', render: (_, row) => AI_VS_COPY.labels[row.metric] },
  { title: AI_VS_COPY.columns.ai, key: 'ai', align: 'right', render: (_, row) => formatAiVsValue(row.metric, row.ai) },
  {
    title: AI_VS_COPY.columns.other,
    key: 'other',
    align: 'right',
    render: (_, row) => formatAiVsValue(row.metric, row.other),
  },
  { title: AI_VS_COPY.columns.ratio, key: 'ratio', align: 'right', render: (_, row) => formatRatioTimes(ratioOf(row)) },
];

export const AiVsOther = ({ project, axis, end, liveness }: AiVsOtherProps) => {
  const theme = useTheme();
  const [tableView, setTableView] = useState(false);
  const { version, refresh } = useRefreshVersion();
  const endMs = Date.parse(end);
  const { data, error } = useRefreshData(
    (signal) =>
      API.insights.runQuery<AiVsOtherRow>(
        QUERY_ID.AI_VS_OTHER,
        project,
        { from: toRfc3339(endMs - DAYS_28 * DAY_MS), to: toRfc3339(endMs) },
        signal,
      ),
    [project, end, version],
  );
  const rows = useMemo(() => orderRows(data?.rows ?? []), [data]);
  const option = useMemo(() => buildAiVsOption({ rows, chart: theme.chart, colors: theme.colors }), [rows, theme]);
  const lead = rows.find((row) => row.metric === AI_VS_OTHER_METRIC.LEAD_TIME_P50_H);
  const reason = suppressionReason({
    rows,
    liveness,
    ratioMetric: axis.metrics.find((metric) => metric.key === METRIC_KEY.AI_LEAD_TIME_RATIO),
  });
  const heading = AI_VS_COPY.heading(String(lead?.aiN ?? COPY.emptyValue), String(lead?.otherN ?? COPY.emptyValue));

  let body: React.ReactNode;
  if (error !== undefined) body = <BlockFailed error={error} onRetry={refresh} />;
  else if (!data) body = <Skeleton active />;
  else if (reason) {
    body = (
      <Suppressed $height={theme.layout.insightsChartHeight.aiVs}>
        <StatusBadge tone={STATUS_TONE.WARNING} label={AI_VS_COPY.suppressedChip} variant={STATUS_BADGE_VARIANT.CHIP} />
        <Strong>{AI_VS_COPY.suppressedTitle}</Strong>
        <Caption>{reason}</Caption>
      </Suppressed>
    );
  } else if (rows.length === 0) body = <Hint>{AI_VS_COPY.empty}</Hint>;
  else if (tableView) {
    body = (
      <DataTable<AiVsOtherRow>
        rowKey="metric"
        ariaLabel={AI_VS_COPY.tableLabel}
        loading={false}
        columns={columns}
        dataSource={rows}
        pagination={false}
        empty={{ title: AI_VS_COPY.empty, size: EMPTY_STATE_SIZE.SECTION }}
      />
    );
  } else
    body = <EChart option={option} height={theme.layout.insightsChartHeight.aiVs} ariaLabel={AI_VS_COPY.chartLabel} />;

  return (
    <Section>
      <Controls>
        <Heading>{heading}</Heading>
        {data && !reason && rows.length > 0 && (
          <IconButton
            icon={<TableOutlined />}
            label={tableView ? COPY.radar.viewAsChart : COPY.radar.viewAsTable}
            onClick={() => setTableView((current) => !current)}
          />
        )}
      </Controls>
      {body}
      <Caption>{AI_VS_COPY.caption}</Caption>
    </Section>
  );
};
