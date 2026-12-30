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

import API from '@/api';
import { QUERY_ID, type RecoverySummaryRow } from '@/api/insights';
import { useRefreshData } from '@/hooks';
import { MetricTile, useRefreshVersion } from '@/ui';

import { COPY } from '../../constants';
import { DAYS_90, DAY_MS } from '../../dora-constants';
import { formatCount, formatValue } from '../../utils/format';
import { toRfc3339 } from '../../utils/periods';
import { Heading, Section, TileRow } from '../styled';

import { BlockFailed } from './block-parts';

const RECOVERY_COPY = COPY.dora.drawer.recovery;
const HOURS = [
  { label: RECOVERY_COPY.mean, key: 'meanH' },
  { label: RECOVERY_COPY.median, key: 'medianH' },
  { label: RECOVERY_COPY.worst, key: 'worstH' },
] as const;

export const RecoveryBlock = ({ project, end }: { project: string; end: string }) => {
  const { version, refresh } = useRefreshVersion();
  const endMs = Date.parse(end);
  const { data, error } = useRefreshData(
    (signal) =>
      API.insights.runQuery<RecoverySummaryRow>(
        QUERY_ID.RECOVERY_SUMMARY,
        project,
        { from: toRfc3339(endMs - DAYS_90 * DAY_MS), to: toRfc3339(endMs) },
        signal,
      ),
    [project, end, version],
  );
  const row = data?.rows[0];
  return (
    <Section>
      <Heading>{RECOVERY_COPY.heading}</Heading>
      {error !== undefined && <BlockFailed error={error} onRetry={refresh} />}
      {error === undefined && !data && <Skeleton active />}
      {data && (
        <TileRow>
          {HOURS.map(({ label, key }) => (
            <MetricTile key={key} label={label} value={formatValue(row?.[key], 'hours')} />
          ))}
          <MetricTile label={RECOVERY_COPY.count} value={formatCount(row?.n ?? 0)} />
        </TileRow>
      )}
    </Section>
  );
};
