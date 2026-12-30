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
import type { ReactNode } from 'react';

import {
  GATE_TYPE,
  KIND,
  METRIC_STATE,
  type GateType,
  type HealthAxis,
  type HealthMetric,
  type HealthMetricSetting,
} from '@/api/insights';
import { STATUS_BADGE_VARIANT, STATUS_TONE, StatusBadge } from '@/ui';

import { BAND_LABEL, COPY, GATE_LABEL } from '../../constants';
import { formatDaysTitle, formatFixed, formatScore, formatSigned, formatValue } from '../../utils/format';
import { isDescriptive, metricDelta, windowLabel } from '../../utils/metrics';
import { bandTone } from '../../utils/tones';
import { Caption, Cell, ChevronButton, Delta, Strong } from '../styled';
import { METRIC_COLUMN_WIDTH } from '../table-constants';

export type MetricRow = { id: string; kind: 'metric' | 'detail'; metric: HealthMetric };

type ColumnInput = {
  axis: HealthAxis;
  settings: Map<string, HealthMetricSetting>;
  expanded: string | undefined;
  onToggle: (key: string) => void;
  renderDetail: (metric: HealthMetric) => ReactNode;
};

const METRICS_COPY = COPY.drawer.metrics;
const WEIGHT_DECIMALS = 2;
const COLUMN_COUNT = 5;
const chip = STATUS_BADGE_VARIANT.CHIP;

const gateTone = (type: GateType) => {
  if (type === GATE_TYPE.NA) return STATUS_TONE.NEUTRAL;
  return type === GATE_TYPE.INSUFFICIENT ? STATUS_TONE.WARNING : STATUS_TONE.ERROR;
};

const MetricCell = ({
  metric,
  expanded,
  onToggle,
}: {
  metric: HealthMetric;
  expanded: boolean;
  onToggle: () => void;
}) => {
  const { gate, state } = metric.current;
  const showGate = gate && state !== METRIC_STATE.TIMED_OUT;
  return (
    <Cell>
      <ChevronButton
        type="button"
        aria-expanded={expanded}
        aria-label={METRICS_COPY.expand(metric.label)}
        onClick={onToggle}
      >
        {expanded ? <DownOutlined aria-hidden /> : <RightOutlined aria-hidden />}
        {metric.label}
      </ChevronButton>
      {showGate && (
        <>
          <StatusBadge tone={gateTone(gate.type)} label={GATE_LABEL[gate.type]} variant={chip} />
          <Caption>{gate.reason}</Caption>
        </>
      )}
      {metric.approximate && <StatusBadge tone={STATUS_TONE.NEUTRAL} label={METRICS_COPY.approximate} variant={chip} />}
    </Cell>
  );
};

const ValueCell = ({ metric }: { metric: HealthMetric }) => {
  const { state, value } = metric.current;
  if (state === METRIC_STATE.TIMED_OUT)
    return <StatusBadge tone={STATUS_TONE.WARNING} label={METRICS_COPY.timedOut} variant={chip} />;
  if (state === METRIC_STATE.ERROR)
    return <StatusBadge tone={STATUS_TONE.ERROR} label={METRICS_COPY.error} variant={chip} />;
  return (
    <Cell $align="right">
      <Strong title={formatDaysTitle(value, metric.unit)}>{formatValue(value, metric.unit)}</Strong>
      <Caption>{metric.unit}</Caption>
    </Cell>
  );
};

const ScoreCell = ({ metric }: { metric: HealthMetric }) => {
  const { score, band } = metric.current;
  if (score === null)
    return isDescriptive(metric) ? <Caption>{METRICS_COPY.descriptive}</Caption> : <>{COPY.emptyValue}</>;
  return (
    <Cell $align="right">
      <Strong>{formatScore(score)}</Strong>
      {band && <StatusBadge tone={bandTone(band)} label={BAND_LABEL[band]} variant={chip} />}
    </Cell>
  );
};

export const buildMetricColumns = ({
  axis,
  settings,
  expanded,
  onToggle,
  renderDetail,
}: ColumnInput): TableColumnsType<MetricRow> => {
  const onCell = (index: number) => (row: MetricRow) =>
    row.kind === 'detail' ? { colSpan: index === 0 ? COLUMN_COUNT : 0 } : {};
  const plain = (index: number, render: (metric: HealthMetric) => ReactNode) => (_: unknown, row: MetricRow) => {
    if (row.kind === 'metric') return render(row.metric);
    return index === 0 ? renderDetail(row.metric) : null;
  };

  return [
    {
      title: METRICS_COPY.columns.metric,
      key: 'metric',
      onCell: onCell(0),
      render: plain(0, (metric) => (
        <MetricCell metric={metric} expanded={expanded === metric.key} onToggle={() => onToggle(metric.key)} />
      )),
    },
    {
      title: METRICS_COPY.columns.value,
      key: 'value',
      width: METRIC_COLUMN_WIDTH.value,
      align: 'right',
      onCell: onCell(1),
      render: plain(1, (m) => <ValueCell metric={m} />),
    },
    {
      title: METRICS_COPY.columns.n,
      key: 'n',
      width: METRIC_COLUMN_WIDTH.n,
      align: 'right',
      onCell: onCell(2),
      render: plain(2, (metric) => (
        <Cell $align="right">
          <span>
            {metric.kind === KIND.STORED && metric.current.value === null
              ? COPY.emptyValue
              : `${metric.current.n} / ${metric.minN}`}
          </span>
          <Caption>{windowLabel(metric)}</Caption>
        </Cell>
      )),
    },
    {
      title: METRICS_COPY.columns.score,
      key: 'score',
      width: METRIC_COLUMN_WIDTH.score,
      align: 'right',
      onCell: onCell(3),
      render: plain(3, (m) => <ScoreCell metric={m} />),
    },
    {
      title: METRICS_COPY.columns.delta,
      key: 'delta',
      width: METRIC_COLUMN_WIDTH.delta,
      align: 'right',
      onCell: onCell(4),
      render: plain(4, (metric) => {
        const delta = metricDelta(axis, metric);
        const weight = settings.get(metric.key)?.weight;
        return (
          <Cell $align="right">
            {delta === null ? (
              <span>{COPY.emptyValue}</span>
            ) : (
              <Delta $positive={delta >= 0}>{formatSigned(delta)}</Delta>
            )}
            <Caption>{METRICS_COPY.weight(formatFixed(weight, WEIGHT_DECIMALS))}</Caption>
          </Cell>
        );
      }),
    },
  ];
};
