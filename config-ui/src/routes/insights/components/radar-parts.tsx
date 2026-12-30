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

import type { TableColumnsType } from 'antd';
import { useMemo } from 'react';

import type { Axis } from '@/api/insights';
import { DataTable, EMPTY_STATE_SIZE, StatusBadge, STATUS_BADGE_VARIANT } from '@/ui';

import { AXIS_STATUS, BAND_LABEL, COPY } from '../constants';
import { formatCoverage, formatScore, formatSigned, formatBand } from '../utils/format';
import type { RadarAxis } from '../utils/radar-axes';
import { bandTone } from '../utils/tones';

import { KeyboardAnchor, KeyboardList, Legend, LegendItem, Swatch } from './radar-styled';

const axisSummary = (axis: RadarAxis): string => {
  if (axis.status === AXIS_STATUS.PENDING) return COPY.radar.loading;
  if (axis.status === AXIS_STATUS.FAILED) return COPY.radar.failed;
  if (axis.score === null) return COPY.radar.suppressed;
  return COPY.radar.summaryScored(formatScore(axis.score), formatBand(axis.band));
};

export const RadarLegend = ({ overlay, vertical = false }: { overlay: boolean; vertical?: boolean }) => (
  <Legend $vertical={vertical} aria-label={COPY.radar.chartLabel}>
    <LegendItem>
      <Swatch $kind="current" aria-hidden />
      {COPY.radar.legend.current}
    </LegendItem>
    {overlay && (
      <LegendItem>
        <Swatch $kind="previous" aria-hidden />
        {COPY.radar.legend.previous}
      </LegendItem>
    )}
    <LegendItem>
      <Swatch $kind="target" aria-hidden />
      {COPY.radar.legend.target}
    </LegendItem>
    <LegendItem>
      <Swatch $kind="hollow" aria-hidden />
      {COPY.radar.legend.suppressed}
    </LegendItem>
  </Legend>
);

type KeyboardProps = { axes: RadarAxis[]; onOpenAxis: (axis: Axis) => void };

export const RadarKeyboardList = ({ axes, onOpenAxis }: KeyboardProps) => (
  <KeyboardAnchor>
    <KeyboardList aria-label={COPY.radar.keyboardLabel}>
      {axes.map((axis) => (
        <li key={axis.key}>
          <button type="button" disabled={axis.status !== AXIS_STATUS.READY} onClick={() => onOpenAxis(axis.key)}>
            {COPY.radar.open(axis.label, axisSummary(axis))}
          </button>
        </li>
      ))}
    </KeyboardList>
  </KeyboardAnchor>
);

export const RadarTable = ({ axes }: { axes: RadarAxis[] }) => {
  const columns = useMemo<TableColumnsType<RadarAxis>>(
    () => [
      { title: COPY.radar.columns.axis, dataIndex: 'label', key: 'axis' },
      {
        title: COPY.radar.columns.score,
        key: 'score',
        align: 'right',
        render: (_, axis) => (axis.status === AXIS_STATUS.READY ? formatScore(axis.score) : axisSummary(axis)),
      },
      {
        title: COPY.radar.columns.band,
        key: 'band',
        render: (_, axis) =>
          axis.band ? (
            <StatusBadge tone={bandTone(axis.band)} label={BAND_LABEL[axis.band]} variant={STATUS_BADGE_VARIANT.CHIP} />
          ) : (
            COPY.emptyValue
          ),
      },
      {
        title: COPY.radar.columns.previous,
        key: 'previous',
        align: 'right',
        render: (_, axis) => formatScore(axis.previousScore),
      },
      {
        title: COPY.radar.columns.change,
        key: 'change',
        align: 'right',
        render: (_, axis) => formatSigned(axis.change),
      },
      {
        title: COPY.radar.columns.coverage,
        key: 'coverage',
        align: 'right',
        render: (_, axis) => (axis.coverage === null ? COPY.emptyValue : formatCoverage(axis.coverage)),
      },
    ],
    [],
  );
  return (
    <DataTable<RadarAxis>
      rowKey="key"
      ariaLabel={COPY.radar.tableLabel}
      loading={false}
      columns={columns}
      dataSource={axes}
      pagination={false}
      empty={{ title: COPY.radar.emptyTable, size: EMPTY_STATE_SIZE.SECTION }}
    />
  );
};
