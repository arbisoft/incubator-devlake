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

import { useCallback, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useTheme } from 'styled-components';

import { LIVENESS, type Axis } from '@/api/insights';
import { useRefreshVersion } from '@/ui';

import { ContextBanners } from './components/context-banners';
import { DoraCard } from './components/dora-card';
import { KpiStrip } from './components/kpi-strip';
import { OverviewHeader } from './components/overview-header';
import { RadarCard } from './components/radar-card';
import { VerdictSection } from './components/verdict-section';
import { AXIS_STATUS, DRAWER_KIND, OVERLAY_OFF, PARAM } from './constants';
import { DrawerHost } from './drawers/drawer-host';
import { useActionSummary } from './hooks/use-action-summary';
import { useAxisHealth } from './hooks/use-axis-health';
import { useCanEditScoring } from './hooks/use-can-edit-scoring';
import { useChartEnd } from './hooks/use-chart-end';
import { useDataTrust } from './hooks/use-data-trust';
import { useDoraControls } from './hooks/use-dora-controls';
import { useHealthSettings } from './hooks/use-health-settings';
import { useLandingCharts } from './hooks/use-landing-charts';
import { useMediaQuery } from './hooks/use-media-query';
import { ScoringEditContext } from './scoring/scoring-context';
import { CardRow, Page } from './styled';
import { TRUST_TAB } from './trust-constants';
import type { AxisTab, DrawerState, QueueAxis, TrustTab } from './types';
import { summarizeStates } from './utils/summary';
import { trustRefreshingSince } from './utils/trust';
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
  const trust = useDataTrust(project, version);
  const settings = useHealthSettings(settingsRequested);
  const canEdit = useCanEditScoring();
  const reloadHealthSettings = settings.reload;
  const scoring = useMemo(
    () => ({
      canEdit,
      settings: settings.data,
      onChanged: () => {
        reloadHealthSettings();
        refresh();
      },
    }),
    [canEdit, settings.data, reloadHealthSettings, refresh],
  );
  const controls = useDoraControls();
  const end = useChartEnd(states, asOf);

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

  const drawer = open?.project === project ? open.drawer : null;
  const { axes, settled, failed, liveness, refreshingSince, oldest } = summarizeStates(states);
  const charts = useLandingCharts({ project, end, cadence: controls.cadence, settled, reload: version });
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
        trust={trust.state}
        onOpenTrust={() => openTrust()}
      />
      <ContextBanners
        asOf={asOf}
        onClearAsOf={() => setParam(PARAM.AS_OF, undefined)}
        refreshingSince={
          refreshingSince ??
          trustRefreshingSince(trust.state.status === AXIS_STATUS.READY ? trust.state.data : undefined)
        }
        failedAxes={failed.length}
        onRetry={() => retryAxes(failed)}
      />
      <VerdictSection verdict={verdict} settled={settled} onOpenAxis={openAxis} onOpenTrust={() => openTrust()} />
      <KpiStrip
        states={states}
        queue={queue}
        onOpenAxis={openAxis}
        onOpenDora={openDora}
        onOpenQueue={() => openQueue()}
        onOpenSuppressed={() => openTrust(TRUST_TAB.SUPPRESSED)}
      />
      <CardRow $stacked={stacked}>
        <RadarCard
          states={states}
          overlay={overlay}
          onOverlayChange={(on) => setParam(PARAM.OVERLAY, on ? undefined : OVERLAY_OFF)}
          dormant={liveness === LIVENESS.DORMANT}
          stacked={stacked}
          onOpenAxis={openAxis}
        />
        <DoraCard
          states={states}
          charts={charts}
          controls={controls}
          settled={settled}
          dormant={liveness === LIVENESS.DORMANT}
          stacked={stacked}
          onOpenPeriod={openPeriod}
        />
      </CardRow>
      <ScoringEditContext.Provider value={scoring}>
        <DrawerHost
          drawer={drawer}
          project={project}
          asOf={asOf}
          end={end}
          states={states}
          settings={settings.byKey}
          points={charts.points}
          summary={queue}
          trust={trust.state}
          onRetryTrust={trust.retry}
          onClose={() => setOpen(null)}
          onOpenAxis={openAxis}
          onOpenPeriod={openPeriod}
          onOpenDora={openDora}
          onOpenQueue={openQueue}
          onRetryAxis={(axis) => retryAxes([axis])}
        />
      </ScoringEditContext.Provider>
    </Page>
  );
};
