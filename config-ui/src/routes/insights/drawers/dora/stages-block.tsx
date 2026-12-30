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
import { QUERY_ID, STAGE_WINDOW, type DoraStagesRow } from '@/api/insights';
import { useRefreshData } from '@/hooks';
import { VerdictBanner, useRefreshVersion } from '@/ui';
import { EChart } from '@/ui/echart';

import { STAGES_CHART } from '../../chart-constants';
import { COPY } from '../../constants';
import { DAYS_28, DAY_MS } from '../../dora-constants';
import { formatValue } from '../../utils/format';
import { toRfc3339 } from '../../utils/periods';
import { stageHours, stageInsight } from '../../utils/stage-insight';
import { Caption, Heading, Section } from '../styled';

import { BlockFailed } from './block-parts';
import { buildStagesOption, STAGE_KEYS } from './stages-option';

const STAGES_COPY = COPY.dora.drawer.stages;

export const StagesBlock = ({ project, end }: { project: string; end: string }) => {
  const theme = useTheme();
  const { version, refresh } = useRefreshVersion();
  const endMs = Date.parse(end);
  const { data, error } = useRefreshData(
    (signal) =>
      API.insights.runQuery<DoraStagesRow>(
        QUERY_ID.DORA_STAGES,
        project,
        { from: toRfc3339(endMs - DAYS_28 * DAY_MS), to: toRfc3339(endMs) },
        signal,
      ),
    [project, end, version],
  );
  const current = data?.rows.find((row) => row.window === STAGE_WINDOW.CURRENT);
  const previous = data?.rows.find((row) => row.window === STAGE_WINDOW.PREVIOUS);
  const option = useMemo(
    () => buildStagesOption({ current, previous, chart: theme.chart, colors: theme.colors }),
    [current, previous, theme],
  );
  const insight = stageInsight(current, previous);

  return (
    <Section>
      <Heading>{STAGES_COPY.heading}</Heading>
      {error !== undefined && <BlockFailed error={error} onRetry={refresh} />}
      {error === undefined && !data && <Skeleton active />}
      {data && (
        <>
          {insight && (
            <VerdictBanner tone={insight.tone} tag={insight.tag}>
              {insight.text}
            </VerdictBanner>
          )}
          <EChart option={option} height={STAGES_CHART.height} ariaLabel={STAGES_COPY.chartLabel} />
          {current && current.n > 0 && (
            <Caption>
              {STAGE_KEYS.map((key, index) =>
                STAGES_COPY.key(STAGES_COPY.names[key], formatValue(stageHours(current)[index], 'hours')),
              ).join(' · ')}
            </Caption>
          )}
        </>
      )}
    </Section>
  );
};
