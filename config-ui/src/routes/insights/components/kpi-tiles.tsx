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

import { Skeleton, Tooltip } from 'antd';
import type { ReactNode } from 'react';

import { METRIC_STATE, type HealthMetric } from '@/api/insights';
import {
  METRIC_TILE_LABEL_VARIANT,
  METRIC_TILE_VALUE_VARIANT,
  MetricTile as BaseMetricTile,
  type MetricTileProps,
} from '@/ui';

import { COPY } from '../constants';

export const MetricTile = (props: MetricTileProps) => (
  <BaseMetricTile
    labelVariant={METRIC_TILE_LABEL_VARIANT.OVERLINE}
    valueVariant={METRIC_TILE_VALUE_VARIANT.FIGURE}
    bordered
    {...props}
  />
);

type Problem = { detail: string; title?: string };

export const problemOf = (metric: HealthMetric | undefined): Problem | null => {
  if (metric?.current.state === METRIC_STATE.TIMED_OUT) return { detail: COPY.kpi.timedOut };
  if (metric?.current.state === METRIC_STATE.ERROR) {
    return { detail: COPY.kpi.failedMetric, title: metric.current.error || undefined };
  }
  return null;
};

export const PendingTile = ({ label }: { label: string }) => (
  <MetricTile
    label={label}
    value=""
    adornment={<Skeleton.Input active size="large" />}
    detail={<Skeleton.Input active size="small" />}
  />
);

type UnavailableProps = { label: string; detail: ReactNode; title?: string };

export const UnavailableTile = ({ label, detail, title }: UnavailableProps) => (
  <MetricTile
    label={label}
    value={COPY.emptyValue}
    detail={
      title ? (
        <Tooltip title={title}>
          <span>{detail}</span>
        </Tooltip>
      ) : (
        detail
      )
    }
  />
);
