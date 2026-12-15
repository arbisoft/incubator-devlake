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
import { APIRequestContext } from '@playwright/test';

import { loginAsAdmin } from '../auth-helpers';
import { test, expect } from '../fixtures';
import { adminApi, deleteProject } from '../support/api';
import { INSIGHTS_PARAM, OVERVIEW_TAB } from '../support/app-copy';
import { countInsightsLeftovers, deleteInsightsSeed, seedInsightsProject } from '../support/db-insights';
import { TREND_LOADED_TIMEOUT_MS } from '../support/pages/insights-overview';
import { InsightsOverviewTabsPage } from '../support/pages/insights-overview-tabs';

// A cold dev server compiles the overview modules on first load, and a cold backend can take a minute to score.
const OVERVIEW_TEST_TIMEOUT_MS = 240_000;
const AS_OF_DAYS_BACK = 14;
const DAY_MS = 24 * 60 * 60 * 1000;

const isoDaysAgo = (days: number): string => new Date(Date.now() - days * DAY_MS).toISOString().slice(0, 10);

test.describe('AI-SDLC overview tabs', () => {
  test.describe.configure({ timeout: OVERVIEW_TEST_TIMEOUT_MS });
  let api: APIRequestContext;
  const token = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
  let project = '';

  test.beforeAll(async ({ playwright }) => {
    api = await adminApi(playwright);
    ({ project } = await seedInsightsProject(api, token));
  });

  test.afterAll(async () => {
    try {
      deleteInsightsSeed(token);
      await deleteProject(api, project);
      expect(countInsightsLeftovers()).toBe(0);
    } finally {
      await api.dispose();
    }
  });

  test.beforeEach(async ({ context }) => {
    await loginAsAdmin(context);
  });

  test('the verdict chip shows its tag and opens the drawer for the seeded data', async ({ page }) => {
    const overview = new InsightsOverviewTabsPage(page);
    await overview.openSettled(project);
    await expect(await overview.openVerdict()).toBeVisible();
  });

  test('the Delivery & AI tab keeps the project in the URL, opens a period, survives a reload, and Health shows the radar', async ({
    page,
  }) => {
    const asOf = isoDaysAgo(AS_OF_DAYS_BACK);
    const overview = new InsightsOverviewTabsPage(page);
    await overview.open(project, { [INSIGHTS_PARAM.AS_OF]: asOf });
    await overview.waitUntilAxesSettled();

    await overview.openTab(OVERVIEW_TAB.DELIVERY);
    await expect.poll(() => overview.pathname).toBe(overview.tabPath(OVERVIEW_TAB.DELIVERY));
    expect(overview.projectInUrl).toBe(project);
    expect(overview.urlParams.get(INSIGHTS_PARAM.AS_OF)).toBe(asOf);
    await expect(overview.doraChart.or(overview.doraTable)).toBeVisible({ timeout: TREND_LOADED_TIMEOUT_MS });
    await expect(overview.periodButtons.first()).toBeAttached();
    await overview.openFirstPeriod();
    await expect(overview.periodDrawer(project)).toBeVisible();
    await overview.closeDrawer();

    await overview.reload();
    expect(overview.pathname).toBe(overview.tabPath(OVERVIEW_TAB.DELIVERY));
    await expect(overview.selectedProject).toContainText(project);
    expect(overview.projectInUrl).toBe(project);
    await expect(overview.doraChart.or(overview.doraTable)).toBeVisible({ timeout: TREND_LOADED_TIMEOUT_MS });

    await overview.openTab(OVERVIEW_TAB.HEALTH);
    await expect.poll(() => overview.pathname).toBe(overview.tabPath(OVERVIEW_TAB.HEALTH));
    await overview.waitUntilAxesSettled();
  });
});
