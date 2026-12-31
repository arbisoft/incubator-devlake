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

import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { ThemeProvider } from 'styled-components';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { getTheme } from '@/theme/tokens';

import { COPY } from '../constants';
import { OverviewPage } from '../overview-page';

const api = vi.hoisted(() => ({ listProjects: vi.fn() }));
const navigate = vi.hoisted(() => vi.fn());

vi.mock('@/api', () => ({ default: { insights: api, access: { current: () => Promise.resolve(null) } } }));
vi.mock('react-router-dom', async (original) => ({
  ...(await original<typeof import('react-router-dom')>()),
  useNavigate: () => navigate,
}));

const renderPage = () =>
  render(
    <ThemeProvider theme={getTheme('light')}>
      <MemoryRouter>
        <OverviewPage />
      </MemoryRouter>
    </ThemeProvider>,
  );

describe('OverviewPage project list', () => {
  beforeEach(() => {
    api.listProjects.mockReset();
    navigate.mockReset();
  });

  it('sends a user without projects to the projects page', async () => {
    api.listProjects.mockResolvedValue([]);
    renderPage();
    expect(await screen.findByText(COPY.noProjects.title)).toBeTruthy();
    expect(screen.getByText(COPY.noProjects.description)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: COPY.noProjects.action }));
    expect(navigate).toHaveBeenCalledWith('/projects');
  });

  it('offers the projects page when the list fails', async () => {
    api.listProjects.mockRejectedValue(new Error('down'));
    renderPage();
    fireEvent.click(await screen.findByRole('button', { name: COPY.noProjects.action }));
    expect(navigate).toHaveBeenCalledWith('/projects');
  });

  it('offers a retry when the list fails, and asks again', async () => {
    api.listProjects.mockRejectedValueOnce(new Error('down')).mockResolvedValue([]);
    renderPage();
    expect(await screen.findByText(COPY.projectsFailed.title)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(await screen.findByText(COPY.noProjects.title)).toBeTruthy();
    expect(api.listProjects).toHaveBeenCalledTimes(2);
  });
});
