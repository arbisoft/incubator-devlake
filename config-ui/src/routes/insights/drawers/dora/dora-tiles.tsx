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

import { METRIC_STATE, type HealthMetric } from '@/api/insights';
import { MetricTile, STATUS_BADGE_VARIANT, StatusBadge } from '@/ui';

import { AXIS_STATUS, BAND_LABEL, COPY } from '../../constants';
import { DORA_DRAWER_METRICS } from '../../dora-constants';
import type { AxisStates } from '../../types';
import { lookupMetric } from '../../utils/axes';
import { formatFixed, formatValue } from '../../utils/format';
import { bandTone } from '../../utils/tones';
import { DetailLine, DoraTileRow, Heading, Section } from '../styled';

const DORA_DRAWER_COPY = COPY.dora.drawer;

const Tile = ({ label, metric }: { label: string; metric: HealthMetric }) => {
  const { state, value, score, band } = metric.current;
  if (state === METRIC_STATE.TIMED_OUT || state === METRIC_STATE.ERROR) {
    return (
      <MetricTile
        label={label}
        value={COPY.emptyValue}
        detail={state === METRIC_STATE.TIMED_OUT ? DORA_DRAWER_COPY.timedOut : DORA_DRAWER_COPY.error}
        bordered
      />
    );
  }
  const chip = band && (
    <StatusBadge tone={bandTone(band)} label={BAND_LABEL[band]} variant={STATUS_BADGE_VARIANT.CHIP} />
  );
  const text = score === null ? DORA_DRAWER_COPY.noScore : DORA_DRAWER_COPY.score(formatFixed(score, 0));
  const detail = (
    <DetailLine>
      {chip}
      {text}
    </DetailLine>
  );
  return <MetricTile label={label} value={formatValue(value, metric.unit)} detail={detail} bordered />;
};

export const DoraTiles = ({ states }: { states: AxisStates }) => (
  <Section>
    <Heading>{DORA_DRAWER_COPY.five}</Heading>
    <DoraTileRow>
      {DORA_DRAWER_METRICS.map(({ key, axis }) => {
        const label = DORA_DRAWER_COPY.metrics[key];
        const lookup = lookupMetric(states[axis], key);
        if (lookup.status === AXIS_STATUS.PENDING) {
          return (
            <MetricTile key={key} label={label} value="" detail={<Skeleton.Input active size="small" />} bordered />
          );
        }
        if (lookup.status === AXIS_STATUS.FAILED) {
          return (
            <MetricTile key={key} label={label} value={COPY.emptyValue} detail={DORA_DRAWER_COPY.error} bordered />
          );
        }
        return lookup.metric ? (
          <Tile key={key} label={label} metric={lookup.metric} />
        ) : (
          <MetricTile key={key} label={label} value={COPY.emptyValue} detail={DORA_DRAWER_COPY.noScore} bordered />
        );
      })}
    </DoraTileRow>
  </Section>
);
