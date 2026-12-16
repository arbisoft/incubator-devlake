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

import { readOrigin, toOriginSearch } from './blueprint-origin';

describe('blueprint origin', () => {
  it.each([
    ['of a project', { blueprintId: '5', projectName: 'a & b' }],
    ['without a project', { blueprintId: '5', projectName: '' }],
  ])('reads back a blueprint %s', (_, origin) => {
    expect(readOrigin(new URLSearchParams(toOriginSearch(origin)))).toEqual(origin);
  });

  it.each(['', 'project=alpha', 'blueprint=//evil.example', 'blueprint=5/../..'])(
    'reads nothing from "%s"',
    (search) => {
      expect(readOrigin(new URLSearchParams(search))).toBeUndefined();
    },
  );
});
