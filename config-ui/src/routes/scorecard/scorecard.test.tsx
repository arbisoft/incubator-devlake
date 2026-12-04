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

import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import API from '@/api';
import { messageMock } from '@/ui/__tests__/mock-message';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { RESPONSE } from './__tests__/fixtures';
import { downloadCertificate } from './certificate';
import { COPY } from './constants';
import { Scorecard } from './scorecard';

vi.mock('antd', async (importOriginal) =>
  (await import('@/ui/__tests__/mock-message')).loadMockedMessage(importOriginal),
);
vi.mock('@/api', () => ({ default: { scorecard: { list: vi.fn() } } }));
vi.mock('./certificate', () => ({ downloadCertificate: vi.fn() }));

const list = vi.mocked(API.scorecard.list);
const download = vi.mocked(downloadCertificate);

const rowOf = (team: string) => screen.getByText(team).closest('tr') as HTMLElement;

describe('Scorecard', () => {
  beforeEach(() => vi.clearAllMocks());

  it('lists one row per team, sorted by name', async () => {
    list.mockResolvedValue(RESPONSE);
    renderWithTheme(<Scorecard />);

    await screen.findByText('alpha');
    const table = screen.getByRole('table', { name: COPY.tableLabel });
    const rows = within(table).getAllByRole('row').slice(1);
    expect(rows.map((row) => within(row).getAllByRole('cell')[0].textContent)).toEqual(['alpha', 'beta']);
  });

  it('shares only the teams at Level 1 or above, and downloads the certificate of the clicked team', async () => {
    list.mockResolvedValue(RESPONSE);
    download.mockResolvedValue(undefined);
    renderWithTheme(<Scorecard />);
    await screen.findByText('alpha');

    expect(within(rowOf('beta')).queryByRole('button')).toBeNull();
    fireEvent.click(within(rowOf('alpha')).getByRole('button', { name: COPY.shareLabel('alpha') }));

    await waitFor(() => expect(messageMock.success).toHaveBeenCalledWith(COPY.shared('alpha')));
    expect(download).toHaveBeenCalledWith({
      productName: 'Acme',
      publicUrl: 'https://devlake.example.com',
      projectName: 'alpha',
      level: 1,
    });
  });

  it('says so when the certificate fails, and can be tried again', async () => {
    list.mockResolvedValue(RESPONSE);
    download.mockRejectedValueOnce(new Error('fonts')).mockResolvedValueOnce(undefined);
    renderWithTheme(<Scorecard />);
    await screen.findByText('alpha');
    const share = () => within(rowOf('alpha')).getByRole('button', { name: COPY.shareLabel('alpha') });

    fireEvent.click(share());
    await waitFor(() => expect(messageMock.error).toHaveBeenCalledWith(COPY.shareFailed));
    await waitFor(() => expect(share().className).not.toContain('loading'));
    fireEvent.click(share());

    await waitFor(() => expect(download).toHaveBeenCalledTimes(2));
  });

  it('shows an empty state before the first evaluation', async () => {
    list.mockResolvedValue({ ...RESPONSE, teams: [] });
    renderWithTheme(<Scorecard />);

    expect(await screen.findByText(COPY.empty.title)).toBeTruthy();
  });

  it('shows an error state with a retry when the request fails', async () => {
    list.mockRejectedValueOnce(new Error('down')).mockResolvedValueOnce(RESPONSE);
    renderWithTheme(<Scorecard />);

    fireEvent.click(await screen.findByRole('button', { name: /retry/i }));

    expect(await screen.findByText('alpha')).toBeTruthy();
    expect(list).toHaveBeenCalledTimes(2);
  });
});
