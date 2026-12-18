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

import { useCallback, useState } from 'react';

import type { Axis } from '@/api/insights';

import { DRAWER_KIND } from '../constants';
import type { AxisTab, DrawerState, QueueAxis, TrustTab } from '../types';

type OpenDrawer = { project: string; drawer: DrawerState } | null;

// Drawers belong to the project they were opened for; settings load on first need.
export const useOverviewDrawers = (project: string) => {
  const [open, setOpen] = useState<OpenDrawer>(null);
  const [settingsRequested, setSettingsRequested] = useState(false);

  const openAxis = useCallback(
    (axis: Axis, tab?: AxisTab) => {
      setSettingsRequested(true);
      setOpen({ project, drawer: { kind: DRAWER_KIND.AXIS, axis, tab } });
    },
    [project],
  );
  const openPeriod = useCallback(
    (period: string) => setOpen({ project, drawer: { kind: DRAWER_KIND.PERIOD, period } }),
    [project],
  );
  const openDora = useCallback(() => setOpen({ project, drawer: { kind: DRAWER_KIND.DORA } }), [project]);
  const openQueue = useCallback(
    (axis?: QueueAxis) => setOpen({ project, drawer: { kind: DRAWER_KIND.QUEUE, axis } }),
    [project],
  );
  const openTrust = useCallback(
    (tab?: TrustTab) => {
      setSettingsRequested(true);
      setOpen({ project, drawer: { kind: DRAWER_KIND.TRUST, tab } });
    },
    [project],
  );
  const close = useCallback(() => setOpen(null), []);

  return {
    drawer: open?.project === project ? open.drawer : null,
    settingsRequested,
    openAxis,
    openPeriod,
    openDora,
    openQueue,
    openTrust,
    close,
  };
};
