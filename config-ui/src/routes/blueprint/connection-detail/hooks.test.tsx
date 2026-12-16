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
import { beforeEach, describe, expect, it, vi } from 'vitest';

import API from '@/api';
import { ACCESS_ERROR_CODE } from '@/api/access';
import { store } from '@/app/store';
import { OWNER_COPY } from '@/features/connections';
import type { IBlueprint } from '@/types';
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
  connections: [{ pluginName: 'github', connectionId: 12, scopes: [{ scopeId: 'a' }] }],
} as unknown as IBlueprint;

const wrapper = ({ children }: { children: ReactNode }) => (
  <Provider store={store}>
    <MemoryRouter>{children}</MemoryRouter>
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

  it('explains a data scope the project may not add', async () => {
    vi.mocked(API.blueprint.update).mockRejectedValue({
      response: { status: 403, data: { code: ACCESS_ERROR_CODE.CONNECTION_NOT_IN_PROJECT } },
    });
    const { result } = setup();

    await act(async () => result.current.changeScopes(['a', 'b']));

    expect(messageMock.error).toHaveBeenCalledWith(OWNER_COPY.notInProject);
  });

  it('explains a data scope that another project collects', async () => {
    vi.mocked(API.blueprint.update).mockRejectedValue({
      response: { status: 403, data: { code: ACCESS_ERROR_CODE.SCOPE_IN_OTHER_PROJECT } },
    });
    const { result } = setup();

    await act(async () => result.current.changeScopes(['a', 'b']));

    expect(messageMock.error).toHaveBeenCalledWith(OWNER_COPY.scopeTaken);
  });

  it('asks for a reload when the connection is removed from an old copy of the blueprint', async () => {
    vi.mocked(API.blueprint.update).mockRejectedValue({
      response: { status: 403, data: { code: ACCESS_ERROR_CODE.CONNECTION_NOT_IN_PROJECT } },
    });
    const { result } = setup();

    act(() => result.current.requestRemove());
    await act(async () => result.current.removeProps.onConfirm());

    expect(messageMock.error).toHaveBeenCalledWith(COPY.errors.stale);
  });
});
