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

import type { Axis } from '@/api/insights';

import { KpiStrip } from './components/kpi-strip';
import { RadarCard } from './components/radar-card';
import type { ActionSummary } from './hooks/use-action-summary';
import { CardSlot, Panel } from './styled';
import type { AxisStates } from './types';

type HealthPanelProps = {
  states: AxisStates;
  queue: ActionSummary;
  overlay: boolean;
  onOverlayChange: (on: boolean) => void;
  dormant: boolean;
  stacked: boolean;
  onOpenAxis: (axis: Axis) => void;
  onOpenDora: () => void;
  onOpenQueue: () => void;
  onOpenSuppressed: () => void;
};

export const HealthPanel = ({
  states,
  queue,
  overlay,
  onOverlayChange,
  dormant,
  stacked,
  onOpenAxis,
  onOpenDora,
  onOpenQueue,
  onOpenSuppressed,
}: HealthPanelProps) => (
  <Panel>
    <KpiStrip
      states={states}
      queue={queue}
      onOpenAxis={onOpenAxis}
      onOpenDora={onOpenDora}
      onOpenQueue={onOpenQueue}
      onOpenSuppressed={onOpenSuppressed}
    />
    <CardSlot $stacked={stacked}>
      <RadarCard
        states={states}
        overlay={overlay}
        onOverlayChange={onOverlayChange}
        dormant={dormant}
        stacked={stacked}
        onOpenAxis={onOpenAxis}
      />
    </CardSlot>
  </Panel>
);
