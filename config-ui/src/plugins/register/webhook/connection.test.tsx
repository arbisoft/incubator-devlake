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

import { act, fireEvent, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { WebHookConnection } from './connection';
import { COPY } from './constants';

const WEBHOOK = { id: 3, name: 'deploys' };

vi.mock('@/features/connections', () => ({ selectWebhooks: () => [WEBHOOK] }));

vi.mock('@/hooks', () => ({
  useAccessPermissions: () => ({ canWrite: true, canDelete: true }),
  useAppSelector: (selector: () => unknown) => selector(),
}));

vi.mock('./components', async () => ({
  ...(await vi.importActual<typeof import('./components/detach-dialog')>('./components/detach-dialog')),
  CreateDialog: () => null,
  DeleteDialog: ({ open }: { open: boolean }) => open && <div data-testid="delete-dialog" />,
  EditDialog: ({ open }: { open: boolean }) => open && <div data-testid="edit-dialog" />,
  ViewDialog: ({ open }: { open: boolean }) => open && <div data-testid="view-dialog" />,
}));

const detach = COPY.actions.detach(WEBHOOK.name);

describe('WebHookConnection', () => {
  it('asks before it detaches a webhook', async () => {
    const onDetach = vi.fn().mockResolvedValue(true);
    renderWithTheme(<WebHookConnection onDetach={onDetach} />);

    fireEvent.click(screen.getByRole('button', { name: detach }));
    expect(screen.getByText(COPY.detach.title(WEBHOOK.name))).toBeTruthy();
    expect(onDetach).not.toHaveBeenCalled();

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: COPY.detach.confirm }));
    });
    expect(onDetach).toHaveBeenCalledWith(WEBHOOK);
  });

  it.each([
    [COPY.actions.view, 'view-dialog'],
    [COPY.actions.edit, 'edit-dialog'],
    [COPY.actions.remove, 'delete-dialog'],
  ])('opens only its own dialog for %s', (action, testId) => {
    renderWithTheme(<WebHookConnection />);

    fireEvent.click(screen.getByRole('button', { name: action(WEBHOOK.name) }));

    const shown = ['view-dialog', 'edit-dialog', 'delete-dialog'].filter((id) => screen.queryByTestId(id) !== null);
    expect(shown).toEqual([testId]);
  });

  it('disables Detach while the project is being updated', () => {
    renderWithTheme(<WebHookConnection onDetach={vi.fn()} detaching />);

    expect(screen.getByRole<HTMLButtonElement>('button', { name: detach }).disabled).toBe(true);
  });
});
