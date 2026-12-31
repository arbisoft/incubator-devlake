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
import { useMemo, useState } from 'react';

import API from '@/api';
import { PR_OUTCOME, QUERY_ID, type PeriodPrRow, type PrOutcome } from '@/api/insights';
import { useRefreshData } from '@/hooks';
import {
  DataTable,
  EMPTY_STATE_SIZE,
  EmptyState,
  ExternalLink,
  STATUS_BADGE_VARIANT,
  STATUS_TONE,
  StatusBadge,
  useRefreshVersion,
  type StatusTone,
} from '@/ui';

import { COPY } from '../../constants';
import { PERIOD_PAGE_SIZE } from '../../dora-constants';
import { isBusy } from '../../utils/busy';
import { formatValue } from '../../utils/format';
import { toRfc3339, type Period } from '../../utils/periods';
import { Caption, Cell, Heading, Section, Strong } from '../styled';
import { PERIOD_PR_COLUMN_WIDTH } from '../table-constants';

import { Mono, PagerCaption } from './period-styled';

const PRS_COPY = COPY.dora.period.prs;

const OUTCOME_TONE: Record<PrOutcome, StatusTone> = {
  [PR_OUTCOME.FAILED_DEPLOYMENT]: STATUS_TONE.ERROR,
  [PR_OUTCOME.REWORKED]: STATUS_TONE.WARNING,
  [PR_OUTCOME.NOT_DEPLOYED]: STATUS_TONE.NEUTRAL,
  [PR_OUTCOME.CLEAN]: STATUS_TONE.SUCCESS,
};

const COLUMNS: TableColumnsType<PeriodPrRow> = [
  {
    title: PRS_COPY.columns.pr,
    key: 'pr',
    width: PERIOD_PR_COLUMN_WIDTH.pr,
    render: (_, row) =>
      row.url ? (
        <ExternalLink href={row.url}>
          <Mono>{row.key}</Mono>
        </ExternalLink>
      ) : (
        <Mono>{row.key}</Mono>
      ),
  },
  {
    title: PRS_COPY.columns.title,
    key: 'title',
    render: (_, row) => (
      <Cell>
        <Strong>{row.title}</Strong>
        <Caption>{PRS_COPY.detail(row.repo, row.ai, row.model)}</Caption>
      </Cell>
    ),
  },
  {
    title: PRS_COPY.columns.toMerge,
    key: 'toMerge',
    width: PERIOD_PR_COLUMN_WIDTH.toMerge,
    align: 'right',
    render: (_, row) => formatValue(row.toMergeH, 'hours'),
  },
  {
    title: PRS_COPY.columns.outcome,
    key: 'outcome',
    width: PERIOD_PR_COLUMN_WIDTH.outcome,
    render: (_, row) => (
      <StatusBadge
        tone={OUTCOME_TONE[row.outcome]}
        label={PRS_COPY.outcomes[row.outcome]}
        variant={STATUS_BADGE_VARIANT.CHIP}
      />
    ),
  },
];

type PeriodPrsProps = { project: string; period: Period; fallbackTotal: number | undefined };

export const PeriodPrs = ({ project, period, fallbackTotal }: PeriodPrsProps) => {
  const [page, setPage] = useState(1);
  const { version, refresh } = useRefreshVersion();
  const { data, error } = useRefreshData(
    (signal) =>
      API.insights.runQuery<PeriodPrRow>(
        QUERY_ID.PERIOD_PRS,
        project,
        {
          from: toRfc3339(period.startMs),
          to: toRfc3339(period.endMs),
          limit: PERIOD_PAGE_SIZE,
          offset: (page - 1) * PERIOD_PAGE_SIZE,
        },
        signal,
      ),
    [project, period.startMs, period.endMs, page, version],
  );
  const rows = useMemo(() => data?.rows ?? [], [data]);
  const total: number | undefined = rows[0]?.total ?? fallbackTotal;
  const first = (page - 1) * PERIOD_PAGE_SIZE + 1;

  return (
    <Section>
      <Heading>{PRS_COPY.heading(total)}</Heading>
      {error === undefined ? (
        <>
          <DataTable<PeriodPrRow>
            rowKey="id"
            ariaLabel={PRS_COPY.tableLabel}
            loading={data === undefined}
            columns={COLUMNS}
            fitWidth
            dataSource={rows}
            pagination={{
              page,
              pageSize: PERIOD_PAGE_SIZE,
              total: total ?? 0,
              pageSizeOptions: [PERIOD_PAGE_SIZE],
              onPageChange: setPage,
              onPageSizeChange: () => undefined,
            }}
            empty={{ title: PRS_COPY.empty, size: EMPTY_STATE_SIZE.SECTION }}
          />
          {rows.length > 0 && (
            <PagerCaption>{PRS_COPY.showing(first, first + rows.length - 1, rows[0].total)}</PagerCaption>
          )}
        </>
      ) : (
        <EmptyState
          size={EMPTY_STATE_SIZE.SECTION}
          title={PRS_COPY.failed}
          description={isBusy(error) ? COPY.dora.card.busy : undefined}
          action={<Button onClick={refresh}>{PRS_COPY.retry}</Button>}
        />
      )}
    </Section>
  );
};
