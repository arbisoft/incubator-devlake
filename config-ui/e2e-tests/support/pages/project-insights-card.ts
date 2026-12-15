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
import { Locator } from '@playwright/test';

import { INSIGHTS_CARD_COPY } from '../app-copy';

import { BasePage, chooseOption } from './common';
import { exactly } from './insights-overview';

// The Insights card on a project's Settings tab.
export class ProjectInsightsCard extends BasePage {
  get card(): Locator {
    return this.page.getByRole('region', { name: INSIGHTS_CARD_COPY.title, exact: true });
  }

  get timezoneSelect(): Locator {
    return this.card.getByRole('combobox', { name: INSIGHTS_CARD_COPY.timezone.label });
  }

  get environmentsSelect(): Locator {
    return this.card.getByRole('combobox', { name: INSIGHTS_CARD_COPY.environments.label });
  }

  get saveButton(): Locator {
    return this.card.getByRole('button', { name: INSIGHTS_CARD_COPY.save, exact: true });
  }

  async chooseTimezone(zone: string): Promise<void> {
    await this.timezoneSelect.click();
    await this.timezoneSelect.fill(zone);
    await chooseOption(this.page, exactly(zone));
  }

  async addEnvironment(name: string): Promise<void> {
    await this.environmentsSelect.fill(name);
    await this.environmentsSelect.press('Enter');
    await this.pressEscape();
  }

  async save(): Promise<void> {
    await this.saveButton.click();
  }

  get savedToast(): Locator {
    return this.toast(INSIGHTS_CARD_COPY.saved);
  }
}
