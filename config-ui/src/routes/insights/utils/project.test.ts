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

import { chooseProject } from './project';

const NAMES = ['sophia', 'Edly - MIT ODL', 'Edly - Edly SaaS'];

describe('chooseProject', () => {
  it.each([
    ['the URL project', 'sophia', 'Edly - MIT ODL', 'sophia'],
    ['the stored project when the URL one is unknown', 'gone', 'Edly - MIT ODL', 'Edly - MIT ODL'],
    ['the stored project when there is no URL project', null, 'Edly - MIT ODL', 'Edly - MIT ODL'],
    ['the first by case-insensitive name', null, null, 'Edly - Edly SaaS'],
    ['the first by name when both are unknown', 'gone', 'also gone', 'Edly - Edly SaaS'],
  ])('picks %s', (_name, fromUrl, stored, expected) => {
    expect(chooseProject({ names: NAMES, fromUrl, stored })).toBe(expected);
  });

  it('has no choice for an empty list', () => {
    expect(chooseProject({ names: [], fromUrl: 'x', stored: 'y' })).toBeUndefined();
  });
});
