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

import { isValidElement } from 'react';
import { matchRoutes, type ShouldRevalidateFunctionArgs } from 'react-router-dom';
import { describe, expect, it } from 'vitest';

import { BLUEPRINT_VIEW, PATHS, PROJECT_TAB, ROUTE_SEGMENTS } from '@/config';
import {
  accessLoader,
  adminFeaturesLoader,
  BlueprintDetailPage,
  HomeRedirect,
  LAYOUT_ROUTE_ID,
  layoutLoader,
  layoutShouldRevalidate,
  ParamRedirect,
  ProjectDetailPage,
  SettingsActivity,
  SettingsAuthentication,
  SettingsUserManagement,
  ShellNotFound,
} from '@/routes';

import { routes } from './router';

const redirectTarget = (url: string): string | undefined => {
  const matches = matchRoutes(routes, url);
  const leaf = matches?.[matches.length - 1];
  const element = leaf?.route.element;
  if (!leaf || !isValidElement<{ to: (params: Record<string, string | undefined>) => string }>(element)) {
    return undefined;
  }
  return element.type === ParamRedirect ? element.props.to(leaf.params) : undefined;
};

const renderedBy = (url: string) => {
  const matches = matchRoutes(routes, url);
  const element = matches?.[matches.length - 1]?.route.element;
  return isValidElement(element) ? element.type : undefined;
};

describe('legacy redirects', () => {
  it.each([
    ['/access', PATHS.SETTINGS_USERS()],
    ['/settings', PATHS.SETTINGS_USERS()],
    ['/projects/demo', PATHS.PROJECT_TAB('demo', PROJECT_TAB.BLUEPRINT)],
    ['/projects/my%20project', PATHS.PROJECT_TAB('my project', PROJECT_TAB.BLUEPRINT)],
    ['/projects/demo/github-1', PATHS.PROJECT_BLUEPRINT_CONNECTION('demo', 'github-1')],
    ['/advanced/blueprints/7/github-1', PATHS.BLUEPRINT_CONNECTION(7, 'github', 1)],
  ])('%s resolves to a redirect to %s', (from, to) => {
    expect(redirectTarget(from)).toBe(to);
  });

  it.each(Object.values(PROJECT_TAB))('keeps the static %s tab out of the :unique redirect', (tab) => {
    expect(redirectTarget(PATHS.PROJECT_TAB('demo', tab))).toBeUndefined();
  });

  it('keeps the connection detail routes out of the :unique redirects', () => {
    expect(redirectTarget(PATHS.PROJECT_CONNECTION('demo', 'github', 1))).toBeUndefined();
    expect(redirectTarget(PATHS.BLUEPRINT_CONNECTION(7, 'github', 1))).toBeUndefined();
  });

  it('serves every project tab from the same page', () => {
    const pages = new Set(Object.values(PROJECT_TAB).map((tab) => renderedBy(PATHS.PROJECT_TAB('demo', tab))));
    expect(pages.size).toBe(1);
    expect(pages.has(undefined)).toBe(false);
  });

  it('serves the configuration views from their pages, not the :unique redirects', () => {
    const project = PATHS.PROJECT_BLUEPRINT_VIEW('demo', BLUEPRINT_VIEW.CONFIGURATION);
    const advanced = PATHS.BLUEPRINT_VIEW(7, BLUEPRINT_VIEW.CONFIGURATION);
    expect(redirectTarget(project)).toBeUndefined();
    expect(redirectTarget(advanced)).toBeUndefined();
    expect(renderedBy(project)).toBe(ProjectDetailPage);
    expect(renderedBy(advanced)).toBe(BlueprintDetailPage);
  });

  it.each([
    [PATHS.SETTINGS_USERS(), SettingsUserManagement],
    [PATHS.SETTINGS_GRAFANA_USERS(), SettingsUserManagement],
    [PATHS.SETTINGS_AUTHENTICATION(), SettingsAuthentication],
    [PATHS.SETTINGS_ACTIVITY(), SettingsActivity],
  ])('guards %s with the access loader and renders its page', (path, page) => {
    const matches = matchRoutes(routes, path) ?? [];
    expect(matches.some((match) => match.route.loader === accessLoader)).toBe(true);
    expect(renderedBy(path)).toBe(page);
  });
});

describe('landing redirects', () => {
  const toOf = (element: unknown) => (isValidElement<{ to: string }>(element) ? element.props.to : undefined);

  it('sends the app root and the layout index to the overview', () => {
    expect(toOf(routes.find(({ path }) => path === ROUTE_SEGMENTS.ROOT)?.element)).toBe(PATHS.OVERVIEW());
    const matches = matchRoutes(routes, '/') ?? [];
    expect(matches.find(({ route }) => route.loader === layoutLoader)?.route.id).toBe(LAYOUT_ROUTE_ID);
    expect(renderedBy('/')).toBe(HomeRedirect);
  });

  it.each([PATHS.OVERVIEW(), PATHS.OVERVIEW_DELIVERY()])('serves %s from the lazy overview route', (path) => {
    const matches = matchRoutes(routes, path) ?? [];
    expect(matches.some(({ route }) => typeof route.lazy === 'function')).toBe(true);
  });
});

describe('in-shell not found', () => {
  it.each(['/nothing-here', `${PATHS.SETTINGS_USERS()}/nothing-here`, '/projects/demo/nothing/here'])(
    'renders the shell 404 for %s inside the layout',
    (path) => {
      const matches = matchRoutes(routes, path) ?? [];
      expect(matches.some((match) => match.route.loader === layoutLoader)).toBe(true);
      expect(renderedBy(path)).toBe(ShellNotFound);
    },
  );

  it('runs the access loader before the settings 404', () => {
    const matches = matchRoutes(routes, `${PATHS.SETTINGS_USERS()}/nothing-here`) ?? [];
    expect(matches.some((match) => match.route.loader === accessLoader)).toBe(true);
  });
});

describe('API keys route', () => {
  it('is guarded by the admin features loader', () => {
    const matches = matchRoutes(routes, PATHS.APIKEYS()) ?? [];
    expect(adminFeaturesLoader).toBeTypeOf('function');
    expect(matches.some((match) => match.route.loader === adminFeaturesLoader)).toBe(true);
  });
});

describe('layout revalidation', () => {
  const revalidate = (from: string, to: string, formMethod?: string) =>
    layoutShouldRevalidate({
      currentUrl: new URL(`http://localhost${from}`),
      nextUrl: new URL(`http://localhost${to}`),
      formMethod,
      defaultShouldRevalidate: true,
    } as ShouldRevalidateFunctionArgs);

  it.each([
    ['/projects', '/projects?keyword=a', undefined, false],
    ['/projects', '/blueprints', undefined, true],
    ['/projects?keyword=a', '/projects?keyword=a', undefined, true],
    ['/projects', '/projects?keyword=a', 'POST', true],
  ])('skips layout reloads only for search changes on the same page (%s to %s, %s)', (from, to, method, expected) => {
    expect(revalidate(from, to, method)).toBe(expected);
  });

  it('wires the revalidation rule onto the layout route', () => {
    const matches = matchRoutes(routes, PATHS.PROJECTS()) ?? [];
    const layout = matches.find((match) => match.route.loader === layoutLoader);
    expect(layout?.route.shouldRevalidate).toBe(layoutShouldRevalidate);
  });
});

describe('Email History route', () => {
  it('is guarded by the admin features loader', () => {
    const matches = matchRoutes(routes, PATHS.EMAIL_HISTORY()) ?? [];
    expect(matches.some((match) => match.route.loader === adminFeaturesLoader)).toBe(true);
  });
});
