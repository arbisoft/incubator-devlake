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
import { Locator, expect } from '@playwright/test';

import { INSIGHTS_COPY as COPY, OVERVIEW_TAB, OVERVIEW_TAB_COPY } from '../app-copy';

import { InsightsOverviewPage } from './insights-overview';
import { PATHS } from './paths';

type OverviewTabKey = (typeof OVERVIEW_TAB)[keyof typeof OVERVIEW_TAB];

// The overview tabs, the verdict chip and the Delivery & AI DORA card, on top of the overview page.
export class InsightsOverviewTabsPage extends InsightsOverviewPage {
  // Overview tabs

  tab(key: OverviewTabKey): Locator {
    return this.page.getByRole('tab', { name: OVERVIEW_TAB_COPY[key], exact: true });
  }

  async openTab(key: OverviewTabKey): Promise<void> {
    await this.tab(key).click();
  }

  get pathname(): string {
    return new URL(this.page.url()).pathname;
  }

  tabPath(key: OverviewTabKey): string {
    return key === OVERVIEW_TAB.HEALTH ? PATHS.overview : `${PATHS.overview}/${key}`;
  }

  // Verdict chip

  get verdictChip(): Locator {
    const [, suffix] = COPY.verdict.chipLabel('', '').split(': ');
    return this.page.getByRole('button', { name: new RegExp(`${suffix.trim().replace('.', '\\.')}$`) });
  }

  // Clicks the chip and returns the drawer it should open.
  async openVerdict(): Promise<Locator> {
    await expect(this.verdictChip).toBeVisible();
    const [tag] = ((await this.verdictChip.getAttribute('aria-label')) ?? '').split(':');
    await this.verdictChip.click();
    return this.verdictDrawer(tag);
  }

  // The drawer a verdict chip opens: the axis it names for Healthy and Diverging, otherwise Data Trust.
  private verdictDrawer(tag: string): Locator {
    if (tag === COPY.verdict.healthyTag) return this.axisDrawer('ai_leverage');
    if (tag === COPY.verdict.divergingTag) return this.axisDrawer('quality');
    return this.trustDrawer;
  }

  // DORA card

  get doraChart(): Locator {
    return this.page.getByRole('img', { name: COPY.dora.card.chartLabel });
  }

  get doraTable(): Locator {
    return this.page.getByRole('table', { name: COPY.dora.card.tableLabel });
  }

  get periodButtons(): Locator {
    return this.page.getByRole('list', { name: COPY.dora.card.keyboardLabel }).getByRole('button');
  }

  // The period buttons are visually hidden, so one is activated from the keyboard.
  async openFirstPeriod(): Promise<void> {
    await this.periodButtons.first().focus();
    await this.page.keyboard.press('Enter');
  }

  periodDrawer(project: string): Locator {
    return this.drawer.filter({ hasText: COPY.dora.period.eyebrow(project) });
  }
}
