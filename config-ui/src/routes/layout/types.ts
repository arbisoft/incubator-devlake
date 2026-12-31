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

import type { ComponentType } from 'react';

import type { AccessCurrent, LinkableOIDCProvider } from '@/api/access';
import type { ThemeMode } from '@/theme/tokens';

import type { NAV_GATE } from './constants';

export type LayoutUser = {
  authenticated: boolean;
  name: string;
  email: string;
  authenticationMethod: 'local' | 'oidc' | '';
};

export type LayoutData = {
  version: string;
  plugins: string[];
  user: LayoutUser | null;
  access: AccessCurrent | null;
  insightsLoaded: boolean;
};

export type UseAccountMenuOptions = {
  version: string;
  user: LayoutUser | null;
  access: AccessCurrent | null;
  themeMode: ThemeMode;
  onSelectTheme: (mode: ThemeMode) => void;
  handleLogout: () => void;
};

export type IdentityLinkLocation = { key: string; search: string };

export type NavGate = (typeof NAV_GATE)[keyof typeof NAV_GATE];

export type NavMeta = {
  key: string;
  label: string;
  icon: ComponentType;
  gate?: NavGate;
};

export type NavVisibility = {
  access: AccessCurrent | null;
  copyrightHide: boolean;
  insightsLoaded: boolean;
};

export type AccountMenuState = {
  version: string;
  user: LayoutUser | null;
  linkableProviders: LinkableOIDCProvider[] | undefined;
  linkProvidersFailed: boolean;
  themeMode: ThemeMode;
};

export type AccountMenuHandlers = {
  onSelectTheme: (mode: ThemeMode) => void;
  onChangePassword: () => void;
  onLinkIdentity: (providerKey: string) => void;
  onSignOut: () => void;
};
