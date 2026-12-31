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

import { beforeEach, describe, expect, it, vi } from 'vitest';

import { layoutLoader } from './loader';

const api = vi.hoisted(() => ({ list: vi.fn() }));

vi.mock('@/api', () => ({
  default: {
    auth: { userinfo: () => Promise.resolve(null) },
    store: { get: () => Promise.resolve({ done: true }) },
    plugin: api,
    version: () => Promise.resolve({ version: 'v1' }),
    access: { current: () => Promise.resolve(null) },
  },
}));
vi.mock('@/plugins', () => ({ getRegisterPlugins: () => [] }));

describe('layoutLoader', () => {
  beforeEach(() => api.list.mockReset());

  it.each([
    [['jira', 'insights'], true],
    [['jira'], false],
  ])('with backend plugins %o reports insights loaded as %s', async (plugins, insightsLoaded) => {
    api.list.mockResolvedValue(plugins.map((plugin) => ({ plugin })));
    const request = new Request('http://localhost/');
    expect(await layoutLoader({ request })).toMatchObject({ insightsLoaded });
  });
});
