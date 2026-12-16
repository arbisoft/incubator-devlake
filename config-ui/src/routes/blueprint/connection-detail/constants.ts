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

import { ACCESS_ERROR_CODE } from '@/api/access/constants';
import { BLUEPRINT_ERROR_MAP, OWNER_COPY } from '@/features/connections/constants';

export const FOLLOW_UP = { SCOPES: 'scopes', REMOVAL: 'removal' } as const;

export const COPY = {
  breadcrumbs: {
    projects: 'Projects',
    blueprint: 'Blueprint',
    advanced: 'Advanced',
    blueprints: 'Blueprints',
    configurations: 'Configurations',
    editScope: 'Edit Data Scope',
  },
  title: (connection: string) => `Edit Data Scope — ${connection}`,
  description: {
    prefix: 'To manage the full data scope and scope config for this connection, go to the',
    link: 'connection detail page',
  },
  target: {
    project: (name: string) => `project ${name}`,
    advanced: (name: string) => `blueprint ${name}`,
  },
  manage: { action: 'Manage data scope', title: 'Manage Data Scope' },
  missing: {
    description: 'This connection could not be found. It may have been deleted.',
    removable: 'This connection could not be found. It may have been deleted. You can remove it here.',
  },
  scopes: {
    empty: {
      title: 'No data scopes',
      description: 'This connection has no data scope in this blueprint. Use Manage data scope to add some.',
    },
  },
  remove: {
    action: 'Remove connection',
    title: (connection: string) => `Remove ${connection}?`,
    description: (connection: string, target: string) =>
      `This removes ${connection} and its data scopes from ${target}. Historical data is kept.`,
    adminOnlyReturn: 'This project does not own the connection, so only an administrator can add it back.',
    confirm: 'Remove connection',
  },
  followUp: {
    title: 'Data Scope Changed',
    description: 'Re-collect the data to get the project metrics updated?',
    confirm: 'Recollect data',
    cancel: 'Later',
  },
  messages: { removed: 'Remove connection successful.' },
  errors: {
    load: 'The connection could not be loaded.',
    update: 'The data scope could not be saved. Try again in a moment.',
    remove: 'The connection could not be removed. Try again in a moment.',
  },
  noBlueprint: {
    title: 'No blueprint',
    description: 'This project has no blueprint, so there is no connection to edit.',
  },
};

/** Removing adds nothing, so a connection that is refused also means that the page holds an old copy of the blueprint. */
export const REMOVE_ERROR_MAP: Record<string, string> = {
  ...BLUEPRINT_ERROR_MAP,
  [ACCESS_ERROR_CODE.CONNECTION_NOT_IN_PROJECT]: OWNER_COPY.blueprintChanged,
};
