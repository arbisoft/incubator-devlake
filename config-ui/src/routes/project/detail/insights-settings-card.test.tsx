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

import { fireEvent, screen, waitFor } from '@testing-library/react';
import { message } from 'antd';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import API from '@/api';
import type { ProjectSettingsResponse } from '@/api/insights';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { InsightsSettingsCard } from './insights-settings-card';
import { INSIGHTS_CARD_COPY as COPY } from './insights-settings-card-copy';

vi.mock('antd', async (importOriginal) =>
  (await import('@/ui/__tests__/mock-message')).loadMockedMessage(importOriginal),
);

vi.mock('@/api', () => ({
  default: { insights: { getProjectSettings: vi.fn(), putProjectSettings: vi.fn() } },
}));

const insights = vi.mocked(API.insights);

const settings = (overrides: Partial<ProjectSettingsResponse> = {}): ProjectSettingsResponse => ({
  project: 'Demo',
  timezone: 'UTC',
  productionEnvironments: ['production'],
  isDefault: true,
  updatedBy: '',
  updatedAt: null,
  ...overrides,
});

const open = async () => {
  renderWithTheme(<InsightsSettingsCard project="Demo" />);
  await screen.findByText(COPY.timezone.label);
};
const saveButton = () => screen.getByRole('button', { name: new RegExp(COPY.save) });
const addEnvironment = (value: string) => {
  const input = screen.getByLabelText(new RegExp(COPY.environments.label));
  fireEvent.change(input, { target: { value } });
  fireEvent.keyDown(input, { key: 'Enter', keyCode: 13 });
};

beforeEach(() => {
  vi.clearAllMocks();
  insights.getProjectSettings.mockResolvedValue(settings());
});

describe('InsightsSettingsCard', () => {
  it('says the defaults are in use and keeps Save off until something changes', async () => {
    await open();
    expect(screen.getByText(COPY.usingDefaults)).toBeTruthy();
    expect(saveButton().hasAttribute('disabled')).toBe(true);
  });

  it('says who changed the settings last', async () => {
    insights.getProjectSettings.mockResolvedValue(
      settings({ isDefault: false, updatedBy: 'ada@example.com', updatedAt: '2020-01-01T00:00:00Z' }),
    );
    await open();
    expect(screen.getByText(/^Last changed by ada@example.com, /)).toBeTruthy();
  });

  it('saves the trimmed, de-duplicated environments and confirms', async () => {
    insights.putProjectSettings.mockResolvedValue(
      settings({ productionEnvironments: ['production', 'live'], isDefault: false, updatedBy: 'me' }),
    );
    await open();
    addEnvironment('live');
    expect(saveButton().hasAttribute('disabled')).toBe(false);
    fireEvent.click(saveButton());
    await waitFor(() =>
      expect(insights.putProjectSettings).toHaveBeenCalledWith('Demo', {
        timezone: 'UTC',
        productionEnvironments: ['production', 'live'],
      }),
    );
    await waitFor(() => expect(message.success).toHaveBeenCalledWith(COPY.saved));
    expect(await screen.findByText(/^Last changed by me, /)).toBeTruthy();
  });

  it('blocks Save and explains when every environment is removed', async () => {
    await open();
    const remove = document.querySelector('.ant-select-selection-item-remove');
    fireEvent.click(remove as Element);
    expect(await screen.findByText(COPY.problems.environmentCount(20))).toBeTruthy();
    expect(saveButton().hasAttribute('disabled')).toBe(true);
  });

  it.each([['403'], ['404']])('shows the permission message for a %s', async (status) => {
    insights.putProjectSettings.mockRejectedValue({ response: { status: Number(status), data: {} } });
    await open();
    addEnvironment('live');
    fireEvent.click(saveButton());
    await waitFor(() => expect(message.error).toHaveBeenCalledWith(COPY.forbidden));
  });

  it('maps a server 400 to the card copy, not the raw message', async () => {
    insights.putProjectSettings.mockRejectedValue({ response: { status: 400, data: { message: 'raw' } } });
    await open();
    addEnvironment('live');
    fireEvent.click(saveButton());
    await waitFor(() => expect(message.error).toHaveBeenCalledWith(COPY.invalid));
  });

  it('offers a retry when the settings fail to load', async () => {
    insights.getProjectSettings.mockRejectedValueOnce(new Error('boom'));
    renderWithTheme(<InsightsSettingsCard project="Demo" />);
    expect(await screen.findByText(COPY.loadFailed)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(await screen.findByText(COPY.timezone.label)).toBeTruthy();
  });
});
