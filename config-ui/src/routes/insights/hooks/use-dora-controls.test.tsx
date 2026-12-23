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

import { act, renderHook } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { describe, expect, it } from 'vitest';

import { useDoraControls } from './use-dora-controls';

const wrapper = (entry: string) => {
  const Wrapper = ({ children }: { children: ReactNode }) => (
    <MemoryRouter initialEntries={[entry]}>{children}</MemoryRouter>
  );
  return Wrapper;
};

const run = (entry: string) =>
  renderHook(() => ({ controls: useDoraControls(), search: useLocation().search }), { wrapper: wrapper(entry) });

describe('useDoraControls', () => {
  it('starts from the defaults', () => {
    const { result } = run('/overview');
    expect(result.current.controls).toMatchObject({
      metric: 'lead_time',
      tokenMode: 'model',
      cadence: '4w',
      defects: 'both',
    });
  });

  it('reads valid values and ignores unknown ones', () => {
    const { result } = run('/overview?doraMetric=recovery&tokens=total&cadence=4m&defects=nope');
    expect(result.current.controls).toMatchObject({
      metric: 'recovery',
      tokenMode: 'total',
      cadence: '4m',
      defects: 'both',
    });
  });

  it('writes a changed value to the URL and removes it again when it returns to the default', () => {
    const { result } = run('/overview?project=Demo');
    act(() => result.current.controls.setCadence('8w'));
    expect(result.current.search).toBe('?project=Demo&cadence=8w');
    act(() => result.current.controls.setCadence('4w'));
    expect(result.current.search).toBe('?project=Demo');
  });

  it.each([
    ['metric', 'change_failure', 'doraMetric'],
    ['tokenMode', 'total', 'tokens'],
    ['defects', 'off', 'defects'],
  ])('keeps %s in the %s parameter', (_name, value, param) => {
    const { result } = run('/overview');
    act(() => {
      if (param === 'doraMetric') result.current.controls.setMetric('change_failure');
      if (param === 'tokens') result.current.controls.setTokenMode('total');
      if (param === 'defects') result.current.controls.setDefects('off');
    });
    expect(result.current.search).toBe(`?${param}=${value}`);
  });
});
