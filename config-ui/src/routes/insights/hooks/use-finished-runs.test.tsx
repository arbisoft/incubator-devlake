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

import { renderHook } from '@testing-library/react';
import { act } from 'react';
import { describe, expect, it } from 'vitest';

import { useFinishedRuns } from './use-finished-runs';

type Step = [project: string, settled: boolean, refreshing: boolean];

const countAfter = (steps: Step[]) => {
  const { result, rerender } = renderHook((project) => useFinishedRuns(project), { initialProps: steps[0][0] });
  steps.forEach(([project, settled, refreshing]) => {
    rerender(project);
    act(() => result.current.track(settled, refreshing));
  });
  return result.current.count;
};

describe('useFinishedRuns', () => {
  it.each<[string, Step[], number]>([
    [
      'a run ends',
      [
        ['Demo', true, true],
        ['Demo', true, false],
      ],
      1,
    ],
    [
      'the project changes while one is running',
      [
        ['Demo', true, true],
        ['Other', true, false],
      ],
      0,
    ],
    [
      'the axes are still loading',
      [
        ['Demo', true, true],
        ['Demo', false, false],
      ],
      0,
    ],
  ])('counts when %s', (_name, steps, expected) => {
    expect(countAfter(steps)).toBe(expected);
  });
});
