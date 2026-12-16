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

import { fireEvent, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { IWebhook } from '@/types';
import { COMMON_COPY } from '@/ui';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY } from '../constants';

import { ViewDialog } from './view-dialog';

const mocks = vi.hoisted(() => ({ isAdmin: false }));

vi.mock('@/features', () => ({ renewWebhookApiKey: vi.fn() }));
vi.mock('@/hooks', () => ({
  useAppDispatch: () => vi.fn(),
  useAccessPermissions: () => ({ isAdmin: mocks.isAdmin }),
}));
vi.mock('./webhook-commands', () => ({ WebhookCommands: () => <div>commands</div> }));

const { askAdmin, keyDescription, renew, renewTitle } = COPY.view;
const webhook = { id: 3, name: 'deploys' } as IWebhook;

const renderDialog = () => {
  const onCancel = vi.fn();
  renderWithTheme(<ViewDialog open webhook={webhook} onCancel={onCancel} afterClose={vi.fn()} />);
  return onCancel;
};

describe('ViewDialog', () => {
  beforeEach(() => {
    mocks.isAdmin = false;
  });

  it('lets an administrator generate a new key, after a confirmation', () => {
    mocks.isAdmin = true;
    const onCancel = renderDialog();

    expect(screen.getByText(keyDescription)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: renew }));

    expect(screen.getByText(renewTitle(webhook.name))).toBeTruthy();
    expect(onCancel).not.toHaveBeenCalled();
  });

  it('shows everyone else the commands only, and who can generate a new key', () => {
    const onCancel = renderDialog();

    expect(screen.getByText('commands')).toBeTruthy();
    expect(screen.getByText(askAdmin)).toBeTruthy();
    expect(screen.queryByRole('button', { name: renew })).toBeNull();
    screen.getAllByRole('button', { name: COMMON_COPY.close }).forEach((button) => fireEvent.click(button));

    expect(onCancel).toHaveBeenCalled();
    expect(screen.queryByText(renewTitle(webhook.name))).toBeNull();
  });
});
