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
import { PATHS } from '@/config';
import { ROLE_OPTIONS } from '@/routes/settings/constants';

import { COPY } from './constants';
import type { LayoutData, LayoutUser } from './types';

export const getAccountLabels = (user: LayoutUser | null, access: AccessCurrent | null) => {
  const signedIn = user?.authenticated === true;
  const name = (signedIn && (user.name || user.email)) || COPY.account.fallbackName;
  const role =
    signedIn && access?.enabled ? ROLE_OPTIONS.find((option) => option.value === access.role)?.label : undefined;
  const email = signedIn && user.email !== name ? user.email : '';

  return { name, secondary: role ?? email };
};

export const parseEnvPlugins = (raw: string | undefined): string[] => (raw ?? '').split(',').filter(Boolean);

export const INSIGHTS_PLUGIN = 'insights';

// Overview needs the insights plugin and access management; a failed access lookup (null) keeps it.
export const homePath = ({ insightsLoaded, access }: Pick<LayoutData, 'insightsLoaded' | 'access'>) =>
  insightsLoaded && access?.enabled !== false ? PATHS.OVERVIEW() : PATHS.PROJECTS();
