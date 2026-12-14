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
import { useSearchParams } from 'react-router-dom';
import { useTheme } from 'styled-components';

import { LIVENESS, type Axis } from '@/api/insights';
import { useRefreshVersion } from '@/ui';

import { ContextBanners } from './components/context-banners';
import { DoraPlaceholder } from './components/dora-placeholder';
import { KpiStrip } from './components/kpi-strip';
import { OverviewHeader } from './components/overview-header';
import { RadarCard } from './components/radar-card';
import { VerdictSection } from './components/verdict-section';
import { DRAWER_KIND, OVERLAY_OFF, PARAM } from './constants';
import { DrawerHost } from './drawers/drawer-host';
import { useActionSummary } from './hooks/use-action-summary';
import { useAxisHealth } from './hooks/use-axis-health';
import { useHealthSettings } from './hooks/use-health-settings';
import { useMediaQuery } from './hooks/use-media-query';
import { CardRow, Page } from './styled';
import type { AxisTab, DrawerState } from './types';
import { summarizeStates } from './utils/summary';
import { deriveVerdict } from './utils/verdict';

type OpenDrawer = { project: string; drawer: DrawerState } | null;

type ProjectOverviewProps = { projects: string[]; project: string; onProjectChange: (project: string) => void };

export const ProjectOverview = ({ projects, project, onProjectChange }: ProjectOverviewProps) => {
  const { layout } = useTheme();
  const [params, setParams] = useSearchParams();
  const asOf = params.get(PARAM.AS_OF) ?? undefined;
  const overlay = params.get(PARAM.OVERLAY) !== OVERLAY_OFF;
  const stacked = !useMediaQuery(`(min-width: ${layout.breakpointDesktop}px)`);
  const { version, refresh } = useRefreshVersion();
  const [open, setOpen] = useState<OpenDrawer>(null);
  const [settingsRequested, setSettingsRequested] = useState(false);

  const queue = useActionSummary(project, version);
  const { states, retryAxes } = useAxisHealth(project, asOf, version);
  const settings = useHealthSettings(settingsRequested);

  const setParam = useCallback(
    (name: string, value: string | undefined) =>
      setParams(
        (current) => {
          const next = new URLSearchParams(current);
          if (value === undefined) next.delete(name);
          else next.set(name, value);
          return next;
        },
        { replace: true },
      ),
    [setParams],
  );
  const openAxis = useCallback(
    (axis: Axis, tab?: AxisTab) => {
      setSettingsRequested(true);
      setOpen({ project, drawer: { kind: DRAWER_KIND.AXIS, axis, tab } });
    },
    [project],
  );

  const drawer = open?.project === project ? open.drawer : null;
  const { axes, settled, failed, liveness, refreshingSince, oldest } = summarizeStates(states);
  const verdict = settled && liveness ? deriveVerdict(axes, liveness) : undefined;

  return (
    <Page>
      <OverviewHeader
        projects={projects}
        project={project}
        onProjectChange={onProjectChange}
        asOf={asOf}
        onAsOfChange={(next) => setParam(PARAM.AS_OF, next)}
        stamp={oldest}
        onReload={refresh}
      />
      <ContextBanners
        asOf={asOf}
        onClearAsOf={() => setParam(PARAM.AS_OF, undefined)}
        refreshingSince={refreshingSince}
        failedAxes={failed.length}
        onRetry={() => retryAxes(failed)}
      />
      <VerdictSection verdict={verdict} settled={settled} onOpenAxis={openAxis} />
      <KpiStrip states={states} queue={queue} onOpenAxis={openAxis} />
      <CardRow $stacked={stacked}>
        <RadarCard
          states={states}
          overlay={overlay}
          onOverlayChange={(on) => setParam(PARAM.OVERLAY, on ? undefined : OVERLAY_OFF)}
          dormant={liveness === LIVENESS.DORMANT}
          stacked={stacked}
          onOpenAxis={openAxis}
        />
        <DoraPlaceholder />
      </CardRow>
      <DrawerHost
        drawer={drawer}
        project={project}
        asOf={asOf}
        states={states}
        settings={settings.byKey}
        onClose={() => setOpen(null)}
        onOpenAxis={openAxis}
        onRetryAxis={(axis) => retryAxes([axis])}
      />
    </Page>
  );
};
