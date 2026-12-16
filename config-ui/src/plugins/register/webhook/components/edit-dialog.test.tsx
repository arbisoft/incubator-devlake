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
import { describe, expect, it, vi } from 'vitest';

import { ACCESS_ERROR_CODE } from '@/api/access/constants';
import type { IWebhook } from '@/types';
import { messageMock } from '@/ui/__tests__/mock-message';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY, ERROR_MAP } from '../constants';

import { EditDialog } from './edit-dialog';

const mocks = vi.hoisted(() => ({ updateWebhook: vi.fn((payload: { id: ID; name: string }) => payload) }));

vi.mock('@/features', () => ({ updateWebhook: mocks.updateWebhook }));
vi.mock('@/hooks', () => ({
  useAppDispatch: () => () => ({
    unwrap: () =>
      Promise.reject({ response: { status: 400, data: { code: ACCESS_ERROR_CODE.WEBHOOK_NAME_RESERVED } } }),
  }),
}));
vi.mock('antd', async (importOriginal) =>
  (await import('@/ui/__tests__/mock-message')).withMockedMessage(await importOriginal<typeof import('antd')>()),
);

describe('EditDialog', () => {
  it('says that the name is reserved and stays open', async () => {
    const onCancel = vi.fn();
    const webhook = { id: 3, name: 'deploys' } as IWebhook;
    renderWithTheme(<EditDialog open webhook={webhook} onCancel={onCancel} afterClose={vi.fn()} />);

    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'x_deployments' } });
    fireEvent.click(screen.getByRole('button', { name: COPY.edit.submit }));

    await waitFor(() => expect(messageMock.error).toHaveBeenCalledWith(ERROR_MAP.WEBHOOK_NAME_RESERVED));
    expect(mocks.updateWebhook).toHaveBeenCalledWith({ id: 3, name: 'x_deployments' });
    expect(onCancel).not.toHaveBeenCalled();
  });
});
