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

import { intersection } from 'lodash';
import { redirect, type ShouldRevalidateFunction } from 'react-router-dom';

import API from '@/api';
import { PATHS } from '@/config';
import { getRegisterPlugins } from '@/plugins';

import { INSIGHTS_PLUGIN, parseEnvPlugins } from './utils';

type Props = {
  request: Request;
};

export const layoutLoader = async ({ request }: Props) => {
  const user = await API.auth.userinfo().catch(() => null);

  if (user?.authenticated && user.mustChangePassword) {
    return redirect(PATHS.CHANGE_PASSWORD());
  }

  const onboard = await API.store.get('onboard');

  if (!onboard) {
    return redirect(PATHS.ONBOARD());
  }

  const envPlugins = parseEnvPlugins(import.meta.env.DEVLAKE_PLUGINS);
  const fePlugins = getRegisterPlugins().filter((plugin) => !envPlugins.length || envPlugins.includes(plugin));

  const [bePlugins, res, access] = await Promise.all([
    API.plugin.list(),
    API.version(request.signal),
    API.access.current().catch(() => null),
  ]);

  return {
    version: res.version,
    plugins: intersection(
      fePlugins,
      bePlugins.map((it) => it.plugin),
    ),
    user,
    access,
    insightsLoaded: bePlugins.some(({ plugin }) => plugin === INSIGHTS_PLUGIN),
  };
};

// A search-only change on the same page leaves the shell data unchanged
export const layoutShouldRevalidate: ShouldRevalidateFunction = ({
  currentUrl,
  nextUrl,
  formMethod,
  defaultShouldRevalidate,
}) =>
  !formMethod && currentUrl.pathname === nextUrl.pathname && currentUrl.search !== nextUrl.search
    ? false
    : defaultShouldRevalidate;
