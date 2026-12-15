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

import { CONTROL_HEIGHT, SPACE } from './scales';

type MeterSegmentTokens = { width: number; height: number; gap: number };
export type LayoutTokens = {
  sidebarWidth: number;
  sidebarRailWidth: number;
  drawerWidth: number;
  contentGutter: number;
  pageFooterHeight: number;
  breakpointTablet: number;
  breakpointDesktop: number;
  focusRingWidth: number;
  keyValueLabelWidth: number;
  emptyStateTextWidth: number;
  tableLoadingHeight: number;
  standalonePanelWidth: number;
  authAsideWidth: number;
  authFormWidth: number;
  authActionHeight: number;
  authWordmarkWidth: number;
  authProviderLogoSize: number;
  authGlowSize: number;
  authGlowBlur: number;
  authGlowOpacity: number;
  authGlowInsetX: number;
  authGlowInsetBottom: number;
  searchMaxWidth: number;
  searchMinWidth: number;
  connectionLabelMaxWidth: number;
  sortSelectWidth: number;
  datePickerWidth: number;
  otelReplayRangeWidth: number;
  otelReplayColumnWidth: Record<'requested' | 'days' | 'status' | 'batches' | 'error' | 'actions', number>;
  statusDotSize: number;
  chipMaxWidth: number;
  stageDotSize: number;
  sidebarHeaderHeight: number;
  sidebarControlSize: number;
  railItemWidth: number;
  navIconSize: number;
  railIconSize: number;
  avatarSize: number;
  brandMarkHeight: number;
  poweredByMarkSize: number;
  metricTileMinWidth: number;
  metricTileHintReserve: number;
  insightsDrawerWidth: number;
  insightsTileMinWidth: number;
  insightsProjectPickerWidth: number;
  insightsToolbarSelectWidth: number;
  insightsScoringPopoverWidth: number;
  insightsScoringInputWidth: number;
  insightsChartHeight: Record<'radar' | 'radarCompact' | 'dora' | 'trend' | 'aiVs' | 'histogram', number>;
  insightsCardMinHeight: number;
  insightsRadarCompactBreakpoint: number;
  insightsRadarSideWidth: number;
  verdictBannerMinHeight: number;
  confirmModalWidth: number;
  pipelineTaskIdWidth: number;
  pipelineTaskDurationWidth: number;
  pipelineProgressWidth: number;
  catalogCardMinWidth: number;
  connectionCardMinWidth: number;
  otelTeamColumnWidth: number;
  otelProjectsColumnWidth: number;
  otelOrganizationColumnWidth: number;
  otelEndpointColumnWidth: number;
  otelStatusColumnWidth: number;
  otelCredentialsColumnWidth: number;
  otelUpdatedColumnWidth: number;
  otelActionsColumnWidth: number;
  accessIconActionsColumnWidth: number;
  grafanaUserColumnWidth: number;
  grafanaRoleColumnWidth: number;
  grafanaProjectsColumnWidth: number;
  grafanaStatusColumnWidth: number;
  meterSegment: { sm: MeterSegmentTokens; md: MeterSegmentTokens };
  readinessPopoverWidth: number;
  popoverListMaxHeight: number;
  listPopoverWidth: number;
  signalIconSize: { sm: number; md: number };
  segmentInset: number;
  segmentPaddingBlock: number;
  segmentPaddingInline: number;
  modalWidth: { sm: number; md: number; lg: number };
  modalViewportMargin: number;
  modalTitleIconSize: number;
  scopePaneHeight: number;
  scopePaneHeightCompact: number;
  scopeRowHeight: number;
  scopeCheckboxSize: number;
  fieldMaxWidth: number;
  wizardWidth: number;
  wizardContentWidth: number;
  wizardPanelHeight: number;
  wizardFormWidth: number;
  wizardStepMarkSize: number;
  wizardConnectorWidth: number;
  wizardSectionGap: number;
  wizardResultSize: number;
  wizardLogNameWidth: number;
  wizardLogStatusWidth: number;
  wizardActionWidth: number;
};

const ICON_ACTIONS_MAX = 4;
const ACTIONS_CELL_PADDING = SPACE.md * 2;

export const LAYOUT: LayoutTokens = {
  sidebarWidth: 240,
  sidebarRailWidth: 72,
  drawerWidth: 600,
  contentGutter: SPACE.xl,
  pageFooterHeight: 58,
  breakpointTablet: 1024,
  breakpointDesktop: 1280,
  focusRingWidth: 2,
  keyValueLabelWidth: 112,
  emptyStateTextWidth: 452,
  tableLoadingHeight: 200,
  standalonePanelWidth: 600,
  authAsideWidth: 620,
  authFormWidth: 360,
  authActionHeight: 44,
  authWordmarkWidth: 108,
  authProviderLogoSize: 18,
  authGlowSize: 560,
  authGlowBlur: 90,
  authGlowOpacity: 0.45,
  authGlowInsetX: -180,
  authGlowInsetBottom: -130,
  searchMaxWidth: 400,
  searchMinWidth: 140,
  connectionLabelMaxWidth: 240,
  sortSelectWidth: 168,
  datePickerWidth: 224,
  otelReplayRangeWidth: 280,
  otelReplayColumnWidth: { requested: 180, days: 210, status: 190, batches: 160, error: 200, actions: 110 },
  statusDotSize: 6,
  chipMaxWidth: 120,
  stageDotSize: 10,
  sidebarHeaderHeight: 70,
  sidebarControlSize: 28,
  railItemWidth: 48,
  navIconSize: 14,
  railIconSize: 18,
  avatarSize: 32,
  brandMarkHeight: 28,
  poweredByMarkSize: 20,
  metricTileMinWidth: 160,
  metricTileHintReserve: 76,
  insightsDrawerWidth: 800,
  insightsTileMinWidth: 200,
  insightsProjectPickerWidth: 280,
  insightsToolbarSelectWidth: 208,
  insightsScoringPopoverWidth: 280,
  insightsScoringInputWidth: 120,
  insightsChartHeight: { radar: 470, radarCompact: 420, dora: 440, trend: 260, aiVs: 230, histogram: 112 },
  insightsCardMinHeight: 460,
  insightsRadarCompactBreakpoint: 560,
  insightsRadarSideWidth: 200,
  verdictBannerMinHeight: 44,
  confirmModalWidth: 416,
  pipelineTaskIdWidth: 84,
  pipelineTaskDurationWidth: 64,
  pipelineProgressWidth: 250,
  catalogCardMinWidth: 272,
  connectionCardMinWidth: 256,
  otelTeamColumnWidth: 120,
  otelProjectsColumnWidth: 120,
  otelOrganizationColumnWidth: 120,
  otelEndpointColumnWidth: 140,
  otelStatusColumnWidth: 110,
  otelCredentialsColumnWidth: 110,
  otelUpdatedColumnWidth: 90,
  otelActionsColumnWidth: 290,
  accessIconActionsColumnWidth:
    ICON_ACTIONS_MAX * CONTROL_HEIGHT.md + (ICON_ACTIONS_MAX - 1) * SPACE.xs + ACTIONS_CELL_PADDING,
  grafanaUserColumnWidth: 176,
  grafanaRoleColumnWidth: 130,
  grafanaProjectsColumnWidth: 320,
  grafanaStatusColumnWidth: 110,
  meterSegment: { sm: { width: 13, height: 6, gap: 3 }, md: { width: 22, height: 8, gap: 4 } },
  readinessPopoverWidth: 380,
  popoverListMaxHeight: 456,
  listPopoverWidth: 370,
  signalIconSize: { sm: 16, md: 20 },
  segmentInset: 2,
  segmentPaddingBlock: 3,
  segmentPaddingInline: 11,
  modalWidth: { sm: 520, md: 600, lg: 800 },
  modalViewportMargin: 40,
  modalTitleIconSize: 26,
  scopePaneHeight: 300,
  scopePaneHeightCompact: 200,
  scopeRowHeight: 40,
  scopeCheckboxSize: 16,
  fieldMaxWidth: 600,
  wizardWidth: 1200,
  wizardContentWidth: 860,
  wizardPanelHeight: 450,
  wizardFormWidth: 540,
  wizardStepMarkSize: 32,
  wizardConnectorWidth: 100,
  wizardSectionGap: 144,
  wizardResultSize: 120,
  wizardLogNameWidth: 220,
  wizardLogStatusWidth: 150,
  wizardActionWidth: 280,
};
