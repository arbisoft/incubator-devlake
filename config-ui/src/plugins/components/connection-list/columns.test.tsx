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
import { Table } from 'antd';
import { describe, expect, it, vi } from 'vitest';

import type { IConnection } from '@/types';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { getColumns } from './columns';
import { COPY } from './constants';

vi.mock('../connection-status', () => ({ ConnectionStatus: () => null }));
vi.mock('./repo-count-cell', () => ({ RepoCountCell: () => null }));

const own = { unique: 'github-1', name: 'own' } as IConnection;
const lent = { unique: 'github-2', name: 'lent', shared: true } as IConnection;

describe('getColumns', () => {
  it('offers Edit only for a connection the project owns', () => {
    const columns = getColumns({
      scopeTitle: 'Repos',
      counts: {},
      onLoadCount: vi.fn(),
      onDetails: vi.fn(),
      onEdit: vi.fn(),
    });
    renderWithTheme(<Table<IConnection> rowKey="unique" columns={columns} dataSource={[own, lent]} />);

    expect(screen.getByRole('button', { name: COPY.editFor(own.name) })).toBeTruthy();
    expect(screen.queryByRole('button', { name: COPY.editFor(lent.name) })).toBeNull();
    [own, lent].forEach(({ name }) => {
      expect(screen.getByRole('button', { name: COPY.detailsFor(name) })).toBeTruthy();
    });
  });
});
