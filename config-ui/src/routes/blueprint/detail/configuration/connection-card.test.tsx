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
import { describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { ConnectionCard } from './connection-card';
import { COPY } from './constants';

const mocks = vi.hoisted(() => ({ connections: [] as { unique: string; name: string }[] }));

vi.mock('@/hooks', () => ({
  useAppSelector: (selector: (state: unknown) => unknown) =>
    selector({ connections: { connections: mocks.connections } }),
}));

const { editScope, scopeCount, unknownName } = COPY.connections;

describe('ConnectionCard', () => {
  it.each([
    ['its name', [{ unique: 'github-12', name: 'Team GitHub' }], 'Team GitHub'],
    ['its plugin and id when the list does not have it', [], unknownName('GitHub', 12)],
  ])('names a connection by %s and links to its page', (_, connections, name) => {
    mocks.connections = connections;
    renderWithTheme(
      <MemoryRouter>
        <ConnectionCard key="github-12" plugin="github" connectionId={12} scopeCount={2} href="/detail" />
      </MemoryRouter>,
    );

    expect(screen.getByText(name)).toBeTruthy();
    expect(screen.getByText(scopeCount(2))).toBeTruthy();
    expect(screen.getByRole('link', { name: editScope }).getAttribute('href')).toBe('/detail');
  });
});
