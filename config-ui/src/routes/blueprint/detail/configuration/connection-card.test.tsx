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

import { screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { ConnectionCard } from './connection-card';
import { COPY } from './constants';

const mocks = vi.hoisted(() => ({
  isAdmin: false,
  canWrite: true,
  status: 'success',
  connections: [] as { unique: string; name: string }[],
}));

vi.mock('@/hooks', () => ({
  useAccessPermissions: () => ({ isAdmin: mocks.isAdmin, canWrite: mocks.canWrite }),
  useAppSelector: (selector: (state: unknown) => unknown) =>
    selector({ connections: { status: mocks.status, connections: mocks.connections } }),
}));

const { managed, managedName, remove, editScope, unknownName } = COPY.connections;

const renderCard = () =>
  renderWithTheme(
    <MemoryRouter>
      <ConnectionCard key="github-12" plugin="github" connectionId={12} scopeCount={2} href="/detail" />
    </MemoryRouter>,
  );

describe('ConnectionCard', () => {
  beforeEach(() => {
    Object.assign(mocks, { isAdmin: false, canWrite: true, status: 'success', connections: [] });
  });

  it('offers an editor only removal of a connection they cannot read', () => {
    renderCard();

    expect(screen.getByText(managedName('GitHub'))).toBeTruthy();
    expect(screen.getByText(managed)).toBeTruthy();
    expect(screen.getByText(COPY.connections.scopeCount(2))).toBeTruthy();
    expect(screen.getByRole('link', { name: remove }).getAttribute('href')).toBe('/detail');
    expect(screen.queryByRole('link', { name: editScope })).toBeNull();
  });

  it('offers a viewer no removal', () => {
    mocks.canWrite = false;
    renderCard();

    expect(screen.getByText(managed)).toBeTruthy();
    expect(screen.queryByRole('link')).toBeNull();
  });

  it.each([
    ['an administrator', { isAdmin: true }],
    ['anyone while the connections load', { status: 'loading' }],
  ])('keeps the usual card for %s', (_, state) => {
    Object.assign(mocks, state);
    renderCard();

    expect(screen.getByText(unknownName('github', 12))).toBeTruthy();
    expect(screen.getByRole('link', { name: editScope })).toBeTruthy();
    expect(screen.queryByText(managed)).toBeNull();
  });

  it('keeps the usual card for a connection the editor can read', () => {
    mocks.connections = [{ unique: 'github-12', name: 'Team GitHub' }];
    renderCard();

    expect(screen.getByText('Team GitHub')).toBeTruthy();
    expect(screen.getByRole('link', { name: editScope })).toBeTruthy();
    expect(screen.queryByText(managed)).toBeNull();
  });
});
