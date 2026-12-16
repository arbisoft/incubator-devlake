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

import { act, renderHook } from '@testing-library/react';
import type { ReactNode } from 'react';
import { Provider } from 'react-redux';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import API from '@/api';
import { ACCESS_ERROR_CODE, ACCESS_ROLE } from '@/api/access/constants';
import { store } from '@/app/store';
import { addConnection, OWNER_COPY, removeConnection } from '@/features/connections';
import { getAccessPermissions } from '@/hooks/access-permissions';
import { AccessPermissionsContext } from '@/hooks/access-permissions-context';
import type { IBlueprint, IConnection } from '@/types';
import { messageMock } from '@/ui/__tests__/mock-message';

import { COPY } from './constants';
import { useConnectionActions } from './hooks';

vi.mock('@/api', () => ({ default: { blueprint: { update: vi.fn() } } }));
vi.mock('antd', async (importOriginal) =>
  (await import('@/ui/__tests__/mock-message')).withMockedMessage(await importOriginal<typeof import('antd')>()),
);

const blueprint = {
  id: 5,
  name: 'p1-blueprint',
  projectName: 'p1',
  connections: [{ pluginName: 'github', connectionId: 12, scopes: [{ scopeId: 'a' }] }],
} as unknown as IBlueprint;

const wrapper = ({ children }: { children: ReactNode }) => (
  <Provider store={store}>
    <AccessPermissionsContext.Provider value={getAccessPermissions({ role: ACCESS_ROLE.EDITOR })}>
      <MemoryRouter>{children}</MemoryRouter>
    </AccessPermissionsContext.Provider>
  </Provider>
);

const setup = () =>
  renderHook(
    () =>
      useConnectionActions({
        blueprint,
        pname: 'p1',
        ref: { plugin: 'github', connectionId: 12 },
        connectionName: 'GitHub',
        routes: { status: '/status', configuration: '/configuration', connection: '/connection' },
        onChanged: vi.fn(),
      }),
    { wrapper },
  );

describe('useConnectionActions', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  afterEach(() => {
    store.dispatch(removeConnection.fulfilled('github-12', 'request', { plugin: 'github', connectionId: 12 }));
  });

  it.each([
    ['a data scope the project may not add', 403, ACCESS_ERROR_CODE.CONNECTION_NOT_IN_PROJECT, OWNER_COPY.notInProject],
    [
      'a data scope that another project collects',
      403,
      ACCESS_ERROR_CODE.SCOPE_IN_OTHER_PROJECT,
      OWNER_COPY.scopeTaken,
    ],
    ['an old copy of the blueprint', 409, undefined, OWNER_COPY.blueprintChanged],
  ])('explains %s', async (_, status, code, text) => {
    vi.mocked(API.blueprint.update).mockRejectedValue({ response: { status, data: { code } } });
    const { result } = setup();

    await act(async () => result.current.changeScopes(['a', 'b']));

    expect(messageMock.error).toHaveBeenCalledWith(text);
  });

  it.each([
    ['would add a connection again', 403, ACCESS_ERROR_CODE.CONNECTION_NOT_IN_PROJECT],
    ['is refused', 409, undefined],
  ])('asks for a reload when a removal from an old copy of the blueprint %s', async (_, status, code) => {
    vi.mocked(API.blueprint.update).mockRejectedValue({ response: { status, data: { code } } });
    const { result } = setup();

    act(() => result.current.requestRemove());
    await act(async () => result.current.followUpProps.removeProps.onConfirm());

    expect(messageMock.error).toHaveBeenCalledWith(OWNER_COPY.blueprintChanged);
  });

  it.each([
    ['another project owns', 'p2', true],
    ['the project owns', 'p1', false],
  ])('warns before an editor removes a connection that %s: %s', (_, ownerProject, isWarned) => {
    const connection = { unique: 'github-12', plugin: 'github', id: 12, ownerProject } as IConnection;
    store.dispatch(addConnection.fulfilled(connection, 'request', { plugin: 'github' }));
    const { result } = setup();

    act(() => result.current.requestRemove());

    const { description } = result.current.followUpProps.removeProps;
    expect(String(description).includes(COPY.remove.adminOnlyReturn)).toBe(isWarned);
  });
});
