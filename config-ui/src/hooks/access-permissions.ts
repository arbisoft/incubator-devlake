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

import type { AccessCurrent } from '@/api/access';
import { ACCESS_ROLE } from '@/api/access/constants';

export type AccessPermissions = {
  /** Sees and manages everything, including users, project settings and every project. */
  isAdmin: boolean;
  /** May create, edit, run and cancel. Viewers may not. */
  canWrite: boolean;
  /** May delete connections, scopes, blueprints and projects. Only administrators may. */
  canDelete: boolean;
};

// The backend enforces the same rules. These only decide which controls the screens show.
export const getAccessPermissions = (access: AccessCurrent | null | undefined): AccessPermissions => {
  const isAdmin = access?.role === ACCESS_ROLE.CUSTOMER_ADMIN;
  return { isAdmin, canWrite: isAdmin || access?.role === ACCESS_ROLE.EDITOR, canDelete: isAdmin };
};
