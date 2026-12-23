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
import { Browser, BrowserContext, Page, Request, APIRequestContext, expect } from '@playwright/test';

import { findAccessUserByLogin } from './api';
import { mapLocalUserToProject } from './db-insights';
import { APP_URL, E2E_USER_PREFIX } from './env';
import { LoginPage } from './pages/login';
import { SettingsUsersPage } from './pages/settings-users';
import { ShellPage } from './pages/shell';

const INSIGHTS_PATH = '/plugins/insights/';
const MEMBER_NEW_SECRET = 'OverviewMember12345!';

export const queryOf = (request: Request): URLSearchParams => new URL(request.url()).searchParams;

export const isHealthRequest = (request: Request): boolean =>
  request.url().includes(`${INSIGHTS_PATH}health/projects/`) && !request.url().includes('/trend');

export const isQueueRequest = (request: Request): boolean =>
  request.url().includes(`${INSIGHTS_PATH}query`) && queryOf(request).get('query') === 'landing.action_queue';

// Creates a member in the users page of the admin page, maps it to the project and signs it in on a new context past the forced password change.
export async function signInNewMember(
  adminPage: Page,
  api: APIRequestContext,
  browser: Browser,
  project: string,
): Promise<{ context: BrowserContext; page: Page }> {
  const usersPage = new SettingsUsersPage(adminPage);
  await usersPage.open();
  const login = `${E2E_USER_PREFIX}overview_${Date.now()}`;
  const otpDialog = await usersPage.createLocalUser(login, { role: /^Member$/ });
  const tempPass = await otpDialog.readPassword();
  await otpDialog.done();
  expect(await findAccessUserByLogin(api, login)).toMatchObject({ role: 'member', status: 'active' });
  mapLocalUserToProject(login, project);

  const context = await browser.newContext({ baseURL: APP_URL });
  const page = await context.newPage();
  const shell = new ShellPage(page);
  await new LoginPage(page).open();
  await new LoginPage(page).signIn(login, tempPass);
  await shell.waitUntilUrl(/.*\/change-password/);
  await shell.changePassword(MEMBER_NEW_SECRET);
  await shell.waitUntilPathLeaves('/change-password');
  return { context, page };
}
