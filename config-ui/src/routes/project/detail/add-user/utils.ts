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

import type { ProjectUserRole } from '@/api/project';
import { ROLE_LABEL } from '@/routes/settings/constants';

import { COPY } from '../constants';

export type RoleNotice = { kind: 'info' | 'error'; text: string };

// What the add-user screen tells the person about who they are adding. Adding someone never changes their role, so
// the screen shows the role they have, or the one a new person gets.
export const getRoleNotice = (lookup: ProjectUserRole | undefined): RoleNotice | undefined => {
  if (!lookup) return undefined;
  if (lookup.blocked) return { kind: 'error', text: COPY.addUser.blocked };
  if (!lookup.exists) return { kind: 'info', text: COPY.addUser.newPerson };
  // The role of an administrator is told to administrators only.
  if (!lookup.role) return { kind: 'info', text: COPY.addUser.existingRoleHidden };
  return { kind: 'info', text: COPY.addUser.existing(ROLE_LABEL[lookup.role]) };
};
