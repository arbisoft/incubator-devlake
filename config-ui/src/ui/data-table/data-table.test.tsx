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

import { fireEvent, screen, within } from '@testing-library/react';
import type { TableColumnsType } from 'antd';
import { describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';
import { SORT_ORDER } from '@/ui/constants';
import { EMPTY_STATE_SIZE } from '@/ui/empty-state';

import { DataTable } from './data-table';
import type { DataTableProps } from './types';
import { getHorizontalScroll } from './utils';

type Row = { id: number; name: string };

const ARIA_LABEL = 'Connections table';
const PAGINATION_SELECTOR = '.ant-pagination';
const EMPTY = { title: 'No connections yet', size: EMPTY_STATE_SIZE.SECTION };
const ROWS: Row[] = [
  { id: 1, name: 'Alpha' },
  { id: 2, name: 'Beta' },
];
const COLUMNS: TableColumnsType<Row> = [
  { key: 'name', title: 'Name', dataIndex: 'name', sorter: true },
  { key: 'id', title: 'Identifier', dataIndex: 'id' },
];

const setup = (props: Partial<DataTableProps<Row>> = {}) =>
  renderWithTheme(
    <DataTable<Row>
      columns={COLUMNS}
      dataSource={ROWS}
      rowKey="id"
      loading={false}
      ariaLabel={ARIA_LABEL}
      empty={EMPTY}
      {...props}
    />,
  );

describe('DataTable', () => {
  it('sets a numeric scroll width when every leaf column has a fixed width', () => {
    expect(
      getHorizontalScroll<Row>([
        { key: 'name', title: 'Name', width: 120 },
        { title: 'Details', children: [{ key: 'id', title: 'Identifier', width: 80 }] },
      ]),
    ).toBe(200);
  });

  it('keeps intrinsic scrolling when a leaf column has no numeric width', () => {
    expect(getHorizontalScroll<Row>([{ key: 'name', title: 'Name', width: 120 }, COLUMNS[1]])).toBe('max-content');
  });

  it('exposes the table through its accessible name and renders the rows', () => {
    setup();
    const table = screen.getByRole('table', { name: ARIA_LABEL });
    expect(within(table).getByText('Alpha')).toBeTruthy();
    expect(within(table).getByText('Beta')).toBeTruthy();
  });

  it('lays the table out fixed without horizontal scrolling when it fits its container', () => {
    const { container } = setup({ fitWidth: true });
    expect(container.querySelector('.ant-table-fixed')).toBeNull();
    expect((container.querySelector('table') as HTMLElement).style.tableLayout).toBe('fixed');
    expect(container.querySelector('.ant-table-content')).not.toBeNull();
  });

  it('keeps the default layout without the fit prop', () => {
    const { container } = setup();
    expect((container.querySelector('table') as HTMLElement).style.tableLayout).not.toBe('fixed');
  });

  it('shows no pager when pagination is turned off', () => {
    const { container } = setup({ pagination: false });
    expect(container.querySelector(PAGINATION_SELECTOR)).toBeNull();
  });

  it('shows every row without a pager when neither pagination nor list state is supplied', () => {
    const dataSource = Array.from({ length: 12 }, (_, id) => ({ id, name: `Row ${id}` }));
    const { container } = setup({ dataSource });
    expect(within(screen.getByRole('table', { name: ARIA_LABEL })).getAllByRole('row')).toHaveLength(
      dataSource.length + 1,
    );
    expect(container.querySelector(PAGINATION_SELECTOR)).toBeNull();
  });

  it('renders the empty state when there is no data', () => {
    setup({ dataSource: [] });
    expect(screen.getByRole('heading', { name: EMPTY.title })).toBeTruthy();
  });

  it('shows the loading state on first load and hides the empty state', () => {
    const { container } = setup({ dataSource: [], loading: true });
    expect(container.querySelector('.ant-spin-spinning')).not.toBeNull();
    expect(screen.queryByRole('heading', { name: EMPTY.title })).toBeNull();
  });

  it('keeps the rows without a spinner while refreshing', () => {
    const { container } = setup({ loading: true });
    expect(container.querySelector('.ant-spin-spinning')).toBeNull();
    expect(screen.getByText('Alpha')).toBeTruthy();
  });

  it('reports a server sort and marks the sorted column', () => {
    const onChange = vi.fn();
    setup({ sort: { value: { sortBy: 'name', sortOrder: SORT_ORDER.ASC }, onChange } });
    const header = screen.getByRole('columnheader', { name: /Name/ });
    expect(header.getAttribute('aria-sort')).toBe('ascending');
    fireEvent.click(header);
    expect(onChange).toHaveBeenCalledExactlyOnceWith({ sortBy: 'name', sortOrder: SORT_ORDER.DESC });
  });

  it('reports a column filter choice', () => {
    const onFilterChange = vi.fn();
    const columns: TableColumnsType<Row> = [
      {
        key: 'name',
        title: 'Name',
        dataIndex: 'name',
        filters: [{ text: 'Alpha only', value: 'alpha' }],
        filterMultiple: false,
      },
    ];
    const { container } = setup({ columns, onFilterChange });
    fireEvent.click(container.querySelector('.ant-table-filter-trigger') as Element);
    fireEvent.click(screen.getByText('Alpha only'));
    fireEvent.click(screen.getByRole('button', { name: 'OK' }));
    expect(onFilterChange).toHaveBeenCalledExactlyOnceWith({ name: ['alpha'] });
  });

  it('reports page changes', () => {
    const onPageChange = vi.fn();
    setup({ pagination: { page: 1, pageSize: 1, total: 2, onPageChange, onPageSizeChange: vi.fn() } });
    fireEvent.click(screen.getByTitle('2'));
    expect(onPageChange).toHaveBeenCalledExactlyOnceWith(2);
  });

  it('offers the page sizes the caller passes', () => {
    setup({
      pagination: {
        page: 1,
        pageSize: 10,
        total: 100,
        pageSizeOptions: [10, 25],
        onPageChange: vi.fn(),
        onPageSizeChange: vi.fn(),
      },
    });
    fireEvent.mouseDown(screen.getByRole('combobox'));
    expect(screen.getByText('25 / page')).toBeTruthy();
    expect(screen.queryByText('100 / page')).toBeNull();
  });

  it('takes sort and pagination straight from the list state', () => {
    const list = {
      page: 1,
      pageSize: 1,
      sort: { sortBy: 'name', sortOrder: SORT_ORDER.ASC },
      setPage: vi.fn(),
      setPageSize: vi.fn(),
      setSort: vi.fn(),
    };
    setup({ list, total: 2 });
    expect(screen.getByRole('columnheader', { name: 'Name' }).getAttribute('aria-sort')).toBe('ascending');
    fireEvent.click(screen.getByRole('columnheader', { name: 'Name' }));
    expect(list.setSort).toHaveBeenCalledExactlyOnceWith({ sortBy: 'name', sortOrder: SORT_ORDER.DESC });
    fireEvent.click(screen.getByTitle('2'));
    expect(list.setPage).toHaveBeenCalledExactlyOnceWith(2);
  });

  it('keeps an explicit false pagination prop ahead of list pagination', () => {
    const { container } = setup({
      list: {
        page: 1,
        pageSize: 1,
        setPage: vi.fn(),
        setPageSize: vi.fn(),
        setSort: vi.fn(),
      },
      pagination: false,
    });
    expect(container.querySelector(PAGINATION_SELECTOR)).toBeNull();
  });

  it('uses a keyless column dataIndex for controlled sorting and emitted sort state', () => {
    const setSort = vi.fn();
    const columns: TableColumnsType<Row> = [{ title: 'Name', dataIndex: 'name', sorter: true }];
    setup({
      columns,
      sort: { value: { sortBy: 'name', sortOrder: SORT_ORDER.ASC }, onChange: setSort },
    });
    const header = screen.getByRole('columnheader', { name: /Name/ });
    expect(header.getAttribute('aria-sort')).toBe('ascending');
    fireEvent.click(header);
    expect(setSort).toHaveBeenCalledExactlyOnceWith({ sortBy: 'name', sortOrder: SORT_ORDER.DESC });
  });
});
