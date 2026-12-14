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

import { Button, Select } from 'antd';

import type { Axis, HealthMetricSetting } from '@/api/insights';

import { COPY } from '../../constants';
import type { AxisStates, AxisTab, DrawerFrame } from '../../types';
import { AXIS_ORDER, axisLabel } from '../../utils/axes';
import { Caption, FooterBar } from '../styled';

import { AxisDrawer } from './axis-drawer';

type AxisFrameInput = {
  project: string;
  axis: Axis;
  tab?: AxisTab;
  asOf: string | undefined;
  states: AxisStates;
  settings: Map<string, HealthMetricSetting>;
  onOpenAxis: (axis: Axis, tab?: AxisTab) => void;
  onRetryAxis: (axis: Axis) => void;
  onOpenQueue?: () => void;
  onShowAll?: (axis: Axis) => void;
};

export const axisFrame = ({
  project,
  axis,
  tab,
  asOf,
  states,
  settings,
  onOpenAxis,
  onRetryAxis,
  onOpenQueue,
  onShowAll,
}: AxisFrameInput): DrawerFrame => ({
  title: axisLabel(axis, states[axis]),
  eyebrow: COPY.drawer.eyebrow(project),
  extra: (
    <Select
      aria-label={COPY.drawer.switchAxis}
      value={axis}
      options={AXIS_ORDER.map((key) => ({ value: key, label: axisLabel(key, states[key]) }))}
      onChange={(next: Axis) => onOpenAxis(next)}
    />
  ),
  footer: (
    <FooterBar>
      <Caption>{COPY.drawer.footer.source(axis)}</Caption>
      {onOpenQueue && <Button onClick={onOpenQueue}>{COPY.drawer.footer.openQueue}</Button>}
    </FooterBar>
  ),
  body: (
    <AxisDrawer
      key={axis}
      project={project}
      axis={axis}
      state={states[axis]}
      asOf={asOf}
      initialTab={tab}
      settings={settings}
      onRetryAxis={onRetryAxis}
      onShowAll={onShowAll}
    />
  ),
});
