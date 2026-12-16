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
import { afterEach, describe, expect, it, vi } from 'vitest';

import { ACCESS_ROLE, type AccessRole } from '@/api/access/constants';
import type { OtelConnectionResponse } from '@/api/otel';
import { getAccessPermissions } from '@/hooks/access-permissions';
import { AccessPermissionsContext } from '@/hooks/access-permissions-context';
import { ClaudeCodeOtelPanel } from '@/routes/project/detail/claude-code-otel-panel';
import { COPY as PROJECT_COPY } from '@/routes/project/detail/constants';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { OtelAttention } from '../attention';
import { COPY } from '../constants';
import { Otel } from '../otel';

const mocks = vi.hoisted(() => ({ list: undefined as (() => Promise<unknown>) | undefined }));

vi.mock('@/api', () => {
  const pending = () => new Promise(() => undefined);
  return {
    default: {
      otel: {
        list: () => (mocks.list ? mocks.list() : pending()),
        listReplays: pending,
        listForProject: pending,
        ingestionStatus: pending,
        listSourcePreferences: pending,
        listProjects: pending,
      },
      project: { listNames: pending },
    },
  };
});

const renderAs = (role: AccessRole, url: string, page: React.ReactNode) =>
  renderWithTheme(
    <AccessPermissionsContext.Provider value={getAccessPermissions({ role })}>
      <MemoryRouter initialEntries={[url]}>{page}</MemoryRouter>
    </AccessPermissionsContext.Provider>,
  );

const button = (name: string) => screen.queryByRole('button', { name: new RegExp(name) });

afterEach(() => {
  mocks.list = undefined;
});

describe('Claude Code OTel actions', () => {
  it.each([
    [ACCESS_ROLE.VIEWER, false],
    [ACCESS_ROLE.EDITOR, true],
  ])('offers Generate and Add to a %s: %s', (role, offered) => {
    renderAs(role, '/', <Otel />);
    renderAs(role, '/', <ClaudeCodeOtelPanel projectName="mine" />);

    expect(button(COPY.generate) !== null).toBe(offered);
    expect(button(PROJECT_COPY.otel.add) !== null).toBe(offered);
  });

  it('does not open the create dialog for a Viewer who follows a link to it', () => {
    renderAs(ACCESS_ROLE.VIEWER, '/?create=true&project=mine', <Otel />);

    expect(screen.queryByRole('dialog')).toBeNull();
  });
});

describe('Claude Code OTel empty list', () => {
  const { empty, emptyReadOnly } = COPY.connections;

  it.each([
    [ACCESS_ROLE.CUSTOMER_ADMIN, empty, emptyReadOnly, COPY.description],
    [ACCESS_ROLE.EDITOR, empty, emptyReadOnly, COPY.description],
    [ACCESS_ROLE.VIEWER, emptyReadOnly, empty, COPY.descriptionReadOnly],
  ])('tells a %s only what they may do', async (role, own, other, description) => {
    mocks.list = () => Promise.resolve([]);
    renderAs(role, '/', <Otel />);

    expect(await screen.findByText(own.description)).toBeTruthy();
    expect(screen.queryByText(other.description)).toBeNull();
    expect(screen.getByText(description)).toBeTruthy();
  });
});

describe('Claude Code OTel notices', () => {
  const needsAttention = {
    connection: { id: 1, status: 'active', teamName: 'Platform' },
    credentials: [],
    projects: [],
    restartRequired: true,
    recoveryRequired: true,
    storageNeedsApplying: true,
  } as unknown as OtelConnectionResponse;

  it.each([
    [ACCESS_ROLE.CUSTOMER_ADMIN, 'admin', 'member'],
    [ACCESS_ROLE.EDITOR, 'member', 'admin'],
    [ACCESS_ROLE.VIEWER, 'member', 'admin'],
  ] as const)('tells a %s only what they may do', async (role, own, other) => {
    mocks.list = () => Promise.resolve([needsAttention]);
    renderAs(role, '/', <Otel />);
    renderAs(role, '/', <OtelAttention />);

    expect(await screen.findByText(COPY.notices.recovery[own])).toBeTruthy();
    expect(screen.getByText(COPY.notices.storage[own])).toBeTruthy();
    expect(await screen.findByText(new RegExp(COPY.attention.restartAdvice[own]))).toBeTruthy();
    expect(screen.queryByText(COPY.notices.recovery[other])).toBeNull();
    expect(screen.queryByText(COPY.notices.storage[other])).toBeNull();
    expect(screen.queryByText(new RegExp(COPY.attention.restartAdvice[other]))).toBeNull();
  });
});
