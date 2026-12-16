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

import { toSelectValue } from './utils';

describe('toSelectValue', () => {
  it.each([
    ['a project', 'alpha', [{ value: 'alpha' }], 'alpha'],
    ['a project that is not listed', 'beta', [{ value: 'alpha' }], 'beta'],
    ['no project, when that is an option', '', [{ value: '' }], ''],
    ['no project, when it is not', '', [{ value: 'alpha' }], undefined],
  ])('shows %s', (_, value, options, shown) => {
    expect(toSelectValue({ value, options })).toBe(shown);
  });
});
