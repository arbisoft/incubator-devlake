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

import { COPY as PROJECT_FIELD_COPY } from '@/components/project-field/constants';
import { OWNER_COPY } from '@/features/connections/constants';
import { messageMock } from '@/ui/__tests__/mock-message';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import {
  get,
  getOwner,
  listProjects,
  mocks,
  resetConnectionFormMocks,
  setProjects,
  updateOwner,
} from './__tests__/connection-form.test-utils';
import { COPY } from './constants';

const { ConnectionForm } = await import('./connection-form');

const { label, noOwner } = OWNER_COPY;

const save = () => screen.getByRole<HTMLButtonElement>('button', { name: /Save Connection$/ });
const field = (name: string) => screen.queryByRole('combobox', { name: new RegExp(`^${name}`) });

const choose = async (name: string, option: string) => {
  await waitFor(() => expect(field(name)?.hasAttribute('disabled')).toBe(false));
  fireEvent.mouseDown(field(name) as HTMLElement);
  fireEvent.click(await screen.findByTitle(option));
};

const create = async () => {
  renderWithTheme(<ConnectionForm plugin="gitlab" />);
  await waitFor(() => expect(listProjects).toHaveBeenCalled());
};

const edit = async (onSuccess = vi.fn()) => {
  get.mockResolvedValue({ id: 7, name: mocks.savedName, endpoint: mocks.savedEndpoint });
  renderWithTheme(<ConnectionForm plugin="gitlab" connectionId={7} onSuccess={onSuccess} />);
  await waitFor(() => expect(save().disabled).toBe(false));
  return onSuccess;
};

const savedPayload = async () => {
  await waitFor(() => expect(save().disabled).toBe(false));
  fireEvent.click(save());
  await waitFor(() => expect(mocks.addConnection).toHaveBeenCalledOnce());
  return mocks.addConnection.mock.calls[0][0];
};

describe('ConnectionForm owner project', () => {
  beforeEach(() => {
    resetConnectionFormMocks();
    mocks.save.mockResolvedValue({ id: 7 });
  });

  it('makes a non-admin choose a project before saving', async () => {
    mocks.isAdmin = false;
    await create();

    expect(save().disabled).toBe(true);
    await choose(label.member, 'beta');

    expect(await savedPayload()).toMatchObject({ projectName: 'beta' });
  });

  it('fills in the project named by the query parameter', async () => {
    mocks.isAdmin = false;
    mocks.search = '?project=beta';
    await create();

    expect(await savedPayload()).toMatchObject({ projectName: 'beta' });
  });

  it("fills in a non-admin's only project", async () => {
    mocks.isAdmin = false;
    setProjects('alpha');
    await create();

    expect(await savedPayload()).toMatchObject({ projectName: 'alpha' });
  });

  it('lets an admin create a connection with no owner', async () => {
    setProjects('alpha');
    await create();

    expect(field(label.admin)).toBeTruthy();
    expect(screen.getByTitle(noOwner)).toBeTruthy();
    expect(await savedPayload()).not.toHaveProperty('projectName');
  });

  it('hides the field from a non-admin who edits', async () => {
    mocks.isAdmin = false;
    await edit();

    expect(field(label.member)).toBeNull();
    expect(getOwner).not.toHaveBeenCalled();
  });

  it('has no field for claude_otel', () => {
    renderWithTheme(<ConnectionForm plugin="claude_otel" />);

    expect(field(label.admin)).toBeNull();
  });

  it('saves the owner an admin changes, after the connection', async () => {
    const onSuccess = await edit();
    await choose(label.admin, 'beta');

    fireEvent.click(save());

    await waitFor(() => expect(onSuccess).toHaveBeenCalledWith(7));
    expect(updateOwner).toHaveBeenCalledWith('gitlab', 7, 'beta');
    expect(mocks.updateConnection.mock.calls[0][0]).not.toHaveProperty('projectName');
  });

  it('leaves the owner alone when the admin does not change it', async () => {
    const onSuccess = await edit();

    fireEvent.click(save());

    await waitFor(() => expect(onSuccess).toHaveBeenCalledWith(7));
    expect(updateOwner).not.toHaveBeenCalled();
  });

  it('stays open and says so when the owner could not be changed', async () => {
    updateOwner.mockRejectedValue(new Error('refused'));
    const onSuccess = await edit();
    await choose(label.admin, noOwner);

    fireEvent.click(save());

    await waitFor(() => expect(messageMock.error).toHaveBeenCalledWith(OWNER_COPY.updateFailed));
    expect(updateOwner).toHaveBeenCalledWith('gitlab', 7, '');
    expect(onSuccess).not.toHaveBeenCalled();
    expect(screen.queryByText(COPY.details.failed)).toBeNull();
  });
});

describe('ConnectionForm for someone in no project', () => {
  beforeEach(() => {
    resetConnectionFormMocks();
    mocks.isAdmin = false;
    setProjects();
  });

  const note = () => screen.queryByText(OWNER_COPY.noProject);

  it('says why a non-admin cannot save', async () => {
    renderWithTheme(<ConnectionForm plugin="gitlab" />);

    expect(await screen.findByText(OWNER_COPY.noProject)).toBeTruthy();
    expect(field(label.member)).toBeNull();
    expect(save().getAttribute('aria-disabled')).toBe('true');
    fireEvent.click(save());
    expect(mocks.addConnection).not.toHaveBeenCalled();

    fireEvent.focus(save());
    expect((await screen.findByRole('tooltip')).textContent).toBe(OWNER_COPY.noProject);
  });

  it('shows the field to a non-admin who is in a project', async () => {
    setProjects('alpha', 'beta');
    await create();

    await waitFor(() => expect(field(label.member)?.hasAttribute('disabled')).toBe(false));
    expect(note()).toBeNull();
  });

  it('says nothing while the projects load', async () => {
    listProjects.mockReturnValue(new Promise(() => {}));
    await create();

    expect(field(label.member)).toBeTruthy();
    expect(note()).toBeNull();
  });

  it('reports a failed project load instead', async () => {
    listProjects.mockRejectedValue(new Error('refused'));
    await create();

    expect(await screen.findByText(PROJECT_FIELD_COPY.failed)).toBeTruthy();
    expect(note()).toBeNull();
  });

  it('says nothing to an admin', async () => {
    mocks.isAdmin = true;
    await create();

    await waitFor(() => expect(save().disabled).toBe(false));
    expect(note()).toBeNull();
  });

  it('says nothing when a connection is edited', async () => {
    await edit();

    expect(note()).toBeNull();
  });
});
