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
import { Provider } from 'react-redux';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import API from '@/api';
import { store } from '@/app/store';
import { PATHS } from '@/config';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY as CONFIGURATION_COPY } from '../detail/configuration/constants';

import { BlueprintConnectionDetailPage } from './connection-detail';
import { COPY } from './constants';

const mocks = vi.hoisted(() => ({ isAdmin: false }));

vi.mock('@/api', () => ({
  default: {
    project: { get: vi.fn() },
    connection: { get: vi.fn() },
    scope: { get: vi.fn() },
    blueprint: { update: vi.fn() },
  },
}));
vi.mock('@/hooks', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/hooks')>()),
  useAccessPermissions: () => ({ isAdmin: mocks.isAdmin, canWrite: true, canDelete: mocks.isAdmin }),
}));

const name = CONFIGURATION_COPY.connections.managedName('GitHub');
const scopes = [{ scopeId: 'a' }];
const other = { pluginName: 'jira', connectionId: 2, scopes: [] };
const blueprint = {
  id: 5,
  name: 'p1-blueprint',
  connections: [{ pluginName: 'github', connectionId: 12, scopes }, other],
};

const failWith = (status: number) => vi.mocked(API.connection.get).mockRejectedValue({ response: { status } });

const Location = () => <span data-testid="location">{useLocation().pathname}</span>;

const renderPage = () =>
  renderWithTheme(
    <Provider store={store}>
      <MemoryRouter initialEntries={['/projects/p1/blueprint/connections/github-12']}>
        <Routes>
          <Route path="/projects/:pname/blueprint/connections/:unique" element={<BlueprintConnectionDetailPage />} />
          <Route path="*" element={null} />
        </Routes>
        <Location />
      </MemoryRouter>
    </Provider>,
  );

describe('BlueprintConnectionDetailPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.isAdmin = false;
    vi.mocked(API.project.get).mockResolvedValue({ blueprint } as never);
    vi.mocked(API.scope.get).mockResolvedValue({ scope: { id: 'a', name: 'repo' } } as never);
    vi.mocked(API.blueprint.update).mockResolvedValue(blueprint as never);
  });

  it('lets an editor remove a connection they cannot read, without asking for its scopes', async () => {
    failWith(404);
    renderPage();

    expect(await screen.findByText(COPY.managed.description)).toBeTruthy();
    expect(screen.getByRole('heading', { name })).toBeTruthy();
    expect(screen.queryByRole('table')).toBeNull();
    expect(screen.queryByRole('button', { name: new RegExp(COPY.manage.action) })).toBeNull();
    expect(API.scope.get).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: new RegExp(COPY.remove.action) }));
    expect(await screen.findByText(COPY.remove.title(name))).toBeTruthy();
    fireEvent.click(screen.getAllByRole('button', { name: COPY.remove.confirm }).at(-1) as HTMLElement);

    await waitFor(() => expect(API.blueprint.update).toHaveBeenCalledWith(5, { ...blueprint, connections: [other] }));
    fireEvent.click(await screen.findByRole('button', { name: COPY.followUp.cancel }));
    await waitFor(() =>
      expect(screen.getByTestId('location').textContent).toBe(PATHS.PROJECT_BLUEPRINT_VIEW('p1', 'configuration')),
    );
  });

  it('keeps the load error for any other failure', async () => {
    failWith(500);
    renderPage();

    expect(await screen.findByText(COPY.errors.load)).toBeTruthy();
    expect(screen.queryByText(COPY.managed.description)).toBeNull();
  });

  it('keeps the load error for an administrator', async () => {
    mocks.isAdmin = true;
    failWith(404);
    renderPage();

    expect(await screen.findByText(COPY.errors.load)).toBeTruthy();
  });

  it('shows the usual page for a connection that can be read', async () => {
    mocks.isAdmin = true;
    vi.mocked(API.connection.get).mockResolvedValue({ name: 'Team GitHub' } as never);
    renderPage();

    expect(await screen.findByRole('button', { name: new RegExp(COPY.manage.action) })).toBeTruthy();
    expect(screen.getByRole('heading', { name: COPY.title('Team GitHub') })).toBeTruthy();
    await waitFor(() => expect(API.scope.get).toHaveBeenCalled());
  });
});
