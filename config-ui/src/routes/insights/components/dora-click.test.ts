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

import { describe, expect, it } from 'vitest';

import { periodAtPixel, type ClickTarget } from './dora-click';

const chart = (inside: boolean, converted: number | number[] | null): ClickTarget => ({
  containPixel: ({ gridIndex }) => inside && gridIndex === 0,
  convertFromPixel: ({ gridIndex }) => (gridIndex === 0 ? converted : null),
});

describe('periodAtPixel', () => {
  it.each([
    ['a column inside the plot', chart(true, [2.2, 40]), 2],
    ['an empty part of a column', chart(true, [1.4, 0]), 1],
    ['outside the plot, on an axis or the legend', chart(false, [1, 0]), undefined],
    ['left of the first column', chart(true, [-0.9, 0]), undefined],
    ['right of the last column', chart(true, [3.6, 0]), undefined],
    ['no value under the pixel', chart(true, null), undefined],
  ])('%s', (_name, target, expected) => {
    expect(periodAtPixel(target, [10, 100], 4)).toBe(expected);
  });
});
