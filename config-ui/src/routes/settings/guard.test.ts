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

// Load the routes barrel first so the config/routes import cycle resolves as it does in the app.
import '@/routes';

import { ACCESS_ROLE } from '../../api/access';

import { canManageAccess, canManageAdminFeatures } from './guard';

describe('routes/settings/guard', () => {
  it('allows only customer administrators into access management', () => {
    expect(canManageAccess({ role: ACCESS_ROLE.CUSTOMER_ADMIN })).toBe(true);
    expect(canManageAccess({ role: ACCESS_ROLE.EDITOR })).toBe(false);
    expect(canManageAccess({ role: ACCESS_ROLE.VIEWER })).toBe(false);
    expect(canManageAccess({})).toBe(false);
    expect(canManageAccess(null)).toBe(false);
  });

  it('hides admin features from editors, viewers and when the access lookup failed', () => {
    expect(canManageAdminFeatures(null)).toBe(false);
    expect(canManageAdminFeatures({})).toBe(false);
    expect(canManageAdminFeatures({ role: ACCESS_ROLE.EDITOR })).toBe(false);
    expect(canManageAdminFeatures({ role: ACCESS_ROLE.VIEWER })).toBe(false);
    expect(canManageAdminFeatures({ role: ACCESS_ROLE.CUSTOMER_ADMIN })).toBe(true);
  });
});
