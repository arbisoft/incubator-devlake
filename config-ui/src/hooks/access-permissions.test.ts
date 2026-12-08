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

import { ACCESS_ROLE } from '@/api/access';

import { getAccessPermissions } from './access-permissions';

describe('getAccessPermissions', () => {
  it.each([
    ['an administrator', { role: ACCESS_ROLE.CUSTOMER_ADMIN }, { isAdmin: true, canWrite: true, canDelete: true }],
    ['an editor', { role: ACCESS_ROLE.EDITOR }, { isAdmin: false, canWrite: true, canDelete: false }],
    ['a viewer', { role: ACCESS_ROLE.VIEWER }, { isAdmin: false, canWrite: false, canDelete: false }],
    ['a person with no role', {}, { isAdmin: false, canWrite: false, canDelete: false }],
    ['a failed lookup', null, { isAdmin: false, canWrite: false, canDelete: false }],
    ['no lookup yet', undefined, { isAdmin: false, canWrite: false, canDelete: false }],
  ])('gives %s the right permissions', (_who, access, expected) => {
    expect(getAccessPermissions(access)).toEqual(expected);
  });
});
