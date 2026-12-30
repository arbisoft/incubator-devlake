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
import { AxiosError } from 'axios';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY, QUEUE_PAGE_SIZE } from '../constants';
import { QueueDrawer } from '../drawers/queue/queue-drawer';
import { queueFrame } from '../drawers/queue/queue-frame';
import type { ActionSummary } from '../hooks/use-action-summary';
import { queueTitle } from '../utils/queue';

import { actionRow } from './fixtures';

const insights = vi.hoisted(() => ({ runQuery: vi.fn() }));

vi.mock('@/api', () => ({ default: { insights } }));

const COUNTS = { itemsTotal: 45, urgent: 3, flowCount: 30, qualityCount: 0, stabilityCount: 1 };
const SUMMARY: ActionSummary = { rows: [actionRow(COUNTS)], failed: false, pending: false };
const QUEUE_COPY = COPY.drawer.queue;

const open = (summary = SUMMARY, initialAxis?: 'flow') =>
  renderWithTheme(
    <>
      <QueueDrawer project="Demo" initialAxis={initialAxis} summary={summary} />
      {queueFrame({ project: 'Demo', summary }).footer}
    </>,
  );

const lastParams = () => insights.runQuery.mock.calls.at(-1)?.[2];

describe('QueueDrawer', () => {
  beforeEach(() => {
    insights.runQuery.mockReset();
    insights.runQuery.mockResolvedValue({ rows: [actionRow(COUNTS)], meta: {} });
  });

  it('starts on All, page 1, and shows the title counts and the item rows', async () => {
    open();
    expect(await screen.findByText('Fix the login redirect')).toBeTruthy();
    expect(insights.runQuery).toHaveBeenCalledTimes(1);
    expect(lastParams()).toEqual({ axis: 'all', limit: QUEUE_PAGE_SIZE, offset: 0 });
    expect(queueTitle(SUMMARY.rows)).toBe('45 open items (3 urgent)');
    expect(screen.getByRole('table', { name: QUEUE_COPY.tableLabel })).toBeTruthy();
    expect(screen.getByText(COPY.drawer.queueDrawer.note)).toBeTruthy();
    expect(screen.getByText(COPY.drawer.queueDrawer.footer)).toBeTruthy();
    expect(screen.queryByText(/landing\./)).toBeNull();
  });

  it('opens on the axis the caller passes', async () => {
    open(SUMMARY, 'flow');
    await screen.findByText('Fix the login redirect');
    expect(lastParams()).toMatchObject({ axis: 'flow', offset: 0 });
  });

  it('shows every pill with its count and keeps the counts under a filter', async () => {
    open();
    expect(await screen.findByRole('radio', { name: 'All (45)' })).toBeTruthy();
    fireEvent.click(screen.getByRole('radio', { name: 'Flow (30)' }));
    await waitFor(() => expect(lastParams()).toMatchObject({ axis: 'flow' }));
    expect(screen.getByRole('radio', { name: 'All (45)' })).toBeTruthy();
    expect(screen.getByRole('radio', { name: 'Stability (1)' })).toBeTruthy();
  });

  it('disables a pill whose count is 0 and asks for one page per change', async () => {
    open();
    await screen.findByText('Fix the login redirect');
    expect(screen.getByRole<HTMLInputElement>('radio', { name: 'Quality (0)' }).disabled).toBe(true);
    fireEvent.click(screen.getByRole('radio', { name: 'Quality (0)' }));
    fireEvent.click(screen.getByRole('radio', { name: 'Stability (1)' }));
    await waitFor(() => expect(lastParams()).toMatchObject({ axis: 'stability' }));
    expect(insights.runQuery).toHaveBeenCalledTimes(2);
  });

  it('pages on the server and returns to page 1 when the filter changes', async () => {
    open();
    await screen.findByText('Fix the login redirect');
    fireEvent.click(screen.getByTitle('2'));
    await waitFor(() => expect(lastParams()).toEqual({ axis: 'all', limit: QUEUE_PAGE_SIZE, offset: QUEUE_PAGE_SIZE }));
    expect(insights.runQuery).toHaveBeenCalledTimes(2);
    fireEvent.click(screen.getByRole('radio', { name: 'Flow (30)' }));
    await waitFor(() => expect(lastParams()).toEqual({ axis: 'flow', limit: QUEUE_PAGE_SIZE, offset: 0 }));
  });

  it('says there are no open items when the page is empty', async () => {
    insights.runQuery.mockResolvedValue({ rows: [], meta: {} });
    open({ rows: [], failed: false, pending: false });
    expect(await screen.findByText(QUEUE_COPY.emptyTable)).toBeTruthy();
  });

  it('offers a retry when the page fails, and asks for the same page again', async () => {
    insights.runQuery.mockRejectedValueOnce(new Error('down'));
    open();
    expect(await screen.findByText(QUEUE_COPY.failed)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: QUEUE_COPY.retry }));
    expect(await screen.findByText('Fix the login redirect')).toBeTruthy();
    expect(insights.runQuery).toHaveBeenCalledTimes(2);
  });

  it('says the database is busy after a 503', async () => {
    insights.runQuery.mockRejectedValue(
      new AxiosError('busy', undefined, undefined, undefined, { status: 503 } as never),
    );
    open();
    expect(await screen.findByText(QUEUE_COPY.busy)).toBeTruthy();
  });
});
