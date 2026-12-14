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

const SPAN = { top: 20, bottom: 200 };

const chart = (inside: boolean, converted: number | number[] | null): ClickTarget => ({
  containPixel: ({ gridIndex }) => inside && gridIndex === 0,
  convertFromPixel: ({ gridIndex }) => (gridIndex === 0 ? converted : null),
});

describe('periodAtPixel', () => {
  it.each([
    ['a column inside a panel', chart(true, [2.2, 40]), 100, 2],
    ['a gap between panels', chart(true, [1.4, 0]), 120, 1],
    ['above the first panel', chart(true, [1, 0]), 10, undefined],
    ['below the last panel, on the legend', chart(true, [1, 0]), 230, undefined],
    ['left or right of the plot', chart(false, [1, 0]), 100, undefined],
    ['left of the first column', chart(true, [-0.9, 0]), 100, undefined],
    ['right of the last column', chart(true, [3.6, 0]), 100, undefined],
    ['no value under the pixel', chart(true, null), 100, undefined],
  ])('%s', (_name, target, y, expected) => {
    expect(periodAtPixel(target, [10, y], SPAN, 4)).toBe(expected);
  });
});
