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

import { DownOutlined, RightOutlined } from '@ant-design/icons';
import type { TableColumnsType } from 'antd';
import { useMemo, useState } from 'react';

import { DataTable, EMPTY_STATE_SIZE } from '@/ui';

import { COPY } from '../../constants';
import type { ModelFamily, PeriodAvailability } from '../../types';
import type { PeriodPoint } from '../../utils/dora-series';
import { formatShare, formatTokens } from '../../utils/format';
import { buildMixRows, type MixRow } from '../../utils/mix';
import { ChevronButton, Heading, Section } from '../styled';

import { MixBar, MixSegment, ModelName, Swatch } from './period-styled';

const MIX_COPY = COPY.dora.period.mix;
const familyName = (family: ModelFamily) => COPY.dora.card.families[family];

export const PeriodMix = ({ point, available }: { point: PeriodPoint; available: PeriodAvailability }) => {
  const { tokens: loaded, tokensFailed: failed } = available;
  const [expanded, setExpanded] = useState<ReadonlySet<ModelFamily>>(new Set());
  const rows = useMemo(() => buildMixRows(point, familyName, expanded), [point, expanded]);
  const toggle = (family: ModelFamily) =>
    setExpanded((current) => {
      const next = new Set(current);
      if (!next.delete(family)) next.add(family);
      return next;
    });
  const columns = useMemo<TableColumnsType<MixRow>>(
    () => [
      {
        title: MIX_COPY.columns.model,
        key: 'model',
        render: (_, row) =>
          row.kind === 'family' && row.expandable ? (
            <ChevronButton
              type="button"
              aria-expanded={expanded.has(row.family)}
              aria-label={MIX_COPY.expand(row.name)}
              onClick={() => toggle(row.family)}
            >
              {expanded.has(row.family) ? <DownOutlined aria-hidden /> : <RightOutlined aria-hidden />}
              <Swatch $family={row.family} aria-hidden />
              {row.name}
            </ChevronButton>
          ) : (
            <ModelName $child={row.kind === 'model'}>
              <Swatch $family={row.family} aria-hidden />
              {row.name}
            </ModelName>
          ),
      },
      { title: MIX_COPY.columns.tokens, key: 'tokens', align: 'right', render: (_, row) => formatTokens(row.tokens) },
      { title: MIX_COPY.columns.share, key: 'share', align: 'right', render: (_, row) => formatShare(row.share) },
      {
        title: MIX_COPY.columns.perPr,
        key: 'perPr',
        align: 'right',
        render: (_, row) => (row.perPr === null ? COPY.emptyValue : formatTokens(row.perPr)),
      },
    ],
    [expanded],
  );
  const families = rows.filter((row) => row.kind === 'family');
  return (
    <Section>
      <Heading>{MIX_COPY.heading}</Heading>
      <MixBar aria-hidden>
        {families.map((row) => (
          <MixSegment key={row.id} $family={row.family} $share={row.share} />
        ))}
      </MixBar>
      <DataTable<MixRow>
        rowKey="id"
        ariaLabel={MIX_COPY.tableLabel}
        loading={!loaded && !failed}
        columns={columns}
        dataSource={rows}
        pagination={false}
        empty={{ title: failed ? COPY.dora.card.failedTokens : MIX_COPY.empty, size: EMPTY_STATE_SIZE.SECTION }}
      />
    </Section>
  );
};
