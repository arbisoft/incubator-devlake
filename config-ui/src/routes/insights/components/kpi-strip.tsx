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

import { AXIS, type Axis, type HealthMetric } from '@/api/insights';
import { StatusBadge, STATUS_BADGE_VARIANT } from '@/ui';

import { AXES_TOTAL, AXIS_STATUS, BAND_LABEL, COPY, METRIC_KEY } from '../constants';
import type { ActionSummary } from '../hooks/use-action-summary';
import type { AxisState, AxisStates } from '../types';
import { countByStatus, lookupMetric, readyAxes, weakestAxis } from '../utils/axes';
import { formatRatioTimes, formatScore, formatSigned, formatValue, formatBand } from '../utils/format';
import { computeOverall } from '../utils/overall';
import { bandTone, scoreTone, stripeTone } from '../utils/tones';

import { Grid, Urgent } from './kpi-styled';
import { MetricTile, PendingTile, problemOf, UnavailableTile } from './kpi-tiles';

type KpiStripProps = {
  states: AxisStates;
  queue: ActionSummary;
  onOpenAxis: (axis: Axis) => void;
  onOpenDora?: () => void;
  onOpenQueue?: () => void;
  onOpenSuppressed?: () => void;
};

type MetricTileProps = { state: AxisState; label: string; onOpen?: () => void };

const opener = (action?: () => void) => (action ? { onClick: action, hoverHint: COPY.kpi.drillHint } : {});

const OverallTiles = ({
  states,
  onOpenAxis,
  onOpenSuppressed,
}: Pick<KpiStripProps, 'states' | 'onOpenAxis' | 'onOpenSuppressed'>) => {
  const axes = readyAxes(states);
  if (countByStatus(states, AXIS_STATUS.PENDING) > 0) {
    return (
      <>
        <PendingTile label={COPY.kpi.overall.label} />
        <PendingTile label={COPY.kpi.weakest.label} />
      </>
    );
  }
  if (axes.length === 0) {
    return (
      <>
        <UnavailableTile label={COPY.kpi.overall.label} detail={COPY.kpi.failedAxis} />
        <UnavailableTile label={COPY.kpi.weakest.label} detail={COPY.kpi.failedAxis} />
      </>
    );
  }
  const overall = computeOverall(axes, AXES_TOTAL);
  const weakest = weakestAxis(axes);
  const open = weakest ? opener(() => onOpenAxis(weakest.key)) : {};
  const openOverall = weakest ? open : opener(onOpenSuppressed);
  const detail =
    overall.score === null
      ? overall.suppressedReason
      : `${COPY.kpi.delta(formatSigned(overall.change))} · ${COPY.kpi.overall.axesScored(overall.axesScored, overall.enabled)}`;
  return (
    <>
      <MetricTile
        label={COPY.kpi.overall.label}
        value={formatScore(overall.score)}
        detail={detail}
        stripeTone={stripeTone(scoreTone(overall.score))}
        {...openOverall}
      />
      <MetricTile
        label={COPY.kpi.weakest.label}
        value={weakest ? formatScore(weakest.score) : COPY.kpi.weakest.suppressed}
        detail={weakest ? COPY.kpi.weakest.detail(weakest.label, formatBand(weakest.band)) : COPY.kpi.weakest.none}
        stripeTone={stripeTone(scoreTone(weakest?.score))}
        {...open}
      />
    </>
  );
};

const metricOf = (state: AxisState, key: string): HealthMetric | undefined => {
  const lookup = lookupMetric(state, key);
  return lookup.status === AXIS_STATUS.READY ? lookup.metric : undefined;
};

const LeadTimeTile = ({ state, label, onOpen }: MetricTileProps) => {
  if (state.status === AXIS_STATUS.PENDING) return <PendingTile label={label} />;
  if (state.status === AXIS_STATUS.FAILED) return <UnavailableTile label={label} detail={COPY.kpi.failedAxis} />;
  const metric = metricOf(state, METRIC_KEY.LEAD_TIME_P50);
  const problem = problemOf(metric);
  if (problem) return <UnavailableTile label={label} {...problem} />;
  const gate = metric?.current.gate?.reason;
  const value = metric?.current.value ?? null;
  if (!metric || value === null) return <UnavailableTile label={label} detail={gate ?? COPY.kpi.leadTime.none} />;
  const { band } = metric.current;
  return (
    <MetricTile
      label={label}
      value={formatValue(value, metric.unit)}
      adornment={
        band && <StatusBadge tone={bandTone(band)} label={BAND_LABEL[band]} variant={STATUS_BADGE_VARIANT.CHIP} />
      }
      detail={gate ?? COPY.kpi.leadTime.detail(formatValue(metric.current.extras?.p85_h, metric.unit))}
      stripeTone={stripeTone(scoreTone(metric.current.score))}
      {...opener(onOpen)}
    />
  );
};

const AiTile = ({ state, label, onOpen }: MetricTileProps) => {
  if (state.status === AXIS_STATUS.PENDING) return <PendingTile label={label} />;
  if (state.status === AXIS_STATUS.FAILED) return <UnavailableTile label={label} detail={COPY.kpi.failedAxis} />;
  const share = metricOf(state, METRIC_KEY.AI_PR_SHARE);
  const problem = problemOf(share);
  if (problem) return <UnavailableTile label={label} {...problem} />;
  const ratio = (key: string) => formatRatioTimes(metricOf(state, key)?.current.value);
  const detail = share?.current.gate
    ? share.current.gate.reason
    : COPY.kpi.ai.detail(ratio(METRIC_KEY.AI_LEAD_TIME_RATIO), ratio(METRIC_KEY.AI_DEFECT_RATIO));
  return (
    <MetricTile
      label={label}
      value={formatValue(share?.current.value, share?.unit ?? '')}
      detail={detail}
      stripeTone={stripeTone(scoreTone(state.axis.score))}
      {...opener(onOpen)}
    />
  );
};

const QueueTile = ({ state, label, queue, onOpen }: MetricTileProps & { queue: ActionSummary }) => {
  if (state.status === AXIS_STATUS.PENDING || (queue.pending && !queue.failed)) return <PendingTile label={label} />;
  if (state.status === AXIS_STATUS.FAILED) return <UnavailableTile label={label} detail={COPY.kpi.failedAxis} />;
  const metric = metricOf(state, METRIC_KEY.ESCAPED_DEFECT_RATE);
  const problem = problemOf(metric);
  if (problem) return <UnavailableTile label={label} {...problem} />;
  const urgent = queue.rows?.[0]?.urgent ?? 0;
  const gate = metric?.current.gate?.reason;
  const queueText = queue.failed ? (
    COPY.kpi.queue.unavailable
  ) : (
    <Urgent $urgent={urgent > 0}>{COPY.kpi.queue.urgent(urgent)}</Urgent>
  );
  return (
    <MetricTile
      label={label}
      value={formatValue(metric?.current.value, metric?.unit ?? '')}
      adornment={COPY.kpi.queue.suffix}
      detail={
        <>
          {gate && `${gate} · `}
          {queueText}
        </>
      }
      stripeTone={stripeTone(scoreTone(metric?.current.score))}
      {...opener(onOpen)}
    />
  );
};

export const KpiStrip = ({ states, queue, onOpenAxis, onOpenDora, onOpenQueue, onOpenSuppressed }: KpiStripProps) => (
  <Grid>
    <OverallTiles states={states} onOpenAxis={onOpenAxis} onOpenSuppressed={onOpenSuppressed} />
    <LeadTimeTile state={states[AXIS.THROUGHPUT]} label={COPY.kpi.leadTime.label} onOpen={onOpenDora} />
    <AiTile state={states[AXIS.AI_LEVERAGE]} label={COPY.kpi.ai.label} onOpen={() => onOpenAxis(AXIS.AI_LEVERAGE)} />
    <QueueTile state={states[AXIS.QUALITY]} label={COPY.kpi.queue.label} queue={queue} onOpen={onOpenQueue} />
  </Grid>
);
