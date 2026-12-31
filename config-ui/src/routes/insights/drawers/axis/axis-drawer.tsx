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

import { Button, Skeleton, Tabs } from 'antd';
import { useState } from 'react';

import type { Axis, HealthMetricSetting } from '@/api/insights';
import { EMPTY_STATE_SIZE, EmptyState } from '@/ui';

import { AXIS_STATUS, AXIS_TAB, COPY } from '../../constants';
import type { AxisState, AxisTab } from '../../types';
import { Stack } from '../styled';

import { AxisSummary } from './axis-summary';
import { FormulaTab } from './formula-tab';
import { MetricsTab } from './metrics-tab';
import { QueueTab } from './queue-tab';
import { TrendTab } from './trend-tab';

type AxisDrawerProps = {
  project: string;
  axis: Axis;
  state: AxisState;
  asOf: string | undefined;
  reload?: number;
  initialTab?: AxisTab;
  settings: Map<string, HealthMetricSetting>;
  onRetryAxis: (axis: Axis) => void;
  onShowAll?: (axis: Axis) => void;
};

const TAB_ORDER = Object.values(AXIS_TAB);

export const AxisDrawer = ({
  project,
  axis,
  state,
  asOf,
  reload,
  initialTab = AXIS_TAB.METRICS,
  settings,
  onRetryAxis,
  onShowAll,
}: AxisDrawerProps) => {
  const [tab, setTab] = useState<AxisTab>(initialTab);
  if (state.status === AXIS_STATUS.PENDING) return <Skeleton active />;
  if (state.status === AXIS_STATUS.FAILED) {
    return (
      <EmptyState
        size={EMPTY_STATE_SIZE.SECTION}
        title={COPY.drawer.axisFailed.title}
        action={<Button onClick={() => onRetryAxis(axis)}>{COPY.drawer.axisFailed.retry}</Button>}
      />
    );
  }
  const data = state.axis;
  const children: Record<AxisTab, React.ReactNode> = {
    [AXIS_TAB.METRICS]: (
      <MetricsTab
        axis={data}
        settings={settings}
        ai={{ project, end: state.response.window.end, liveness: state.response.liveness }}
      />
    ),
    [AXIS_TAB.TREND]: <TrendTab project={project} axis={data} asOf={asOf} reload={reload} />,
    [AXIS_TAB.QUEUE]: <QueueTab project={project} axis={axis} label={data.label} onShowAll={onShowAll} />,
    [AXIS_TAB.FORMULA]: <FormulaTab axis={data} />,
  };
  return (
    <Stack>
      <AxisSummary axis={data} onRetry={() => onRetryAxis(axis)} />
      <Tabs
        activeKey={tab}
        onChange={(key) => setTab(key as AxisTab)}
        items={TAB_ORDER.map((key) => ({ key, label: COPY.drawer.tabs[key], children: children[key] }))}
      />
    </Stack>
  );
};
