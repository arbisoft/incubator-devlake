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
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { EChart } from './echart';

const fake = vi.hoisted(() => ({
  setOption: vi.fn(),
  on: vi.fn(),
  off: vi.fn(),
  resize: vi.fn(),
  dispose: vi.fn(),
  getZr: vi.fn(),
}));

vi.mock('echarts/core', () => ({ use: vi.fn(), registerTheme: vi.fn(), init: vi.fn(() => fake) }));

const LABEL = 'Demo chart';
const OPTION = { series: [] };

const stubReducedMotion = (matches: boolean) =>
  vi.stubGlobal('matchMedia', (media: string) => ({ matches, media, addEventListener: vi.fn() }));

describe('EChart', () => {
  beforeEach(() => vi.clearAllMocks());

  it('labels the chart as an image and applies the option without merging', () => {
    renderWithTheme(<EChart option={OPTION} height={100} ariaLabel={LABEL} />);
    expect(screen.getByRole('img', { name: LABEL })).toBeTruthy();
    expect(fake.setOption).toHaveBeenCalledWith(OPTION, { notMerge: true });
  });

  it('hands the instance to onReady and disposes it on unmount', () => {
    const onReady = vi.fn();
    const { unmount } = renderWithTheme(<EChart option={OPTION} height={100} ariaLabel={LABEL} onReady={onReady} />);
    expect(onReady).toHaveBeenCalledWith(fake);
    unmount();
    expect(fake.dispose).toHaveBeenCalled();
  });

  it('binds event handlers and unbinds them on unmount', () => {
    const handler = vi.fn();
    const { unmount } = renderWithTheme(
      <EChart option={OPTION} height={100} ariaLabel={LABEL} onEvents={{ click: handler }} />,
    );
    expect(fake.on).toHaveBeenCalledWith('click', handler);
    unmount();
    expect(fake.off).toHaveBeenCalledWith('click', handler);
  });

  it('turns animation off under reduced motion', () => {
    const { rerender } = renderWithTheme(<EChart option={OPTION} height={100} ariaLabel={LABEL} />);
    stubReducedMotion(true);
    const next = { series: [{ type: 'line' }] };
    rerender(<EChart option={next} height={100} ariaLabel={LABEL} />);
    expect(fake.setOption).toHaveBeenLastCalledWith({ ...next, animation: false }, { notMerge: true });
  });
});
