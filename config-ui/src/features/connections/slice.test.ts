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
import { configureStore } from '@reduxjs/toolkit';
import { afterEach, describe, expect, it, vi } from 'vitest';

import API from '@/api';
import { ACCESS_ERROR_CODE } from '@/api/access/constants';
import { IConnectionStatus, type IConnection } from '@/types';

import { HEALTH_FAILURE_REASON } from './constants';
import {
  addConnection,
  addWebhook,
  checkConnectionHealth,
  connectionsSlice,
  removeConnection,
  testConnection,
  updateConnection,
  updateWebhook,
} from './slice';
import type { ConnectionHealthEntry } from './types';
import { getErrorResponse } from './utils';

vi.mock('@/api', () => ({
  default: {
    connection: { create: vi.fn(), update: vi.fn() },
    plugin: { webhook: { create: vi.fn(), update: vi.fn() } },
  },
}));

const createMock = vi.mocked(API.connection.create);
const updateMock = vi.mocked(API.connection.update);
const CONFLICT = 409;
const SERVER_MESSAGE = 'connection name already exists';
const createPayload = { plugin: 'github', name: 'gh', endpoint: 'https://api.github.com' };
const updatePayload = { ...createPayload, connectionId: 1 };
const axiosConflict = { response: { status: CONFLICT, data: { message: SERVER_MESSAGE } } };
const makeStore = () => configureStore({ reducer: connectionsSlice.reducer });
const caughtFrom = async (run: () => Promise<unknown>) => {
  try {
    await run();
  } catch (err) {
    return err;
  }
  return undefined;
};

const NOW = 1_700_000_000_000;
const UNIQUE = 'github-1';
const REQUEST_ID = 'request';

const connection = { unique: UNIQUE, plugin: 'github', id: 1, status: IConnectionStatus.IDLE } as IConnection;
const online: ConnectionHealthEntry = { status: IConnectionStatus.ONLINE, testedAt: NOW };
const offline: ConnectionHealthEntry = {
  status: IConnectionStatus.OFFLINE,
  reason: HEALTH_FAILURE_REASON.CREDENTIALS,
  message: 'bad token',
  testedAt: NOW,
};

const initial = () => ({
  ...connectionsSlice.getInitialState(),
  connections: [connection],
});

const reduce = (state: ReturnType<typeof initial>, action: Parameters<typeof connectionsSlice.reducer>[1]) =>
  connectionsSlice.reducer(state, action);

describe('connections health state', () => {
  it('records a background probe without touching the connection status', () => {
    const next = reduce(
      initial(),
      checkConnectionHealth.fulfilled({ unique: UNIQUE, health: offline }, REQUEST_ID, connection),
    );
    expect(next.health[UNIQUE]).toEqual(offline);
    expect(next.connections[0].status).toBe(IConnectionStatus.IDLE);
  });

  it('records a user-initiated pass next to its status', () => {
    const next = reduce(
      initial(),
      testConnection.fulfilled(
        { unique: UNIQUE, status: IConnectionStatus.ONLINE, health: online },
        REQUEST_ID,
        connection,
      ),
    );
    expect(next.health[UNIQUE]).toEqual(online);
    expect(next.connections[0].status).toBe(IConnectionStatus.ONLINE);
  });

  it('records a user-initiated failure next to its status', () => {
    const next = reduce(
      initial(),
      testConnection.rejected(null, REQUEST_ID, connection, { unique: UNIQUE, health: offline }),
    );
    expect(next.health[UNIQUE]).toEqual(offline);
    expect(next.connections[0].status).toBe(IConnectionStatus.OFFLINE);
  });

  it('keeps working when a failure carries no health', () => {
    const next = reduce(initial(), testConnection.rejected(null, REQUEST_ID, connection));
    expect(next.health).toEqual({});
    expect(next.connections[0].status).toBe(IConnectionStatus.OFFLINE);
  });

  it('forgets the health of a removed connection', () => {
    const state = { ...initial(), health: { [UNIQUE]: online } };
    expect(
      reduce(state, removeConnection.fulfilled(UNIQUE, REQUEST_ID, { plugin: 'github', connectionId: 1 })).health,
    ).toEqual({});
  });

  it('forgets the health of an edited connection so it is tested again', () => {
    const state = { ...initial(), health: { [UNIQUE]: online } };
    const edited = { ...connection, name: 'renamed' };
    const next = reduce(state, updateConnection.fulfilled(edited, REQUEST_ID, { plugin: 'github', connectionId: 1 }));
    expect(next.health).toEqual({});
  });
});

describe('the owner project of a saved connection', () => {
  it.each([
    ['changes with the save', { projectName: 'p2' }, 'p2'],
    ['goes away with the save', { projectName: '' }, ''],
    ['stays when the save does not name one', {}, 'p1'],
  ])('%s', (_, sent, ownerProject) => {
    const state = { ...initial(), connections: [{ ...connection, ownerProject: 'p1' }] };
    const next = reduce(
      state,
      updateConnection.fulfilled(connection, REQUEST_ID, { plugin: 'github', connectionId: 1, ...sent }),
    );
    expect(next.connections[0].ownerProject).toBe(ownerProject);
  });
});

describe('connection save failures', () => {
  afterEach(() => vi.clearAllMocks());

  it('keeps the server response when creating a connection fails', async () => {
    createMock.mockRejectedValue(axiosConflict);
    const caught = await caughtFrom(() => makeStore().dispatch(addConnection(createPayload)).unwrap());
    expect(getErrorResponse(caught)?.status).toBe(CONFLICT);
    expect(getErrorResponse(caught)?.data.message).toBe(SERVER_MESSAGE);
  });

  it('keeps the server response when updating a connection fails', async () => {
    updateMock.mockRejectedValue(axiosConflict);
    const caught = await caughtFrom(() => makeStore().dispatch(updateConnection(updatePayload)).unwrap());
    expect(getErrorResponse(caught)?.status).toBe(CONFLICT);
    expect(getErrorResponse(caught)?.data.message).toBe(SERVER_MESSAGE);
  });

  it.each([
    [
      'added',
      API.plugin.webhook.create,
      () =>
        makeStore()
          .dispatch(addWebhook({ name: 'w' }))
          .unwrap(),
    ],
    [
      'renamed',
      API.plugin.webhook.update,
      () =>
        makeStore()
          .dispatch(updateWebhook({ id: 1, name: 'w' }))
          .unwrap(),
    ],
  ])("keeps the server's answer when a webhook can't be %s", async (_, request, save) => {
    vi.mocked(request).mockRejectedValue({
      response: { status: 400, data: { code: ACCESS_ERROR_CODE.WEBHOOK_NAME_RESERVED } },
    });
    const caught = await caughtFrom(save);
    expect(getErrorResponse(caught)?.data.code).toBe(ACCESS_ERROR_CODE.WEBHOOK_NAME_RESERVED);
  });

  it('still rejects without a response when the failure has none', async () => {
    createMock.mockRejectedValue(new Error('network down'));
    const caught = await caughtFrom(() => makeStore().dispatch(addConnection(createPayload)).unwrap());
    expect(caught).toBeDefined();
    expect(getErrorResponse(caught)).toBeUndefined();
  });
});

describe('connection owner project', () => {
  afterEach(() => vi.clearAllMocks());

  const saved = { id: 1, name: 'gh', endpoint: 'https://api.github.com', proxy: '' };
  const ownerOf = (store: ReturnType<typeof makeStore>) => store.getState().connections[0].ownerProject;

  it('keeps the project a connection was created for, though the answer does not name it', async () => {
    createMock.mockResolvedValue(saved);
    const store = makeStore();

    await store.dispatch(addConnection({ ...createPayload, projectName: 'p1' } as Parameters<typeof addConnection>[0]));

    expect(ownerOf(store)).toBe('p1');
  });

  it('keeps the owner when the connection is edited', async () => {
    createMock.mockResolvedValue(saved);
    updateMock.mockResolvedValue({ ...saved, name: 'renamed' });
    const store = makeStore();
    await store.dispatch(addConnection({ ...createPayload, projectName: 'p1' } as Parameters<typeof addConnection>[0]));

    await store.dispatch(updateConnection(updatePayload));

    expect(ownerOf(store)).toBe('p1');
  });

  it('keeps the shared mark when the connection is edited', async () => {
    updateMock.mockResolvedValue({ ...saved, name: 'renamed' });
    const store = configureStore({
      reducer: connectionsSlice.reducer,
      preloadedState: { ...initial(), connections: [{ ...connection, shared: true }] },
    });

    await store.dispatch(updateConnection(updatePayload));

    expect(store.getState().connections[0]).toMatchObject({ shared: true, name: 'renamed' });
  });
});
