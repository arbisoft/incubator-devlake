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
import { ACCESS_ERROR_CODE } from '@/api/access/constants';
import { OWNER_COPY } from '@/features/connections/constants';
import { COPY as PROJECT_FIELD_COPY } from '@/plugins/components/owner-field/constants';
import { messageMock } from '@/ui/__tests__/mock-message';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY, ERROR_MAP } from '../constants';

import { CreateDialog } from './create-dialog';

const mocks = vi.hoisted(() => ({
  addWebhook: vi.fn((payload: { name: string; projectName?: string }) => payload),
  isAdmin: false,
  rejection: new Error('stop after the request') as unknown,
}));

vi.mock('@/api', () => ({ default: { project: { listNames: vi.fn() }, connectionOwner: {} } }));
vi.mock('@/features', () => ({ addWebhook: mocks.addWebhook }));
vi.mock('@/hooks', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/hooks')>()),
  useAppDispatch: () => () => ({ unwrap: () => Promise.reject(mocks.rejection) }),
  useAccessPermissions: () => ({ isAdmin: mocks.isAdmin, canWrite: true, canDelete: false }),
}));
vi.mock('react-router-dom', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react-router-dom')>()),
  useSearchParams: () => [new URLSearchParams(), vi.fn()],
}));
vi.mock('antd', async (importOriginal) =>
  (await import('@/ui/__tests__/mock-message')).withMockedMessage(await importOriginal<typeof import('antd')>()),
);

const listProjects = vi.mocked(API.project.listNames);

const submit = async () => {
  fireEvent.change(screen.getByRole('textbox'), { target: { value: 'deploys' } });
  const button = screen.getByRole('button', { name: COPY.create.submit });
  await waitFor(() => expect(button.getAttribute('aria-disabled')).not.toBe('true'));
  fireEvent.click(button);
  await waitFor(() => expect(mocks.addWebhook).toHaveBeenCalledOnce());
};

describe('CreateDialog owner project', () => {
  beforeEach(() => {
    mocks.addWebhook.mockClear();
    mocks.rejection = new Error('stop after the request');
    listProjects.mockReset().mockResolvedValue(['alpha']);
  });

  it.each([
    ['the name is reserved', 400, ACCESS_ERROR_CODE.WEBHOOK_NAME_RESERVED],
    ['the project has a webhook already', 403, ACCESS_ERROR_CODE.WEBHOOK_LIMIT],
  ])('says that %s and stays open', async (_, status, code) => {
    mocks.rejection = { response: { status, data: { code } } };
    const onCancel = vi.fn();
    renderWithTheme(<CreateDialog open projectName="beta" onCancel={onCancel} />);

    await submit();

    await waitFor(() => expect(messageMock.error).toHaveBeenCalledWith(ERROR_MAP[code]));
    expect(onCancel).not.toHaveBeenCalled();
  });

  it('creates the webhook for the project it was opened from', async () => {
    renderWithTheme(<CreateDialog open projectName="beta" onCancel={vi.fn()} />);

    await submit();

    expect(mocks.addWebhook).toHaveBeenCalledWith({ name: 'deploys', projectName: 'beta' });
    expect(screen.queryByRole('combobox')).toBeNull();
    expect(listProjects).not.toHaveBeenCalled();
  });

  it('loads no projects while it is closed', async () => {
    const { rerender } = renderWithTheme(<CreateDialog open={false} onCancel={vi.fn()} />);
    // longer than a request waits before it is sent
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(listProjects).not.toHaveBeenCalled();

    rerender(<CreateDialog open onCancel={vi.fn()} />);
    await waitFor(() => expect(listProjects).toHaveBeenCalledOnce());
  });

  it('says that a project is missing once a name is typed', async () => {
    listProjects.mockResolvedValue(['alpha', 'beta']);
    renderWithTheme(<CreateDialog open onCancel={vi.fn()} />);
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'deploys' } });
    await waitFor(() => expect(screen.getByRole('combobox').closest('.ant-select-loading')).toBeNull());

    fireEvent.mouseEnter(screen.getByRole('button', { name: COPY.create.submit }));

    expect((await screen.findByRole('tooltip')).textContent).toBe(OWNER_COPY.required);
  });

  it('asks for the project when it has none', async () => {
    renderWithTheme(<CreateDialog open onCancel={vi.fn()} />);

    await submit();

    expect(mocks.addWebhook).toHaveBeenCalledWith({ name: 'deploys', projectName: 'alpha' });
  });
});

describe('CreateDialog for someone in no project', () => {
  beforeEach(() => {
    mocks.addWebhook.mockClear();
    mocks.isAdmin = false;
    listProjects.mockReset().mockResolvedValue([]);
  });

  const note = () => screen.queryByText(OWNER_COPY.noProject);
  const submitButton = () => screen.getByRole('button', { name: COPY.create.submit });
  const open = (projectName?: string) =>
    renderWithTheme(<CreateDialog open projectName={projectName} onCancel={vi.fn()} />);
  const typeName = () => fireEvent.change(screen.getByRole('textbox'), { target: { value: 'deploys' } });

  it('says why a non-admin cannot submit, and sends nothing', async () => {
    open();
    typeName();

    expect(await screen.findByText(OWNER_COPY.noProject)).toBeTruthy();
    expect(screen.queryByRole('combobox')).toBeNull();
    expect(submitButton().getAttribute('aria-disabled')).toBe('true');
    fireEvent.click(submitButton());
    expect(mocks.addWebhook).not.toHaveBeenCalled();

    fireEvent.mouseEnter(submitButton());
    expect((await screen.findByRole('tooltip')).textContent).toBe(OWNER_COPY.noProject);
  });

  it('shows the select to a non-admin who is in a project', async () => {
    listProjects.mockResolvedValue(['alpha']);
    open();
    typeName();

    await waitFor(() => expect(submitButton().getAttribute('aria-disabled')).not.toBe('true'));
    expect(screen.getByRole('combobox')).toBeTruthy();
    expect(note()).toBeNull();
  });

  it('says nothing when opened from a project page', () => {
    open('beta');

    expect(screen.queryByRole('combobox')).toBeNull();
    expect(note()).toBeNull();
  });

  it('says nothing to an admin', async () => {
    mocks.isAdmin = true;
    open();
    typeName();

    await waitFor(() => expect(listProjects).toHaveBeenCalled());
    expect(screen.getByRole('combobox')).toBeTruthy();
    expect(note()).toBeNull();
  });

  it('says nothing while the projects load', async () => {
    listProjects.mockReturnValue(new Promise(() => {}));
    open();

    await waitFor(() => expect(listProjects).toHaveBeenCalled());
    expect(screen.getByRole('combobox')).toBeTruthy();
    expect(note()).toBeNull();
  });

  it('reports a failed project load instead', async () => {
    listProjects.mockRejectedValue(new Error('refused'));
    open();

    expect(await screen.findByText(PROJECT_FIELD_COPY.failed)).toBeTruthy();
    expect(note()).toBeNull();
  });
});
