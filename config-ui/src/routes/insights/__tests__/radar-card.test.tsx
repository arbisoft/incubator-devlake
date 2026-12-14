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

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { RadarCard } from '../components/radar-card';
import { COPY } from '../constants';
import type { AxisState } from '../types';

import { allReady, FAILED, PENDING, ready, statesOf } from './fixtures';

vi.mock('echarts/core', async () => (await import('./echarts-stub')).echartsStub());

const render = (states = allReady(), onOpenAxis = vi.fn()) =>
  renderWithTheme(
    <RadarCard
      states={states}
      overlay
      onOverlayChange={vi.fn()}
      dormant={false}
      stacked={false}
      onOpenAxis={onOpenAxis}
    />,
  );

describe('RadarCard', () => {
  it('says the first results take a while when nothing has loaded', () => {
    render(statesOf(() => PENDING));
    expect(screen.getByText(COPY.radar.scoring)).toBeTruthy();
    expect(screen.queryByText(COPY.radar.partial(0))).toBeNull();
  });

  it('counts the loaded axes while some are still pending', () => {
    const gaps: Record<string, AxisState> = { flow: PENDING, quality: PENDING, stability: PENDING };
    render(statesOf((key) => gaps[key] ?? ready(key)));
    expect(screen.getByText(COPY.radar.partial(5))).toBeTruthy();
    expect(screen.queryByText(COPY.radar.scoring)).toBeNull();
  });

  it('shows no caption once every axis is in', () => {
    render();
    expect(screen.queryByText(COPY.radar.scoring)).toBeNull();
    expect(screen.queryByText(/axes loaded/)).toBeNull();
  });

  it('names a failed axis as unreachable in the keyboard list and disables it', () => {
    render(statesOf((key) => (key === 'flow' ? FAILED : ready(key))));
    const button = screen.getByRole('button', { name: /^Open Flow: couldn't load$/ });
    expect((button as HTMLButtonElement).disabled).toBe(true);
  });

  it('opens an axis from the keyboard list', () => {
    const onOpenAxis = vi.fn();
    render(allReady(), onOpenAxis);
    fireEvent.click(screen.getByRole('button', { name: 'Open quality: 85.4, High' }));
    expect(onOpenAxis).toHaveBeenCalledWith('quality');
  });

  it('swaps the chart for a table of the same numbers', () => {
    render();
    fireEvent.click(screen.getByRole('button', { name: COPY.radar.viewAsTable }));
    expect(screen.getByRole('table', { name: COPY.radar.tableLabel })).toBeTruthy();
    expect(screen.getAllByText('85.4').length).toBeGreaterThan(0);
  });
});
