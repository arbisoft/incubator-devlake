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

import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useTheme } from 'styled-components';

import { LIVENESS } from '@/api/insights';
import { ROUTE_TABS_VARIANT, RouteTabs, useRefreshVersion } from '@/ui';
import { useRouteTab } from '@/ui/hooks';

import { ContextBanners } from './components/context-banners';
import { OverviewHeader } from './components/overview-header';
import { VerdictChip } from './components/verdict-chip';
import { AXIS_STATUS, OVERLAY_OFF, PARAM } from './constants';
import { DeliveryPanel } from './delivery-panel';
import { DrawerHost } from './drawers/drawer-host';
import { HealthPanel } from './health-panel';
import { useActionSummary } from './hooks/use-action-summary';
import { useAxisHealth } from './hooks/use-axis-health';
import { useCanEditScoring } from './hooks/use-can-edit-scoring';
import { useChartEnd } from './hooks/use-chart-end';
import { useChartsEnabled } from './hooks/use-charts-enabled';
import { useDataTrust } from './hooks/use-data-trust';
import { useDoraControls } from './hooks/use-dora-controls';
import { useFinishedRuns } from './hooks/use-finished-runs';
import { useHealthSettings } from './hooks/use-health-settings';
import { useLandingCharts } from './hooks/use-landing-charts';
import { useMediaQuery } from './hooks/use-media-query';
import { useOverviewDrawers } from './hooks/use-overview-drawers';
import { useSetParam } from './hooks/use-set-param';
import { ScoringEditContext } from './scoring/scoring-context';
import { Page } from './styled';
import { OVERVIEW_TABS } from './tab-constants';
import { OVERVIEW_TAB } from './tab-copy';
import { TRUST_TAB } from './trust-constants';
import { parseAsOf } from './utils/as-of';
import { summarizeStates } from './utils/summary';
import { trustRefreshingSince } from './utils/trust';
import { deriveVerdict } from './utils/verdict';

type ProjectOverviewProps = { projects: string[]; project: string; onProjectChange: (project: string) => void };

export const ProjectOverview = ({ projects, project, onProjectChange }: ProjectOverviewProps) => {
  const { layout } = useTheme();
  const [params] = useSearchParams();
  const asOf = parseAsOf(params.get(PARAM.AS_OF));
  const overlay = params.get(PARAM.OVERLAY) !== OVERLAY_OFF;
  const stacked = !useMediaQuery(`(min-width: ${layout.breakpointDesktop}px)`);
  const { version, refresh } = useRefreshVersion();
  const tab = useRouteTab(OVERVIEW_TABS);
  const drawers = useOverviewDrawers(project);
  const { drawer, openAxis, openPeriod, openDora, openQueue, openTrust } = drawers;

  const runs = useFinishedRuns(project);
  const queue = useActionSummary(project, version + runs.count);
  const [rescore, setRescore] = useState(0);
  const { states, retryAxes } = useAxisHealth(project, asOf, version + rescore);
  const trust = useDataTrust(project, version);
  const settings = useHealthSettings(drawers.settingsRequested, version);
  const canEdit = useCanEditScoring();
  const reloadHealthSettings = settings.reload;
  const scoring = useMemo(
    () => ({
      canEdit,
      settings: settings.data,
      failed: settings.failed,
      onRetry: reloadHealthSettings,
      onChanged: () => {
        reloadHealthSettings();
        setRescore((count) => count + 1);
      },
    }),
    [canEdit, settings.data, settings.failed, reloadHealthSettings],
  );
  const controls = useDoraControls();
  const end = useChartEnd(states, asOf);

  const setParam = useSetParam();
  const { axes, settled, failed, liveness, refreshingSince, oldest } = summarizeStates(states);
  runs.track(settled, refreshingSince !== undefined);
  const chartsEnabled = useChartsEnabled(project, tab === OVERVIEW_TAB.DELIVERY);
  const charts = useLandingCharts({
    project,
    end,
    asOf,
    cadence: controls.cadence,
    settled,
    enabled: chartsEnabled,
    reload: version,
  });
  const available = useMemo(
    () => ({ dora: charts.doraLoaded, tokens: charts.tokensLoaded, tokensFailed: charts.tokensError !== undefined }),
    [charts.doraLoaded, charts.tokensLoaded, charts.tokensError],
  );
  const dormant = liveness === LIVENESS.DORMANT;
  const verdict = settled && liveness ? deriveVerdict(axes, liveness, failed) : undefined;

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
        verdict={
          <VerdictChip verdict={verdict} settled={settled} onOpenAxis={openAxis} onOpenTrust={() => openTrust()} />
        }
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
      <RouteTabs items={OVERVIEW_TABS} variant={ROUTE_TABS_VARIANT.TABS} keepSearch />
      {tab === OVERVIEW_TAB.DELIVERY ? (
        <DeliveryPanel
          states={states}
          charts={charts}
          controls={controls}
          dormant={dormant}
          stacked={stacked}
          onOpenPeriod={openPeriod}
        />
      ) : (
        <HealthPanel
          states={states}
          queue={queue}
          overlay={overlay}
          onOverlayChange={(on) => setParam(PARAM.OVERLAY, on ? undefined : OVERLAY_OFF)}
          dormant={dormant}
          stacked={stacked}
          onOpenAxis={openAxis}
          onOpenDora={openDora}
          onOpenQueue={() => openQueue()}
          onOpenSuppressed={() => openTrust(TRUST_TAB.SUPPRESSED)}
        />
      )}
      <ScoringEditContext.Provider value={scoring}>
        <DrawerHost
          drawer={drawer}
          project={project}
          asOf={asOf}
          end={end}
          reload={version + rescore}
          states={states}
          settings={settings.byKey}
          points={charts.points}
          available={available}
          summary={queue}
          trust={trust.state}
          onRetryTrust={trust.retry}
          onClose={drawers.close}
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
