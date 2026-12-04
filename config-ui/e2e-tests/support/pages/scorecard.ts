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
import { Download, Locator } from '@playwright/test';

import { SCORECARD_COPY as COPY, SCORECARD_CATEGORY } from '../app-copy';

import { BasePage, Screen, urlEndingWith } from './common';
import { PATHS } from './paths';

export type ScorecardCategoryKey = (typeof SCORECARD_CATEGORY)[keyof typeof SCORECARD_CATEGORY];

const CATEGORY_KEYS = Object.values(SCORECARD_CATEGORY);

export class ScorecardPage extends BasePage implements Screen {
  async open(): Promise<void> {
    await this.visit(PATHS.scorecard);
  }

  get urlPattern(): RegExp {
    return urlEndingWith(PATHS.scorecard);
  }

  // Where a session barred from the scorecard lands: the root redirect target.
  get barredLandingPattern(): RegExp {
    return urlEndingWith(PATHS.projects);
  }

  get ready(): Locator {
    return this.page.getByRole('table', { name: COPY.tableLabel });
  }

  teamRow(name: string): Locator {
    return this.row(name);
  }

  // The cell of a category in a team's row; its text holds the state label and the last seen line.
  categoryCell(name: string, category: ScorecardCategoryKey): Locator {
    return this.teamRow(name).getByRole('cell').nth(this.categoryColumn(category));
  }

  private categoryColumn(category: ScorecardCategoryKey): number {
    const FIRST_CATEGORY_COLUMN = 3;
    return FIRST_CATEGORY_COLUMN + CATEGORY_KEYS.indexOf(category);
  }

  shareButton(name: string): Locator {
    return this.teamRow(name).getByRole('button', { name: COPY.shareLabel(name) });
  }

  failingSyncsIcon(name: string, syncs: string): Locator {
    return this.teamRow(name).getByRole('img', { name: COPY.failingSyncs(syncs) });
  }

  // Any failing syncs icon in a team's row, whatever its text.
  anyFailingSyncsIcon(name: string): Locator {
    return this.teamRow(name).getByRole('img', { name: COPY.failingSyncsPattern });
  }

  failingSyncsTooltip(syncs: string): Locator {
    return this.page.getByRole('tooltip').filter({ hasText: syncs });
  }

  async share(name: string): Promise<Download> {
    const download = this.page.waitForEvent('download');
    await this.shareButton(name).click();
    return download;
  }
}
