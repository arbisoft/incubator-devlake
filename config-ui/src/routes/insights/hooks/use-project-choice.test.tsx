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
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';

import { LAST_PROJECT_KEY } from '../constants';

import { useProjectChoice } from './use-project-choice';

const NAMES = ['Sophia', 'Edly - MIT ODL'];

const setup = (url: string) =>
  renderHook(
    () => {
      const choice = useProjectChoice(NAMES);
      return { ...choice, search: useLocation().search };
    },
    { wrapper: ({ children }) => <MemoryRouter initialEntries={[url]}>{children}</MemoryRouter> },
  );

describe('useProjectChoice', () => {
  afterEach(() => window.localStorage.clear());

  it('prefers the URL project over the stored one', () => {
    window.localStorage.setItem(LAST_PROJECT_KEY, 'Sophia');
    expect(setup('/overview?project=Edly%20-%20MIT%20ODL').result.current.project).toBe('Edly - MIT ODL');
  });

  it('falls back to the stored project, then to the first by name', () => {
    window.localStorage.setItem(LAST_PROJECT_KEY, 'Sophia');
    expect(setup('/overview').result.current.project).toBe('Sophia');
    window.localStorage.clear();
    expect(setup('/overview').result.current.project).toBe('Edly - MIT ODL');
  });

  it('writes the choice to the URL and to storage', () => {
    const { result } = setup('/overview?overlay=off');
    act(() => result.current.setProject('Sophia'));
    expect(result.current.project).toBe('Sophia');
    expect(result.current.search).toBe('?overlay=off&project=Sophia');
    expect(window.localStorage.getItem(LAST_PROJECT_KEY)).toBe('Sophia');
  });
});
