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
import { APIRequestContext, Request } from '@playwright/test';

import { loginAsAdmin } from '../auth-helpers';
import { test, expect } from '../fixtures';
import { adminApi, createProject, deleteProject } from '../support/api';
import {
  firstProjectByName,
  getActionQueue,
  getDataTrust,
  getMetricSetting,
  getInsightsHealth,
  getInsightsTrend,
  getProjectInsightsSettings,
  listInsightsProjects,
  putProjectInsightsSettings,
  resetHealthSetting,
} from '../support/api-insights';
import { AXIS_META, INSIGHTS_COPY as COPY, LAST_PROJECT_KEY, PROJECT_TAB } from '../support/app-copy';
import { fetchAuthMethods } from '../support/auth-state';
import { resetLocalAuthState } from '../support/db';
import { countInsightsLeftovers, deleteInsightsSeed, seedInsightsProject } from '../support/db-insights';
import { isHealthRequest, isQueueRequest, queryOf, signInNewMember } from '../support/insights-flows';
import { InsightsOverviewPage, TREND_LOADED_TIMEOUT_MS } from '../support/pages/insights-overview';
import { ProjectInsightsCard } from '../support/pages/project-insights-card';
import { ProjectPage } from '../support/pages/projects';

// A cold dev server compiles the overview modules on first load, and a cold backend can take a minute to score.
const OVERVIEW_TEST_TIMEOUT_MS = 240_000;
const AS_OF_DAYS_BACK = 14;
const DAY_MS = 24 * 60 * 60 * 1000;
const SCORED_AXIS = 'stability';
const SCORED_METRIC = 'change_failure_rate';
const WEIGHT_STEP = 0.25;
const WEIGHT_MAX = 5;

const isoDaysAgo = (days: number): string => new Date(Date.now() - days * DAY_MS).toISOString().slice(0, 10);

test.describe('AI-SDLC overview', () => {
  test.describe.configure({ timeout: OVERVIEW_TEST_TIMEOUT_MS });
  let api: APIRequestContext;
  const token = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
  let project = '';
  let otherProject = '';

  test.beforeAll(async ({ playwright }) => {
    api = await adminApi(playwright);
    ({ project } = await seedInsightsProject(api, token));
    otherProject = `${project}-b`;
    await createProject(api, otherProject);
  });

  test.afterAll(async () => {
    try {
      await resetHealthSetting(api, 'metric_weight', SCORED_METRIC).catch(() => undefined);
      deleteInsightsSeed(token);
      resetLocalAuthState();
      await deleteProject(api, otherProject);
      await deleteProject(api, project);
      expect(countInsightsLeftovers()).toBe(0);
    } finally {
      await api.dispose();
    }
  });

  test.beforeEach(async ({ context }) => {
    await loginAsAdmin(context);
  });

  test('opens on the first project by name with all 8 axes settled and the KPI tiles filled', async ({ page }) => {
    const expected = firstProjectByName(await listInsightsProjects(api));
    expect(expected, 'the stack has at least the seeded project').toBeDefined();
    const overview = new InsightsOverviewPage(page);
    await overview.clearStoredProject(LAST_PROJECT_KEY);
    await overview.open();
    await expect(overview.ready).toBeVisible();
    await expect(overview.selectedProject).toContainText(expected as string);
    await overview.waitUntilAxesSettled();

    const labels = await overview.axisLabels();
    expect(labels).toHaveLength(Object.keys(AXIS_META).length);
    for (const { label } of Object.values(AXIS_META)) {
      expect(labels.some((text) => text.startsWith(`Open ${label}:`))).toBe(true);
    }
    expect(labels.filter((text) => text.includes(COPY.radar.loading))).toEqual([]);
    for (const label of [COPY.kpi.overall.label, COPY.kpi.weakest.label, COPY.kpi.leadTime.label, COPY.kpi.ai.label]) {
      await expect(overview.tileValue(label)).toHaveText(/\S/);
    }
  });

  test('switching the project updates the URL, a reload keeps it, and a bare URL reopens the last one', async ({
    page,
  }) => {
    const overview = new InsightsOverviewPage(page);
    await overview.openSettled(project);
    await expect(overview.selectedProject).toContainText(project);

    await overview.chooseProject(otherProject);
    await expect.poll(() => overview.projectInUrl).toBe(otherProject);
    await expect(overview.selectedProject).toContainText(otherProject);

    await overview.reload();
    await expect(overview.selectedProject).toContainText(otherProject);
    expect(overview.projectInUrl).toBe(otherProject);

    await overview.open();
    await expect(overview.selectedProject).toContainText(otherProject);
    expect(await overview.readStoredProject(LAST_PROJECT_KEY)).toBe(otherProject);
  });

  test('an earlier end date shows the banner and reaches the health requests but not the action queue', async ({
    page,
  }) => {
    const asOf = isoDaysAgo(AS_OF_DAYS_BACK);
    const overview = new InsightsOverviewPage(page);
    const queueRequest = page.waitForRequest(isQueueRequest);
    await overview.openSettled(project);
    expect(queryOf(await queueRequest).has('asOf')).toBe(false);

    const healthWithAsOf: Request[] = [];
    const queueAfterPick: Request[] = [];
    const isAsOfHealth = (request: Request): boolean =>
      isHealthRequest(request) && queryOf(request).get('asOf') === asOf;
    page.on('request', (request) => {
      if (isAsOfHealth(request)) healthWithAsOf.push(request);
      if (isQueueRequest(request)) queueAfterPick.push(request);
    });
    const firstHealth = page.waitForRequest(isAsOfHealth);
    await overview.pickAsOf(asOf);
    expect(queryOf(await firstHealth).get('asOf')).toBe(asOf);
    await expect(overview.asOfBanner(asOf)).toBeVisible();
    await overview.waitUntilAxesSettled();
    expect(new Set(healthWithAsOf.map((request) => queryOf(request).get('axis'))).size).toBe(
      Object.keys(AXIS_META).length,
    );
    expect(queueAfterPick.every((request) => !queryOf(request).has('asOf'))).toBe(true);
    expect(overview.urlParams.get('asOf')).toBe(asOf);

    await overview.returnToToday();
    await expect(overview.asOfBanner(asOf)).toBeHidden();
    expect(overview.urlParams.has('asOf')).toBe(false);
  });

  test('an axis opens its drawer, the trend tab follows the trend response, and the switcher changes the title', async ({
    page,
  }) => {
    const overview = new InsightsOverviewPage(page);
    await overview.openSettled(project);
    const health = await getInsightsHealth(api, project, 'quality');
    const storedMetric = health.axes[0].metrics.find((metric) => metric.kind === 'stored');
    expect(storedMetric, 'Quality has a stored metric').toBeDefined();

    await overview.openAxis('quality');
    await expect(overview.axisDrawer('quality')).toBeVisible();
    const trendResponse = page.waitForResponse((response) => response.url().includes('/axes/quality/trend'));
    await overview.openDrawerTab('trend');
    const trend = await getInsightsTrend(api, project, 'quality');
    expect((await trendResponse).ok()).toBe(true);
    expect(trend.points).toHaveLength(8);

    await expect(overview.trendChart(COPY.drawer.trend.axisScore)).toBeVisible({ timeout: TREND_LOADED_TIMEOUT_MS });
    await overview.showTrendTable();
    await expect(overview.activeTabRows).toHaveCount(trend.points.length);

    const { key, label } = storedMetric as { key: string; label: string };
    const hasHistory = trend.points.some((point) => point.metrics.find((metric) => metric.key === key)?.state === 'ok');
    await overview.showTrendChart();
    await overview.chooseTrendSeries(label);
    if (hasHistory) await expect(overview.trendChart(label)).toBeVisible();
    else await expect(overview.trendEmptyNote).toBeVisible();

    await overview.switchAxis(SCORED_AXIS);
    await expect(overview.axisDrawer(SCORED_AXIS)).toBeVisible();
    await expect(overview.axisDrawer('quality')).toBeHidden();
  });

  test('the action queue filter changes the rows and keeps the pill counts', async ({ page }) => {
    const overview = new InsightsOverviewPage(page);
    const [queue] = (await getActionQueue(api, project)).rows;
    expect(queue.itemsTotal, 'the seed has open items on two axes').toBeGreaterThan(queue.flowCount);
    await overview.openSettled(project);
    await expect(overview.tileValue(COPY.kpi.queue.label)).toHaveText(/\S/);
    await overview.openTile(COPY.kpi.queue.label);
    await expect(overview.queueDrawer).toBeVisible();
    await expect(overview.drawerRows).toHaveCount(queue.itemsTotal);

    const all = overview.queuePillText(COPY.drawer.queueDrawer.all, queue.itemsTotal);
    const flow = overview.queuePillText(AXIS_META.flow.shortLabel, queue.flowCount);
    await expect(overview.queuePill(COPY.drawer.queueDrawer.all)).toHaveText(all);
    await overview.filterQueue(AXIS_META.flow.shortLabel);
    await expect(overview.drawerRows).toHaveCount(queue.flowCount);
    await expect(overview.queuePill(COPY.drawer.queueDrawer.all)).toHaveText(all);
    await expect(overview.queuePill(AXIS_META.flow.shortLabel)).toHaveText(flow);
  });

  test('the Data Trust pill opens the drawer with a row for each check', async ({ page }) => {
    const overview = new InsightsOverviewPage(page);
    const trust = await getDataTrust(api, project);
    expect(trust.checks.rows).toHaveLength(13);
    await overview.openSettled(project);
    await overview.openTrust();
    await expect(overview.trustDrawer).toBeVisible();
    await expect(overview.activeTabRows).toHaveCount(trust.checks.rows.length);
  });

  test('the project Settings tab saves the insights card and the backend returns the new values', async ({ page }) => {
    const original = await getProjectInsightsSettings(api, project);
    const zone = original.timezone === 'Europe/London' ? 'Asia/Tokyo' : 'Europe/London';
    const environment = 'e2e-live';
    const settings = new ProjectInsightsCard(page);
    try {
      await new ProjectPage(page, project).openAtTab(PROJECT_TAB.SETTINGS);
      await expect(settings.card).toBeVisible();
      await settings.chooseTimezone(zone);
      await settings.addEnvironment(environment);
      await settings.save();
      await expect(settings.savedToast).toBeVisible();
      const saved = await getProjectInsightsSettings(api, project);
      expect(saved.timezone).toBe(zone);
      expect(saved.productionEnvironments).toEqual([...original.productionEnvironments, environment]);
      expect(saved.isDefault).toBe(false);
    } finally {
      const { timezone, productionEnvironments } = original;
      await putProjectInsightsSettings(api, project, { timezone, productionEnvironments });
    }
  });

  test('an admin changes a metric weight, the axis re-scores, and a reset restores the default', async ({ page }) => {
    const before = await getMetricSetting(api, SCORED_METRIC);
    expect(before, `${SCORED_METRIC} is a scoring setting`).toBeDefined();
    const { weight, label, overridden } = before as NonNullable<typeof before>;
    expect(overridden.weight, 'the stack starts without a weight override on this metric').toBe(false);
    const changed = weight + WEIGHT_STEP > WEIGHT_MAX ? weight - WEIGHT_STEP : weight + WEIGHT_STEP;
    const overview = new InsightsOverviewPage(page);
    try {
      await overview.openSettled(project);
      await overview.openAxis(SCORED_AXIS);
      await expect(overview.axisWeightEdit(AXIS_META[SCORED_AXIS].label)).toBeVisible();

      const rescored = page.waitForRequest(
        (request) => isHealthRequest(request) && queryOf(request).get('axis') === SCORED_AXIS,
      );
      await overview.editMetricWeight(label, changed);
      await expect(overview.savedToast).toBeVisible();
      await rescored;
      const saved = await getMetricSetting(api, SCORED_METRIC);
      expect(saved?.weight).toBe(changed);
      expect(saved?.overridden.weight).toBe(true);

      await overview.openMetricEditor(label);
      await overview.resetMetricWeight();
      await expect
        .poll(async () => await getMetricSetting(api, SCORED_METRIC))
        .toMatchObject({ weight, overridden: { weight: false } });
    } finally {
      await resetHealthSetting(api, 'metric_weight', SCORED_METRIC);
    }
  });

  test('a member sees the axis drawer without any scoring edit controls', async ({ page, browser, request }) => {
    const methods = await fetchAuthMethods(request);
    test.skip(!methods.localPassword?.enabled, 'Local password authentication is disabled (auth state B is required)');
    resetLocalAuthState();
    const { context: memberContext, page: memberPage } = await signInNewMember(page, api, browser, project);
    try {
      const overview = new InsightsOverviewPage(memberPage);
      const accessChecked = memberPage.waitForResponse((response) => response.url().endsWith('/access/me'));
      await Promise.all([accessChecked, overview.openSettled(project)]);
      await overview.openAxis(SCORED_AXIS);
      await expect(overview.axisDrawer(SCORED_AXIS)).toBeVisible();
      const label = (await getMetricSetting(api, SCORED_METRIC))?.label ?? '';
      await overview.expandMetric(label);
      await expect(overview.metricAnchorsLine).toBeVisible();
      await expect(overview.axisWeightEdit(AXIS_META[SCORED_AXIS].label)).toHaveCount(0);
      await expect(overview.metricEditButton).toHaveCount(0);
    } finally {
      await memberContext.close();
      resetLocalAuthState();
    }
  });
});
