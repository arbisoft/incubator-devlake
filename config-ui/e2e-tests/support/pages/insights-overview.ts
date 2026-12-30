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

import {
  AXIS_META,
  AXIS_TAB,
  FILTER_TABS_COPY,
  INSIGHTS_COPY as COPY,
  INSIGHTS_PARAM,
  SCORING_COPY,
} from '../app-copy';

import { BasePage, Screen, chooseOption, segmentedOption, tableRows } from './common';
import { PATHS } from './paths';

type AxisKey = keyof typeof AXIS_META;
type AxisTabKey = (typeof AXIS_TAB)[keyof typeof AXIS_TAB];

const AXES_TOTAL = Object.keys(AXIS_META).length;
// The first health call of a project can take up to a minute on a cold backend.
const AXES_SETTLED_TIMEOUT_MS = 90_000;
export const TREND_LOADED_TIMEOUT_MS = 60_000;

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const ISO_DATE = /^(\d{4})-(\d{2})-(\d{2})$/;

const escaped = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
export const exactly = (text: string): RegExp => new RegExp(`^${escaped(text)}$`);

// The banner prints the date as D MMM YYYY.
const asOfDisplay = (iso: string): string => {
  const match = ISO_DATE.exec(iso);
  if (!match) throw new Error(`Not an ISO date: ${iso}`);
  return `${Number(match[3])} ${MONTHS[Number(match[2]) - 1]} ${match[1]}`;
};

// The AI-SDLC overview: header controls, KPI tiles, the radar, and the axis, queue and trust drawers.
export class InsightsOverviewPage extends BasePage implements Screen {
  async open(project?: string, params: Record<string, string> = {}): Promise<void> {
    await this.visit(this.addressOf(project, params));
  }

  async openSettled(project: string): Promise<void> {
    await this.open(project);
    await this.waitUntilAxesSettled();
  }

  addressOf(project?: string, params: Record<string, string> = {}): string {
    const query = new URLSearchParams(params);
    if (project !== undefined) query.set(INSIGHTS_PARAM.PROJECT, project);
    const text = query.toString();
    return text ? `${PATHS.overview}?${text}` : PATHS.overview;
  }

  get urlPattern(): RegExp {
    return new RegExp(`${PATHS.overview}(\\?.*)?$`);
  }

  get ready(): Locator {
    return this.page.getByRole('heading', { name: COPY.title });
  }

  get projectInUrl(): string | null {
    return this.urlParams.get(INSIGHTS_PARAM.PROJECT);
  }

  async clearStoredProject(key: string): Promise<void> {
    await this.page.addInitScript((storageKey) => window.localStorage.removeItem(storageKey), key);
  }

  async readStoredProject(key: string): Promise<string | null> {
    return this.page.evaluate((storageKey) => window.localStorage.getItem(storageKey), key);
  }

  // Header controls

  get projectSelect(): Locator {
    return this.page.getByRole('combobox', { name: COPY.projectLabel });
  }

  get selectedProject(): Locator {
    return this.page.locator('.ant-select', { has: this.projectSelect });
  }

  async chooseProject(name: string): Promise<void> {
    await this.projectSelect.click();
    await this.projectSelect.fill(name);
    await chooseOption(this.page, exactly(name));
  }

  get asOfInput(): Locator {
    return this.page.getByRole('textbox', { name: COPY.asOfLabel });
  }

  async pickAsOf(iso: string): Promise<void> {
    await this.asOfInput.click();
    await this.asOfInput.fill(iso);
    await this.asOfInput.press('Enter');
  }

  asOfBanner(iso: string): Locator {
    return this.page.getByRole('alert').filter({ hasText: COPY.banners.asOf(asOfDisplay(iso)) });
  }

  get backToToday(): Locator {
    return this.page.getByRole('button', { name: COPY.banners.backToToday });
  }

  async returnToToday(): Promise<void> {
    await this.backToToday.click();
  }

  get reloadButton(): Locator {
    return this.page.getByRole('button', { name: COPY.reload });
  }

  // Radar and axes

  get axisButtons(): Locator {
    return this.page.getByRole('list', { name: COPY.radar.keyboardLabel }).getByRole('button');
  }

  axisButton(axis: AxisKey): Locator {
    return this.axisButtons.filter({ hasText: new RegExp(`^Open ${AXIS_META[axis].label}:`) });
  }

  get loadingAxisButtons(): Locator {
    return this.axisButtons.filter({ hasText: COPY.radar.loading });
  }

  // Waits for all eight axis requests to end, loaded or not; a failed axis reads "couldn't load", never "loading…".
  async waitUntilAxesSettled(): Promise<void> {
    await expect(this.axisButtons).toHaveCount(AXES_TOTAL, { timeout: AXES_SETTLED_TIMEOUT_MS });
    await expect(this.loadingAxisButtons).toHaveCount(0, { timeout: AXES_SETTLED_TIMEOUT_MS });
  }

  axisLabels(): Promise<string[]> {
    return this.axisButtons.allTextContents();
  }

  // The radar buttons are visually hidden, so they are activated from the keyboard.
  async openAxis(axis: AxisKey): Promise<void> {
    const button = this.axisButton(axis);
    await button.focus();
    await button.press('Enter');
  }

  // KPI tiles

  tile(label: string): Locator {
    return this.page.getByText(label, { exact: true }).locator('xpath=..');
  }

  tileValue(label: string): Locator {
    return this.tile(label).locator('[title]').first();
  }

  async openTile(label: string): Promise<void> {
    await this.page.getByRole('button', { name: new RegExp(escaped(label)) }).click();
  }

  get trustPill(): Locator {
    return this.page.getByRole('button', { name: /^Data Trust/ });
  }

  async openTrust(): Promise<void> {
    await this.trustPill.click();
  }

  // Drawers

  get drawer(): Locator {
    return this.page.getByRole('dialog');
  }

  axisDrawer(axis: AxisKey): Locator {
    return this.page.getByRole('dialog', { name: exactly(AXIS_META[axis].label) });
  }

  get queueDrawer(): Locator {
    return this.page.getByRole('dialog', { name: /open items/ });
  }

  get trustDrawer(): Locator {
    return this.page.getByRole('dialog', { name: COPY.drawer.trust.title });
  }

  drawerTab(tab: AxisTabKey): Locator {
    return this.drawer.getByRole('tab', { name: COPY.drawer.tabs[tab], exact: true });
  }

  async openDrawerTab(tab: AxisTabKey): Promise<void> {
    await this.drawerTab(tab).click();
  }

  get axisSwitcher(): Locator {
    return this.drawer.getByRole('combobox', { name: COPY.drawer.switchAxis });
  }

  async switchAxis(axis: AxisKey): Promise<void> {
    await this.axisSwitcher.click();
    await chooseOption(this.page, exactly(AXIS_META[axis].label));
  }

  async closeDrawer(): Promise<void> {
    await this.pressEscape();
  }

  // Trend tab

  get trendSelect(): Locator {
    return this.drawer.getByRole('combobox', { name: COPY.drawer.trend.selectLabel });
  }

  async chooseTrendSeries(label: string): Promise<void> {
    await this.trendSelect.click();
    await chooseOption(this.page, exactly(label));
  }

  trendChart(name: string): Locator {
    return this.drawer.getByRole('img', { name: COPY.drawer.trend.chartLabel(name) });
  }

  get trendEmptyNote(): Locator {
    return this.drawer.getByText(COPY.drawer.trend.noHistory);
  }

  get trendTableToggle(): Locator {
    return this.drawer.getByRole('button', { name: COPY.drawer.trend.viewAsTable });
  }

  async showTrendTable(): Promise<void> {
    await this.trendTableToggle.click();
  }

  async showTrendChart(): Promise<void> {
    await this.trendChartToggle.click();
  }

  get trendChartToggle(): Locator {
    return this.drawer.getByRole('button', { name: COPY.drawer.trend.viewAsChart });
  }

  get drawerRows(): Locator {
    return tableRows(this.drawer);
  }

  // Rows of the open tab only; the other tabs of an axis drawer keep their own tables mounted.
  get activeTabRows(): Locator {
    return tableRows(this.drawer.getByRole('tabpanel'));
  }

  // Action queue drawer

  queuePill(label: string): Locator {
    return segmentedOption(this.drawer.getByRole('group', { name: COPY.drawer.queueDrawer.filterLabel }), label);
  }

  queuePillText(label: string, count: number): string {
    return FILTER_TABS_COPY.withCount(label, count);
  }

  async filterQueue(label: string): Promise<void> {
    await this.queuePill(label).click();
  }

  // Scoring edit

  metricExpander(label: string): Locator {
    return this.drawer.getByRole('button', { name: COPY.drawer.metrics.expand(label) });
  }

  async expandMetric(label: string): Promise<void> {
    await this.metricExpander(label).click();
  }

  axisWeightEdit(axisLabel: string): Locator {
    return this.drawer.getByRole('button', { name: SCORING_COPY.axisWeight.editLabel(axisLabel) });
  }

  // Shown only once the scoring settings have loaded.
  get metricAnchorsLine(): Locator {
    return this.drawer.getByText(COPY.drawer.metrics.detail.anchors('', '', '', 0).split(':')[0]);
  }

  get metricEditButton(): Locator {
    return this.drawer.getByRole('button', { name: SCORING_COPY.edit, exact: true });
  }

  get metricWeightInput(): Locator {
    return this.drawer.getByRole('spinbutton', { name: SCORING_COPY.metric.weight, exact: true });
  }

  // A re-score rebuilds the drawer, so the row is expanded again until its Edit button shows.
  async openMetricEditor(label: string): Promise<void> {
    const expander = this.metricExpander(label);
    await expect
      .poll(async () => {
        if (await this.metricEditButton.isVisible()) return true;
        if ((await expander.count()) > 0 && (await expander.getAttribute('aria-expanded')) === 'false') {
          await expander.click();
        }
        return this.metricEditButton.isVisible();
      })
      .toBe(true);
    await this.metricEditButton.click();
  }

  async editMetricWeight(label: string, weight: number): Promise<void> {
    await this.openMetricEditor(label);
    await this.metricWeightInput.fill(String(weight));
    await this.drawer.getByRole('button', { name: SCORING_COPY.save, exact: true }).click();
  }

  // Runs in an open metric editor: the Reset control exists only while the weight is overridden.
  async resetMetricWeight(): Promise<void> {
    await this.drawer.getByRole('button', { name: SCORING_COPY.reset }).click();
    await this.page
      .getByRole('dialog')
      .getByRole('button', { name: SCORING_COPY.confirm.confirm, exact: true })
      .click();
  }

  get savedToast(): Locator {
    return this.toast(SCORING_COPY.saved);
  }
}
