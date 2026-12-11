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

import { ACCESS_ROLE } from '@/api/access/constants';

import { COPY } from '../constants';

import { getRoleNotice } from './utils';

describe('getRoleNotice', () => {
  it('says nothing before the lookup is back', () => {
    expect(getRoleNotice(undefined)).toBeUndefined();
  });

  it('tells a new person they will join as a viewer', () => {
    expect(getRoleNotice({ email: 'a@b.com', exists: false, blocked: false })).toEqual({
      kind: 'info',
      text: COPY.addUser.newPerson,
    });
  });

  it.each([
    [ACCESS_ROLE.EDITOR, 'Editor'],
    [ACCESS_ROLE.VIEWER, 'Viewer'],
    [ACCESS_ROLE.CUSTOMER_ADMIN, 'Customer administrator'],
  ])('shows the %s role a person already has', (role, label) => {
    expect(getRoleNotice({ email: 'a@b.com', exists: true, role, blocked: false })).toEqual({
      kind: 'info',
      text: COPY.addUser.existing(label),
    });
  });

  it('says an existing person keeps their role when the role is not shown', () => {
    expect(getRoleNotice({ email: 'a@b.com', exists: true, blocked: false })).toEqual({
      kind: 'info',
      text: COPY.addUser.existingRoleHidden,
    });
  });

  it('refuses a blocked person with the message to contact an administrator', () => {
    expect(getRoleNotice({ email: 'a@b.com', exists: true, blocked: true })).toEqual({
      kind: 'error',
      text: 'This user cannot be added to the project. Contact your administrator.',
    });
  });
});
