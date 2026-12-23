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
import { APIRequestContext, expect } from '@playwright/test';

import type {
  ActionItemRow,
  DataTrustResponse,
  HealthResponse,
  HealthSettingKind,
  HealthSettingsResponse,
  ProjectSettingsRequest,
  ProjectSettingsResponse,
  TrendResponse,
} from '@/api/insights';

// Insights API helpers; the generous timeout covers a cold first health call.
const INSIGHTS = '/plugins/insights';
const SLOW_CALL_MS = 120_000;

const enc = encodeURIComponent;

async function json<T>(res: Awaited<ReturnType<APIRequestContext['get']>>, what: string): Promise<T> {
  expect(res.ok(), `${what} failed with ${res.status()}`).toBe(true);
  return (await res.json()) as T;
}

export async function listInsightsProjects(api: APIRequestContext): Promise<string[]> {
  const rows = await json<{ name: string }[]>(await api.get(`${INSIGHTS}/projects`), 'list insights projects');
  return rows.map(({ name }) => name);
}

// The project the page opens on: the first name, compared case-insensitively.
export const firstProjectByName = (names: string[]): string | undefined =>
  [...names].sort((a, b) => a.toLowerCase().localeCompare(b.toLowerCase()))[0];

export async function getInsightsHealth(
  api: APIRequestContext,
  project: string,
  axis?: string,
): Promise<HealthResponse> {
  const query = axis ? `?axis=${axis}` : '';
  return json(
    await api.get(`${INSIGHTS}/health/projects/${enc(project)}${query}`, { timeout: SLOW_CALL_MS }),
    `health of ${project}`,
  );
}

export async function getInsightsTrend(api: APIRequestContext, project: string, axis: string): Promise<TrendResponse> {
  return json(
    await api.get(`${INSIGHTS}/health/projects/${enc(project)}/axes/${axis}/trend`, { timeout: SLOW_CALL_MS }),
    `trend of ${project} ${axis}`,
  );
}

export async function getActionQueue(
  api: APIRequestContext,
  project: string,
  axis = 'all',
): Promise<{ rows: ActionItemRow[] }> {
  return json(
    await api.get(`${INSIGHTS}/query`, {
      params: { query: 'landing.action_queue', projects: project, axis, limit: 20, offset: 0 },
    }),
    `action queue of ${project}`,
  );
}

export async function getDataTrust(api: APIRequestContext, project: string): Promise<DataTrustResponse> {
  return json(await api.get(`${INSIGHTS}/data-trust/projects/${enc(project)}`), `data trust of ${project}`);
}

export async function getProjectInsightsSettings(
  api: APIRequestContext,
  project: string,
): Promise<ProjectSettingsResponse> {
  return json(await api.get(`${INSIGHTS}/projects/${enc(project)}/settings`), `insights settings of ${project}`);
}

export async function putProjectInsightsSettings(
  api: APIRequestContext,
  project: string,
  settings: ProjectSettingsRequest,
): Promise<void> {
  const res = await api.put(`${INSIGHTS}/projects/${enc(project)}/settings`, { data: settings });
  expect(res.ok(), `put insights settings of ${project} failed with ${res.status()}`).toBe(true);
}

async function getHealthSettings(api: APIRequestContext): Promise<HealthSettingsResponse> {
  return json(await api.get(`${INSIGHTS}/health/settings`), 'health settings');
}

export async function getMetricSetting(api: APIRequestContext, key: string) {
  return (await getHealthSettings(api)).metrics.find((metric) => metric.key === key);
}

// Scoring settings are global, so a spec that changes one removes the override here when it ends.
export async function resetHealthSetting(api: APIRequestContext, kind: HealthSettingKind, key: string): Promise<void> {
  const res = await api.delete(`${INSIGHTS}/health/settings/${enc(kind)}/${enc(key)}`);
  expect(res.ok(), `reset ${kind}/${key} failed with ${res.status()}`).toBe(true);
}
