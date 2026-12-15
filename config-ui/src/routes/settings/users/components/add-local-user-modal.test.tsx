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
import { beforeEach, describe, expect, it, vi } from 'vitest';

import API from '@/api';
import { ACCESS_ROLE } from '@/api/access';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY } from '../../constants';

import { AddLocalUserModal } from './add-local-user-modal';

vi.mock('@/api', () => ({ default: { access: { createLocalUser: vi.fn() } } }));

const createLocalUser = vi.mocked(API.access.createLocalUser);
const copy = COPY.modals.addLocalUser;
const ARIA_DISABLED = 'aria-disabled';

const setup = () => {
  const props = { open: true, onClose: vi.fn(), onCreated: vi.fn() };
  renderWithTheme(<AddLocalUserModal {...props} />);
  return props;
};

const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(new RegExp(`^${label}`)), { target: { value } });

const submit = () => screen.getByRole('button', { name: copy.submit });

describe('AddLocalUserModal', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('asks an editor for an email, which gives them their projects', async () => {
    createLocalUser.mockResolvedValue({
      user: { id: 1 },
      loginName: 'alice',
      temporaryPassword: 'x',
    } as unknown as Awaited<ReturnType<typeof API.access.createLocalUser>>);
    const props = setup();

    type(COPY.modals.username.label, 'alice');
    expect(submit().getAttribute(ARIA_DISABLED)).toBe('true');

    type(COPY.modals.addUser.email.label, 'not-an-email');
    expect(await screen.findByText(COPY.modals.addUser.invalidEmail)).toBeTruthy();
    expect(submit().getAttribute(ARIA_DISABLED)).toBe('true');

    type(COPY.modals.addUser.email.label, ' Alice@Example.COM ');
    expect(submit().getAttribute(ARIA_DISABLED)).toBe('false');
    fireEvent.click(submit());

    await waitFor(() => expect(props.onCreated).toHaveBeenCalled());
    expect(createLocalUser).toHaveBeenCalledWith({
      loginName: 'alice',
      displayName: '',
      email: 'alice@example.com',
      role: ACCESS_ROLE.EDITOR,
    });
  });

  it('says in the Create tooltip that an editor or viewer needs an email', async () => {
    setup();

    type(COPY.modals.username.label, 'alice');
    fireEvent.mouseEnter(submit());

    const tooltip = await screen.findByRole('tooltip');
    expect(tooltip.textContent).toBe(copy.disabledReason);
    expect(copy.disabledReason).toMatch(/email/);
  });
});
