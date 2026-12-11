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

import { ACCESS_ROLE, type AccessRole } from '@/api/access/constants';
import { getAccessPermissions } from '@/hooks/access-permissions';
import { AccessPermissionsContext } from '@/hooks/access-permissions-context';
import { ClaudeCodeOtelPanel } from '@/routes/project/detail/claude-code-otel-panel';
import { COPY as PROJECT_COPY } from '@/routes/project/detail/constants';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY } from '../constants';
import { Otel } from '../otel';

vi.mock('@/api', () => {
  const pending = () => new Promise(() => undefined);
  return {
    default: {
      otel: {
        list: pending,
        listForProject: pending,
        ingestionStatus: pending,
        listSourcePreferences: pending,
        listProjects: pending,
      },
      project: { list: pending },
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
