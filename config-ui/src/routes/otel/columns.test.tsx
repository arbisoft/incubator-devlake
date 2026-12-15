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
import { describe, expect, it, vi } from 'vitest';

import { OTEL_STATUS, type OtelConnectionResponse } from '@/api/otel';
import { DataTable, EMPTY_STATE_SIZE } from '@/ui';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { getConnectionColumns } from './columns';
import { COPY, LIFECYCLE_ACTION } from './constants';
import { REPLAY_COPY } from './replay-constants';

const revoked: OtelConnectionResponse = {
  connection: {
    id: 7,
    name: 'claude-platform',
    teamName: 'Platform',
    teamSlug: 'platform',
    collectorEndpoint: 'https://collector.example.com',
    protocol: 'http',
    status: OTEL_STATUS.REVOKED,
    organizationId: null,
    revokedAt: '2026-10-10T08:00:00Z',
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-10-10T08:00:00Z',
  },
  credentials: [],
  restartRequired: false,
  recoveryRequired: false,
  storageNeedsApplying: false,
  projects: [],
};

const OLD_ORGANIZATION = '5820749f-066d-40bf-889f-7014fd3b8696';
const NEW_ORGANIZATION = 'f5e0fe16-567c-4fac-b41a-40cfff5407e3';

const boundTo = (organizationId: string): OtelConnectionResponse => ({
  ...revoked,
  connection: { ...revoked.connection, organizationId },
});

const table = (row: OtelConnectionResponse, onRebind = vi.fn(), canManage = true) => (
  <DataTable
    rowKey={({ connection }) => connection.id}
    ariaLabel={COPY.connections.tableLabel}
    loading={false}
    columns={getConnectionColumns({
      onManageProjects: vi.fn(),
      canManage,
      onRebind,
      onAction: vi.fn(),
      onActionButtonRef: vi.fn(),
    })}
    dataSource={[row]}
    empty={{ ...COPY.connections.empty, size: EMPTY_STATE_SIZE.SECTION }}
  />
);

describe('getConnectionColumns', () => {
  it('labels the organization cell with the current organization after a rebind', () => {
    const { rerender } = renderWithTheme(table(boundTo(OLD_ORGANIZATION)));

    rerender(table(boundTo(NEW_ORGANIZATION)));

    expect(screen.queryByLabelText(OLD_ORGANIZATION)).toBeNull();
    expect(screen.getByText(NEW_ORGANIZATION)).toBeTruthy();
  });

  it.each([
    [undefined, false],
    [0, false],
    [1, true],
  ])('with one visible project and %s hidden, marks the connection as shared: %s', (otherProjects, shared) => {
    renderWithTheme(table({ ...revoked, projects: [{ name: 'mine' }], otherProjects }, vi.fn(), false));

    expect(screen.getByText('mine')).toBeTruthy();
    expect(screen.queryByText(COPY.placement.shared) !== null).toBe(shared);
  });

  it('keeps Change organization enabled for a revoked connection', () => {
    const onRebind = vi.fn();
    renderWithTheme(table(revoked, onRebind));

    const rebind = screen.getByRole('button', { name: REPLAY_COPY.rebindAction('Platform') });
    expect(rebind).toHaveProperty('disabled', false);
    fireEvent.click(rebind);
    expect(onRebind).toHaveBeenCalledWith(revoked);
  });

  it('shows the row actions only to someone who may manage connections', () => {
    const names = [
      COPY.actions[LIFECYCLE_ACTION.ROTATE]('Platform'),
      COPY.actions[LIFECYCLE_ACTION.APPLY]('Platform'),
      COPY.actions[LIFECYCLE_ACTION.FINALIZE]('Platform'),
      REPLAY_COPY.rebindAction('Platform'),
      COPY.actions[LIFECYCLE_ACTION.REVOKE]('Platform'),
      COPY.actions[LIFECYCLE_ACTION.HIDE]('Platform'),
    ];

    const { rerender } = renderWithTheme(table(revoked, vi.fn(), false));
    names.forEach((name) => expect(screen.queryByRole('button', { name })).toBeNull());

    rerender(table(revoked, vi.fn(), true));
    names.forEach((name) => expect(screen.getByRole('button', { name })).toBeTruthy());
  });
});
