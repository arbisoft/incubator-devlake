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

import { createContext } from 'react';

import { ACCESS_ROLE } from '@/api/access/constants';

import { getAccessPermissions, type AccessPermissions } from './access-permissions';

// The shell provides the signed-in person's permissions to every page. A component rendered outside the shell, as
// in a unit test, sees an administrator, so it shows all its controls.
export const AccessPermissionsContext = createContext<AccessPermissions>(
  getAccessPermissions({ role: ACCESS_ROLE.CUSTOMER_ADMIN }),
);
