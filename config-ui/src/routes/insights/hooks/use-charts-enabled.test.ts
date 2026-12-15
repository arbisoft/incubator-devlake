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
import { describe, expect, it } from 'vitest';

import { useChartsEnabled } from './use-charts-enabled';

describe('useChartsEnabled', () => {
  it('latches per project once the charts tab has been shown', () => {
    const { result, rerender } = renderHook(({ project, active }) => useChartsEnabled(project, active), {
      initialProps: { project: 'A', active: true },
    });
    expect(result.current).toBe(true);
    rerender({ project: 'A', active: false });
    expect(result.current).toBe(true);
    rerender({ project: 'B', active: false });
    expect(result.current).toBe(false);
    rerender({ project: 'B', active: true });
    expect(result.current).toBe(true);
    rerender({ project: 'B', active: false });
    expect(result.current).toBe(true);
  });
});
