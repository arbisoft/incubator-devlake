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

import type { IWebhook } from '@/types';
import { DataTable, EMPTY_STATE_SIZE } from '@/ui';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { getColumns } from './columns';
import { COPY } from './constants';

const webhook = { id: 3, name: 'deploys' } as IWebhook;

const table = (options: Partial<Parameters<typeof getColumns>[0]>, row = webhook) => (
  <DataTable<IWebhook>
    rowKey="id"
    ariaLabel={COPY.tableLabel}
    loading={false}
    columns={getColumns({ onOpen: vi.fn(), canEdit: false, canRemove: false, ...options })}
    dataSource={[row]}
    pagination={false}
    empty={{ ...COPY.empty, size: EMPTY_STATE_SIZE.SECTION }}
  />
);

describe('getColumns', () => {
  it('offers Detach only when it is given a handler, and calls it with the row', () => {
    const detach = COPY.actions.detach(webhook.name);
    const onDetach = vi.fn();

    const { rerender } = renderWithTheme(table({}));
    expect(screen.queryByRole('button', { name: detach })).toBeNull();

    rerender(table({ onDetach }));
    fireEvent.click(screen.getByRole('button', { name: detach }));
    expect(onDetach).toHaveBeenCalledWith(webhook);
  });

  it('offers no Edit for a shared webhook, but still Detach', () => {
    renderWithTheme(table({ canEdit: true, onDetach: vi.fn() }, { ...webhook, shared: true }));

    expect(screen.queryByRole('button', { name: COPY.actions.edit(webhook.name) })).toBeNull();
    expect(screen.getByRole('button', { name: COPY.actions.detach(webhook.name) })).toBeTruthy();
  });

  it('offers Edit for a webhook that is not shared', () => {
    renderWithTheme(table({ canEdit: true }));

    expect(screen.getByRole('button', { name: COPY.actions.edit(webhook.name) })).toBeTruthy();
  });

  it('does not offer Delete next to Detach to someone who may not remove', () => {
    renderWithTheme(table({ onDetach: vi.fn(), canRemove: false }));
    expect(screen.queryByRole('button', { name: COPY.actions.remove(webhook.name) })).toBeNull();
  });
});
