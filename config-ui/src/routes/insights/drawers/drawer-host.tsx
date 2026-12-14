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
import { useTheme } from 'styled-components';

import type { Axis, HealthMetricSetting } from '@/api/insights';
import { DetailDrawer } from '@/ui';

import { COPY, DRAWER_KIND } from '../constants';
import type { AxisStates, AxisTab, DrawerState } from '../types';
import { AXIS_ORDER, axisLabel } from '../utils/axes';

import { AxisDrawer } from './axis/axis-drawer';
import { Caption, Eyebrow, FooterBar } from './styled';

type DrawerHostProps = {
  drawer: DrawerState | null;
  project: string;
  asOf: string | undefined;
  states: AxisStates;
  settings: Map<string, HealthMetricSetting>;
  onClose: () => void;
  onOpenAxis: (axis: Axis, tab?: AxisTab) => void;
  onRetryAxis: (axis: Axis) => void;
  onOpenQueue?: () => void;
  onShowAll?: (axis: Axis) => void;
};

export const DrawerHost = ({
  drawer,
  project,
  asOf,
  states,
  settings,
  onClose,
  onOpenAxis,
  onRetryAxis,
  onOpenQueue,
  onShowAll,
}: DrawerHostProps) => {
  const { layout } = useTheme();
  const axis = drawer?.axis;
  const switcher = (
    <Select
      aria-label={COPY.drawer.switchAxis}
      value={axis}
      options={AXIS_ORDER.map((key) => ({ value: key, label: axisLabel(key, states[key]) }))}
      onChange={(next: Axis) => onOpenAxis(next)}
    />
  );
  return (
    <DetailDrawer
      open={drawer !== null}
      title={axis ? axisLabel(axis, states[axis]) : ''}
      status={<Eyebrow>{COPY.drawer.eyebrow(project)}</Eyebrow>}
      size={layout.insightsDrawerWidth}
      extra={switcher}
      onClose={onClose}
      footer={
        axis && (
          <FooterBar>
            <Caption>{COPY.drawer.footer.source(axis)}</Caption>
            {onOpenQueue && <Button onClick={onOpenQueue}>{COPY.drawer.footer.openQueue}</Button>}
          </FooterBar>
        )
      }
    >
      {drawer?.kind === DRAWER_KIND.AXIS && (
        <AxisDrawer
          key={drawer.axis}
          project={project}
          axis={drawer.axis}
          state={states[drawer.axis]}
          asOf={asOf}
          initialTab={drawer.tab}
          settings={settings}
          onRetryAxis={onRetryAxis}
          onShowAll={onShowAll}
        />
      )}
    </DetailDrawer>
  );
};
