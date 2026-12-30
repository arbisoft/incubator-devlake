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

import { useTheme } from 'styled-components';

import { AXIS, type Axis, type HealthMetricSetting } from '@/api/insights';
import { DetailDrawer } from '@/ui';

import { DRAWER_KIND } from '../constants';
import type { ActionSummary } from '../hooks/use-action-summary';
import type { AxisStates, AxisTab, ChartAvailability, DrawerFrame, DrawerState, QueueAxis, TrustState } from '../types';
import type { PeriodPoint } from '../utils/dora-series';
import { toQueueAxis } from '../utils/queue';

import { axisFrame } from './axis/axis-frame';
import { doraFrame } from './dora/dora-frame';
import { periodFrame } from './period/period-frame';
import { queueFrame } from './queue/queue-frame';
import { Eyebrow } from './styled';
import { trustFrame } from './trust/trust-frame';

type DrawerHostProps = {
  drawer: DrawerState | null;
  project: string;
  asOf: string | undefined;
  end: string;
  reload: number;
  states: AxisStates;
  settings: Map<string, HealthMetricSetting>;
  points: PeriodPoint[];
  available: ChartAvailability;
  summary: ActionSummary;
  trust: TrustState;
  onRetryTrust: () => void;
  onClose: () => void;
  onOpenAxis: (axis: Axis, tab?: AxisTab) => void;
  onOpenPeriod: (period: string) => void;
  onOpenDora: () => void;
  onRetryAxis: (axis: Axis) => void;
  onOpenQueue: (axis?: QueueAxis) => void;
};

const frameOf = (props: DrawerHostProps): DrawerFrame | null => {
  const { drawer, project, asOf, end, states, settings, points } = props;
  if (!drawer) return null;
  switch (drawer.kind) {
    case DRAWER_KIND.PERIOD:
      return periodFrame({
        project,
        points,
        available: props.available,
        period: drawer.period,
        onOpenPeriod: props.onOpenPeriod,
        onOpenDora: props.onOpenDora,
      });
    case DRAWER_KIND.DORA:
      return doraFrame({
        project,
        end,
        states,
        onOpenThroughput: () => props.onOpenAxis(AXIS.THROUGHPUT),
      });
    case DRAWER_KIND.QUEUE:
      return queueFrame({ project, axis: drawer.axis, summary: props.summary });
    case DRAWER_KIND.TRUST:
      return trustFrame({ project, trust: props.trust, states, tab: drawer.tab, onRetry: props.onRetryTrust });
    default:
      return axisFrame({
        project,
        axis: drawer.axis,
        tab: drawer.tab,
        asOf,
        reload: props.reload,
        states,
        settings,
        onOpenAxis: props.onOpenAxis,
        onRetryAxis: props.onRetryAxis,
        onOpenQueue: () => props.onOpenQueue(),
        onShowAll: (axis) => props.onOpenQueue(toQueueAxis(axis)),
      });
  }
};

export const DrawerHost = (props: DrawerHostProps) => {
  const { layout } = useTheme();
  const frame = frameOf(props);
  return (
    <DetailDrawer
      open={frame !== null}
      title={frame?.title ?? ''}
      status={frame && <Eyebrow>{frame.eyebrow}</Eyebrow>}
      size={layout.insightsDrawerWidth}
      extra={frame?.extra}
      onClose={props.onClose}
      footer={frame?.footer}
    >
      {frame?.body}
    </DetailDrawer>
  );
};
