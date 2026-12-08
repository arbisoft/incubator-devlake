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
import { AxiosError, type AxiosResponse } from 'axios';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import API from '@/api';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY } from '../constants';

import { AddUserModal } from './add-user-modal';

vi.mock('antd', async (importOriginal) =>
  (await import('@/ui/__tests__/mock-message')).loadMockedMessage(importOriginal),
);

vi.mock('@/api', () => ({ default: { project: { userRole: vi.fn(), addUser: vi.fn() } } }));

const project = vi.mocked(API.project);
const BLOCKED = new AxiosError('forbidden', '403', undefined, undefined, {
  status: 403,
  data: { success: false, code: 'USER_BLOCKED', message: 'blocked' },
} as AxiosResponse);

const email = () => screen.getByRole<HTMLInputElement>('textbox', { name: new RegExp(COPY.addUser.email.label) });
const submit = () => screen.getByRole<HTMLButtonElement>('button', { name: COPY.addUser.submit });
const isOff = () => submit().getAttribute('aria-disabled') === 'true';

const setup = () => {
  const onAdded = vi.fn();
  const onClose = vi.fn();
  renderWithTheme(<AddUserModal open projectName="Payments" onClose={onClose} onAdded={onAdded} />);
  return { onAdded, onClose };
};

describe('AddUserModal', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    project.userRole.mockResolvedValue({ email: 'sara@arbisoft.com', exists: false, blocked: false });
    project.addUser.mockResolvedValue({
      mapping: { projectName: 'Payments', email: 'sara@arbisoft.com', role: 'viewer' },
      inviteQueued: true,
    });
  });

  it('keeps Add user off until the email is valid and the role is shown', async () => {
    setup();
    expect(isOff()).toBe(true);

    fireEvent.change(email(), { target: { value: 'sara@arbisoft.com' } });
    expect(isOff()).toBe(true);

    await waitFor(() => expect(isOff()).toBe(false));
  });

  it('shows the role the person already has before adding them', async () => {
    project.userRole.mockResolvedValue({ email: 'ed@arbisoft.com', exists: true, role: 'editor', blocked: false });
    setup();

    fireEvent.change(email(), { target: { value: 'ed@arbisoft.com' } });

    expect(await screen.findByText(COPY.addUser.existing('Editor'))).toBeTruthy();
  });

  it('adds the person with the name, then closes and tells the page', async () => {
    const { onAdded } = setup();
    fireEvent.change(email(), { target: { value: ' Sara@Arbisoft.com ' } });
    fireEvent.change(screen.getByRole('textbox', { name: COPY.addUser.name.label }), { target: { value: 'Sara' } });
    await screen.findByText(COPY.addUser.newPerson);

    fireEvent.click(submit());

    await waitFor(() => expect(onAdded).toHaveBeenCalled());
    expect(project.addUser).toHaveBeenCalledWith('Payments', { email: 'Sara@Arbisoft.com', name: 'Sara' });
  });

  it('refuses a blocked person and keeps Add user off', async () => {
    project.userRole.mockResolvedValue({ email: 'off@arbisoft.com', exists: true, blocked: true });
    setup();

    fireEvent.change(email(), { target: { value: 'off@arbisoft.com' } });

    expect(await screen.findByText(COPY.addUser.blocked)).toBeTruthy();
    expect(isOff()).toBe(true);
  });

  it('keeps the modal open when the server refuses the person', async () => {
    project.addUser.mockRejectedValue(BLOCKED);
    const { onAdded } = setup();
    fireEvent.change(email(), { target: { value: 'sara@arbisoft.com' } });
    await screen.findByText(COPY.addUser.newPerson);

    fireEvent.click(submit());

    await waitFor(() => expect(project.addUser).toHaveBeenCalled());
    expect(onAdded).not.toHaveBeenCalled();
  });
});
