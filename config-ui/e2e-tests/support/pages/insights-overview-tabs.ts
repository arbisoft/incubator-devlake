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

import { AXIS_META, INSIGHTS_COPY as COPY, OVERVIEW_TAB, OVERVIEW_TAB_COPY } from '../app-copy';

import { InsightsOverviewPage } from './insights-overview';
import { PATHS } from './paths';

// Middle of the plot, high enough to miss short bars: clicks there land in a column but on no mark.
const CHART_CLICK = { x: 0.5, y: 0.25 } as const;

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
    const label = (await this.verdictChip.getAttribute('aria-label')) ?? '';
    await this.verdictChip.click();
    return this.verdictDrawer(label);
  }

  // The drawer a verdict chip opens: AI Leverage for Healthy, the axis that fell most for Diverging, otherwise Data Trust.
  private verdictDrawer(label: string): Locator {
    const [tag] = label.split(':');
    const drop = (axis: 'quality' | 'stability') =>
      Number(new RegExp(`${AXIS_META[axis].label} (-[\\d.]+)`).exec(label)?.[1] ?? 0);
    if (tag === COPY.verdict.healthyTag) return this.axisDrawer('ai_leverage');
    if (tag === COPY.verdict.divergingTag) {
      return this.axisDrawer(drop('stability') < drop('quality') ? 'stability' : 'quality');
    }
    return this.trustDrawer;
  }

  // DORA card

  get doraChart(): Locator {
    return this.page.getByRole('img', { name: COPY.dora.card.chartLabel });
  }

  get doraTable(): Locator {
    return this.page.getByRole('table', { name: COPY.dora.card.tableLabel });
  }

  // Clicks the empty upper part of a column in the middle of the plot, the way a user picks a period.
  async clickChartColumn(): Promise<void> {
    const box = await this.doraChart.boundingBox();
    if (!box) throw new Error('DORA chart is not on screen');
    await this.page.mouse.click(box.x + box.width * CHART_CLICK.x, box.y + box.height * CHART_CLICK.y);
  }

  periodDrawer(project: string): Locator {
    return this.drawer.filter({ hasText: COPY.dora.period.eyebrow(project) });
  }
}
