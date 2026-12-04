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
import { readFileSync } from 'node:fs';

import { APIRequestContext } from '@playwright/test';

import { loginAsAdmin } from '../auth-helpers';
import { test, expect } from '../fixtures';
import {
  adminApi,
  createProject,
  deleteProject,
  listScorecardTeams,
  scorecardStatusWithoutSession,
  uniqueName,
} from '../support/api';
import { SCORECARD_CATEGORY as CATEGORY, SCORECARD_COPY as COPY } from '../support/app-copy';
import { deleteTeamLevelsNamedLike, seedTeamLevel } from '../support/db';
import { ScorecardPage } from '../support/pages/scorecard';

test.use({ trace: 'off', video: 'off', screenshot: 'off' });

// The certificate PNG is 2400 x 1800; a PNG stores its width and height as big-endian numbers at bytes 16 and 20.
const PNG_SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
const PNG_WIDTH_OFFSET = 16;
const PNG_HEIGHT_OFFSET = 20;
const CERTIFICATE_WIDTH = 2400;
const CERTIFICATE_HEIGHT = 1800;
const LEVEL_CHANGED_DAYS_AGO = 12;
const AT_RISK_DAYS = 16;
const MISSING_DAYS = 30;
const FRESH_DAYS = 2;
const FAILING_SYNCS = 'Jira (connection "e2e Jira") failing since 2026-12-19';

test.describe.serial('Scorecard', () => {
  let api: APIRequestContext;
  const prefix = uniqueName('score');
  const levelOne = `${prefix}-one`;
  const levelZero = `${prefix}-zero`;

  test.beforeAll(async ({ playwright }) => {
    api = await adminApi(playwright);
    for (const name of [levelOne, levelZero]) {
      await createProject(api, name);
    }
    const fresh = { sonar: FRESH_DAYS, pm: FRESH_DAYS, vcs: FRESH_DAYS, ai: FRESH_DAYS, devops: FRESH_DAYS };
    seedTeamLevel(levelOne, {
      level: 1,
      previousLevel: 0,
      levelChangedDaysAgo: LEVEL_CHANGED_DAYS_AGO,
      failingSyncs: FAILING_SYNCS,
      seenDaysAgo: { ...fresh, ai: AT_RISK_DAYS },
      missing: CATEGORY.AI,
    });
    seedTeamLevel(levelZero, {
      level: 0,
      previousLevel: 1,
      levelChangedDaysAgo: 1,
      failingSyncs: '',
      seenDaysAgo: { ...fresh, sonar: null, devops: MISSING_DAYS },
      missing: `${CATEGORY.SONAR},${CATEGORY.DEVOPS}`,
    });
  });

  test.afterAll(async () => {
    deleteTeamLevelsNamedLike(prefix);
    for (const name of [levelOne, levelZero]) {
      await deleteProject(api, name);
    }
    await api.dispose();
  });

  test.beforeEach(async ({ context }) => {
    await loginAsAdmin(context);
  });

  test('each team shows its level, previous level and the state of every category', async ({ page }) => {
    const scorecard = new ScorecardPage(page);
    await scorecard.open();
    await expect(scorecard.ready).toBeVisible();

    const one = scorecard.teamRow(levelOne);
    await expect(one).toContainText(COPY.level(1));
    await expect(one).toContainText(`(${LEVEL_CHANGED_DAYS_AGO} days)`);
    await expect(one).toContainText(COPY.level(0));
    await expect(scorecard.categoryCell(levelOne, CATEGORY.SONAR)).toContainText(COPY.state.live);
    await expect(scorecard.categoryCell(levelOne, CATEGORY.AI)).toContainText(COPY.state.atRisk);

    const zero = scorecard.teamRow(levelZero);
    await expect(zero).toContainText(COPY.level(0));
    await expect(zero).toContainText(COPY.level(1));
    await expect(scorecard.categoryCell(levelZero, CATEGORY.SONAR)).toContainText(COPY.state.missing);
    await expect(scorecard.categoryCell(levelZero, CATEGORY.SONAR)).toContainText(COPY.never);
    await expect(scorecard.categoryCell(levelZero, CATEGORY.DEVOPS)).toContainText(COPY.state.missing);
    await expect(scorecard.categoryCell(levelZero, CATEGORY.PM)).toContainText(COPY.state.live);
  });

  test('failing syncs show beside the level of the team that has them only', async ({ page }) => {
    const scorecard = new ScorecardPage(page);
    await scorecard.open();
    await expect(scorecard.ready).toBeVisible();

    await expect(scorecard.failingSyncsIcon(levelOne, FAILING_SYNCS)).toBeVisible();
    await scorecard.failingSyncsIcon(levelOne, FAILING_SYNCS).hover();
    await expect(scorecard.failingSyncsTooltip(FAILING_SYNCS)).toBeVisible();
    await expect(scorecard.anyFailingSyncsIcon(levelZero)).toHaveCount(0);
  });

  test('Share downloads a certificate png for a team at Level 1 and is absent at Level 0', async ({ page }) => {
    const scorecard = new ScorecardPage(page);
    await scorecard.open();
    await expect(scorecard.ready).toBeVisible();
    await expect(scorecard.shareButton(levelZero)).toHaveCount(0);

    const download = await scorecard.share(levelOne);

    expect(download.suggestedFilename()).toBe(`${levelOne}-level-1.png`);
    const png = readFileSync((await download.path()) as string);
    expect(png.subarray(0, PNG_SIGNATURE.length).equals(PNG_SIGNATURE), 'the file is a png').toBe(true);
    expect(png.readUInt32BE(PNG_WIDTH_OFFSET)).toBe(CERTIFICATE_WIDTH);
    expect(png.readUInt32BE(PNG_HEIGHT_OFFSET)).toBe(CERTIFICATE_HEIGHT);
  });

  test('the API serves the seeded levels to an admin and refuses a request without a session', async ({
    playwright,
  }) => {
    const teams = await listScorecardTeams(api);
    const one = teams.find((team) => team.projectName === levelOne);
    const zero = teams.find((team) => team.projectName === levelZero);

    expect(one).toMatchObject({
      level: 1,
      previousLevel: 0,
      atRiskCategories: [CATEGORY.AI],
      failingSyncs: FAILING_SYNCS,
    });
    expect(zero).toMatchObject({ level: 0, previousLevel: 1, missingCategories: [CATEGORY.SONAR, CATEGORY.DEVOPS] });
    expect([401, 403]).toContain(await scorecardStatusWithoutSession(playwright));
  });
});
