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
import { APIRequestContext, APIResponse, PlaywrightWorkerArgs, expect } from '@playwright/test';

import { getAdminSessionToken } from '../auth-helpers';

import { clearGrafanaOrphan, deleteGrafanaUserByEmail } from './api-grafana';
import { API_URL } from './env';
import { setGrafanaAdmin } from './grafana';
import { createGrafanaCleanupRegistry as createCleanupRegistry } from './grafana-cleanup';

export { createGrafanaUser, listGrafanaUsers } from './api-grafana';
export { deleteGrafanaAccountByEmail, grafanaPasswordLoginWorks, setGrafanaAdmin } from './grafana';

export function createGrafanaCleanupRegistry(api: APIRequestContext, playwright: PlaywrightWorkerArgs['playwright']) {
  return createCleanupRegistry({
    revokeAdmin: (email) => setGrafanaAdmin(playwright, email, false),
    deleteUser: (email) => deleteGrafanaUserByEmail(api, playwright, email),
    clearOrphan: (account) => clearGrafanaOrphan(api, account),
    deleteProject: (name) => deleteProject(api, name),
  });
}

const CSRF_TOKEN = 'e2e-csrf-token';

const E2E_PREFIX = 'e2e-';
const MILLISECONDS_PER_SECOND = 1000;
const DEFAULT_OTEL_RESTART_COOLDOWN_SECONDS = 30;
const OTEL_RESTART_COOLDOWN_MARGIN_MS = MILLISECONDS_PER_SECOND;
const configuredOtelRestartCooldown = Number(process.env.OTEL_RESTART_COOLDOWN_SECONDS);
const OTEL_RESTART_COOLDOWN_MS =
  (Number.isFinite(configuredOtelRestartCooldown) && configuredOtelRestartCooldown > 0
    ? configuredOtelRestartCooldown
    : DEFAULT_OTEL_RESTART_COOLDOWN_SECONDS) * MILLISECONDS_PER_SECOND;

export const waitForOtelRestartCooldown = () =>
  new Promise<void>((resolve) => setTimeout(resolve, OTEL_RESTART_COOLDOWN_MS + OTEL_RESTART_COOLDOWN_MARGIN_MS));

export const uniqueName = (label: string) =>
  `${E2E_PREFIX}${label}-${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;

export const DUMMY_TOKEN = 'e2e-dummy-token-not-real';

// Admin-authenticated request context against the DevLake API (session cookie plus double-submit CSRF).
export async function adminApi(playwright: PlaywrightWorkerArgs['playwright']): Promise<APIRequestContext> {
  return playwright.request.newContext({
    baseURL: API_URL,
    extraHTTPHeaders: {
      Cookie: `devlake_session=${getAdminSessionToken()}; devlake_csrf=${CSRF_TOKEN}`,
      'X-CSRF-Token': CSRF_TOKEN,
    },
  });
}

async function json<T>(res: APIResponse, what: string): Promise<T> {
  expect(res.ok(), `${what} failed with ${res.status()}`).toBe(true);
  return (await res.json()) as T;
}

// Result of a fetch made from inside a page, or of a response the page received.
export interface PageResponse<T = unknown> {
  status: number;
  body: T | null;
}

export interface ApiMessage {
  message?: string;
}

export interface LinkableProvider {
  providerKey: string;
}

export interface ApiConnection {
  id: number;
  name: string;
  endpoint: string;
  authMethod?: string;
  token?: string;
  customHeaders?: { key: string; value: string }[];
  [key: string]: unknown;
}

export async function createConnection(
  api: APIRequestContext,
  plugin: string,
  payload: Record<string, unknown>,
): Promise<ApiConnection> {
  return json(await api.post(`/plugins/${plugin}/connections`, { data: payload }), `create ${plugin} connection`);
}

export const createGithubConnection = (api: APIRequestContext, name: string, token = DUMMY_TOKEN) =>
  createConnection(api, 'github', {
    name,
    endpoint: 'https://api.github.com/',
    authMethod: 'AccessToken',
    token,
    rateLimitPerHour: 4500,
  });

export async function getConnection(
  api: APIRequestContext,
  plugin: string,
  id: number,
): Promise<ApiConnection | undefined> {
  const res = await api.get(`/plugins/${plugin}/connections/${id}`);
  if (res.status() === 404) {
    return undefined;
  }
  return json(res, `get ${plugin} connection ${id}`);
}

export async function listConnections(api: APIRequestContext, plugin: string): Promise<ApiConnection[]> {
  return json(await api.get(`/plugins/${plugin}/connections`), `list ${plugin} connections`);
}

export async function findConnectionByName(
  api: APIRequestContext,
  plugin: string,
  name: string,
): Promise<ApiConnection | undefined> {
  return (await listConnections(api, plugin)).find((c) => c.name === name);
}

async function deleteScope(
  api: APIRequestContext,
  plugin: string,
  connectionId: number,
  scopeId: string | number,
): Promise<void> {
  await api.delete(`/plugins/${plugin}/connections/${connectionId}/scopes/${scopeId}`, {
    params: { delete_data_only: 'false' },
  });
}

// A connection with scopes cannot be deleted, so remove its scopes first.
export async function deleteConnection(api: APIRequestContext, plugin: string, id: number): Promise<void> {
  const scopesRes = await api.get(`/plugins/${plugin}/connections/${id}/scopes`, { params: { pageSize: 100 } });
  if (scopesRes.ok()) {
    const { scopes } = (await scopesRes.json()) as ApiScopeList;
    for (const { scope } of scopes ?? []) {
      const scopeId = (scope.githubId ?? scope.id ?? scope.arn) as string | number | undefined;
      if (scopeId !== undefined) {
        await deleteScope(api, plugin, id, scopeId);
      }
    }
  }
  await api.delete(`/plugins/${plugin}/connections/${id}`);
}

// Deletes every connection of a plugin whose name starts with the e2e prefix (leftovers of a failed run).
export async function deleteConnectionsByPrefix(api: APIRequestContext, plugin: string): Promise<void> {
  for (const c of await listConnections(api, plugin)) {
    if (c.name.startsWith(E2E_PREFIX)) {
      await deleteConnection(api, plugin, c.id);
    }
  }
}

interface ApiScope {
  id?: string | number;
  githubId?: number;
  name?: string;
  fullName?: string;
  [key: string]: unknown;
}

export interface ApiScopeList {
  count: number;
  scopes: { scope: ApiScope; scopeConfig?: Record<string, unknown> }[];
}

export async function listScopes(api: APIRequestContext, plugin: string, connectionId: number): Promise<ApiScopeList> {
  return json(
    await api.get(`/plugins/${plugin}/connections/${connectionId}/scopes`, { params: { pageSize: 100 } }),
    'list scopes',
  );
}

// Raw GitHub repo scope so no remote call is needed; githubId is arbitrary.
export async function putGithubScope(
  api: APIRequestContext,
  connectionId: number,
  repo: { githubId: number; fullName: string },
): Promise<void> {
  const [owner, name] = repo.fullName.split('/');
  const res = await api.put(`/plugins/github/connections/${connectionId}/scopes`, {
    data: {
      data: [
        {
          connectionId,
          githubId: repo.githubId,
          name,
          fullName: repo.fullName,
          htmlUrl: `https://github.com/${repo.fullName}`,
          cloneUrl: `https://github.com/${repo.fullName}.git`,
          owner,
        },
      ],
    },
  });
  expect(res.ok(), `put github scope failed with ${res.status()}`).toBe(true);
}

export async function putAwsPipelineScope(
  api: APIRequestContext,
  connectionId: number,
  pipeline: { arn: string; name: string; region: string },
): Promise<void> {
  const res = await api.put(`/plugins/aws/connections/${connectionId}/scopes`, {
    data: { data: [{ connectionId, ...pipeline, pipelineType: 'V2' }] },
  });
  expect(res.ok(), `put aws scope failed with ${res.status()}`).toBe(true);
}

export interface ApiProject {
  name: string;
  description?: string;
  blueprint?: ApiBlueprint | null;
  metrics?: { pluginName: string; pluginOption: { prToIssueRegexp?: string }; enable: boolean }[];
  [key: string]: unknown;
}

export interface ApiBlueprint {
  id: number;
  name: string;
  cronConfig: string;
  isManual: boolean;
  skipOnFail?: boolean;
  timeAfter?: string | null;
  enable: boolean;
  connections: { pluginName: string; connectionId: number; scopes: { scopeId: string }[] }[];
  [key: string]: unknown;
}

export async function createProject(
  api: APIRequestContext,
  name: string,
  options: { description?: string } = {},
): Promise<ApiProject> {
  return json(
    await api.post('/projects', {
      data: {
        name,
        description: options.description ?? '',
        metrics: [{ pluginName: 'dora', pluginOption: '', enable: true }],
      },
    }),
    'create project',
  );
}

export async function getProject(api: APIRequestContext, name: string): Promise<ApiProject | undefined> {
  const res = await api.get(`/projects/${encodeURIComponent(name)}`);
  if (res.status() === 404) {
    return undefined;
  }
  return json(res, `get project ${name}`);
}

// Cancels any active pipeline first, since a project with a running pipeline cannot be removed.
export async function deleteProject(api: APIRequestContext, name: string): Promise<void> {
  const project = await getProject(api, name);
  if (!project) {
    return;
  }
  if (project.blueprint) {
    const blueprintId = project.blueprint.id;
    await cancelPipelinesOfBlueprint(api, blueprintId);
    await expect
      .poll(async () =>
        (await listBlueprintPipelines(api, blueprintId)).every((p) => isTerminalPipelineStatus(p.status)),
      )
      .toBe(true);
  }
  const res = await api.delete(`/projects/${encodeURIComponent(name)}`);
  expect(res.ok(), `delete project ${name} failed with ${res.status()}`).toBe(true);
}

export async function createBlueprint(
  api: APIRequestContext,
  name: string,
  options: {
    enable?: boolean;
    connections?: ApiBlueprint['connections'];
    mode?: string;
    plan?: unknown;
    isManual?: boolean;
  } = {},
): Promise<ApiBlueprint> {
  return json(
    await api.post('/blueprints', {
      data: {
        name,
        mode: options.mode ?? 'NORMAL',
        enable: options.enable ?? true,
        cronConfig: '0 0 * * *',
        isManual: options.isManual ?? false,
        skipOnFail: true,
        connections: options.connections ?? [],
        ...(options.plan === undefined ? {} : { plan: options.plan }),
      },
    }),
    `create blueprint ${name}`,
  );
}

export async function getBlueprint(api: APIRequestContext, blueprintId: number): Promise<ApiBlueprint> {
  return json(await api.get(`/blueprints/${blueprintId}`), `get blueprint ${blueprintId}`);
}

export async function setBlueprintConnections(
  api: APIRequestContext,
  blueprint: ApiBlueprint,
  connections: ApiBlueprint['connections'],
): Promise<ApiBlueprint> {
  return json(
    await api.patch(`/blueprints/${blueprint.id}`, { data: { ...blueprint, connections } }),
    `update blueprint ${blueprint.id}`,
  );
}

// A blueprint with no connections answers 400 yet still records a pipeline that completes at once.
export async function triggerBlueprint(api: APIRequestContext, blueprintId: number): Promise<void> {
  await api.post(`/blueprints/${blueprintId}/trigger`, { data: { skipCollectors: false, fullSync: false } });
  await expect.poll(async () => (await listBlueprintPipelines(api, blueprintId)).length).toBeGreaterThan(0);
}

export async function deleteBlueprint(api: APIRequestContext, blueprintId: number): Promise<void> {
  await cancelPipelinesOfBlueprint(api, blueprintId);
  await api.delete(`/blueprints/${blueprintId}`);
}

export async function listBlueprintsByKeyword(api: APIRequestContext, keyword: string): Promise<ApiBlueprint[]> {
  const res = await json<{ blueprints: ApiBlueprint[] }>(
    await api.get('/blueprints', { params: { type: 'ALL', keyword, pageSize: 100 } }),
    'list blueprints',
  );
  return res.blueprints ?? [];
}

export async function deleteBlueprintsByPrefix(api: APIRequestContext, prefix: string): Promise<void> {
  for (const blueprint of await listBlueprintsByKeyword(api, prefix)) {
    if (blueprint.name.startsWith(prefix)) {
      await deleteBlueprint(api, blueprint.id);
    }
  }
}

export interface ApiPipeline {
  id: number;
  name: string;
  status: string;
  blueprintId?: number;
  [key: string]: unknown;
}

const ACTIVE_PIPELINE_STATUSES = ['TASK_CREATED', 'TASK_PENDING', 'TASK_ACTIVE', 'TASK_RUNNING', 'TASK_RERUN'];

export async function listBlueprintPipelines(api: APIRequestContext, blueprintId: number): Promise<ApiPipeline[]> {
  const res = await json<{ pipelines: ApiPipeline[] }>(
    await api.get(`/blueprints/${blueprintId}/pipelines`, { params: { pageSize: 50 } }),
    'list blueprint pipelines',
  );
  return res.pipelines ?? [];
}

export async function getPipeline(api: APIRequestContext, id: number): Promise<ApiPipeline> {
  return json(await api.get(`/pipelines/${id}`), `get pipeline ${id}`);
}

async function cancelPipeline(api: APIRequestContext, id: number): Promise<void> {
  await api.delete(`/pipelines/${id}`);
}

export async function cancelPipelinesOfBlueprint(api: APIRequestContext, blueprintId: number): Promise<void> {
  for (const p of await listBlueprintPipelines(api, blueprintId)) {
    if (ACTIVE_PIPELINE_STATUSES.includes(p.status)) {
      await cancelPipeline(api, p.id);
    }
  }
}

export const isTerminalPipelineStatus = (status: string) => !ACTIVE_PIPELINE_STATUSES.includes(status);

export async function listWebhooks(api: APIRequestContext): Promise<{ id: number; name: string }[]> {
  return json(await api.get('/plugins/webhook/connections'), 'list webhooks');
}

export async function createWebhook(api: APIRequestContext, name: string): Promise<{ id: number; name: string }> {
  return json(await api.post('/plugins/webhook/connections', { data: { name } }), `create webhook ${name}`);
}

// Creates the webhooks and attaches them all to the project's blueprint, so the project lists that many connections.
export async function attachWebhooksToProject(
  api: APIRequestContext,
  projectName: string,
  webhookNames: string[],
): Promise<{ id: number; name: string }[]> {
  const webhooks: { id: number; name: string }[] = [];
  for (const name of webhookNames) {
    webhooks.push(await createWebhook(api, name));
  }
  const blueprint = (await getProject(api, projectName))?.blueprint;
  expect(blueprint, `project ${projectName} has a blueprint`).toBeTruthy();
  await setBlueprintConnections(
    api,
    blueprint as ApiBlueprint,
    webhooks.map(({ id }) => ({ pluginName: 'webhook', connectionId: id, scopes: [] })),
  );
  return webhooks;
}

export async function deleteWebhooksByPrefix(api: APIRequestContext): Promise<void> {
  for (const w of await listWebhooks(api)) {
    if (w.name.startsWith(E2E_PREFIX)) {
      await api.delete(`/plugins/webhook/connections/${w.id}`);
    }
  }
}

export interface ApiKey {
  id: string;
  name: string;
  allowedPath: string;
  expiredAt: string | null;
  [key: string]: unknown;
}

export async function listApiKeys(api: APIRequestContext): Promise<ApiKey[]> {
  const res = await json<{ apikeys: ApiKey[] }>(
    await api.get('/api-keys', { params: { pageSize: 100 } }),
    'list api keys',
  );
  return res.apikeys ?? [];
}

export async function createApiKey(api: APIRequestContext, name: string, expiredAt?: string): Promise<ApiKey> {
  return json(
    await api.post('/api-keys', { data: { name, expiredAt, allowedPath: '.*', type: 'devlake' } }),
    `create api key ${name}`,
  );
}

export async function deleteApiKeysByPrefix(api: APIRequestContext): Promise<void> {
  for (const key of await listApiKeys(api)) {
    if (key.name.startsWith(E2E_PREFIX)) {
      await api.delete(`/api-keys/${key.id}`);
    }
  }
}

export interface ApiScorecardTeam {
  projectName: string;
  level: number;
  previousLevel: number;
  missingCategories: string[];
  atRiskCategories: string[];
  failingSyncs: string;
  [key: string]: unknown;
}

export async function listScorecardTeams(api: APIRequestContext): Promise<ApiScorecardTeam[]> {
  const res = await json<{ teams: ApiScorecardTeam[] }>(await api.get('/scorecard'), 'get the scorecard');
  return res.teams;
}

// The status GET /scorecard answers a caller that has no session.
export async function scorecardStatusWithoutSession(playwright: PlaywrightWorkerArgs['playwright']): Promise<number> {
  const anonymous = await playwright.request.newContext({ baseURL: API_URL });
  try {
    return (await anonymous.get('/scorecard')).status();
  } finally {
    await anonymous.dispose();
  }
}

export interface ApiAccessUser {
  id: number;
  role: string;
  status: string;
  displayName: string;
  localLoginName?: string;
  hasLocalCredential: boolean;
  [key: string]: unknown;
}

// Pages through the visible (non-hidden) access directory, 50 users at a time.
export async function listAccessUsers(api: APIRequestContext): Promise<ApiAccessUser[]> {
  const users: ApiAccessUser[] = [];
  for (let page = 1; ; page++) {
    const body = await json<{ users: ApiAccessUser[]; count: number }>(
      await api.get('/access/users', { params: { page, pageSize: 50 } }),
      'list access users',
    );
    users.push(...(body.users ?? []));
    if (users.length >= body.count || (body.users ?? []).length === 0) {
      return users;
    }
  }
}

// Creates an email (SSO) user that signs in later; it works with or without local auth.
export async function createEmailUser(api: APIRequestContext, email: string): Promise<ApiAccessUser> {
  return json<ApiAccessUser>(await api.post('/access/users', { data: { email, role: 'member' } }), 'create email user');
}

export async function findAccessUserByLogin(
  api: APIRequestContext,
  loginName: string,
): Promise<ApiAccessUser | undefined> {
  return (await listAccessUsers(api)).find((u) => u.localLoginName === loginName);
}

export async function disableAccessUser(api: APIRequestContext, user: ApiAccessUser): Promise<ApiAccessUser> {
  return json<ApiAccessUser>(
    await api.patch(`/access/users/${user.id}`, { data: { role: user.role, status: 'disabled' } }),
    'disable access user',
  );
}

export interface ApiAuditEvent {
  id: number;
  action: string;
  actorEmail: string;
  targetEmail: string;
  detail: string;
}

export async function findAuditEventByTarget(
  api: APIRequestContext,
  targetEmail: string,
): Promise<ApiAuditEvent | undefined> {
  const events = await json<ApiAuditEvent[]>(await api.get('/access/audit-events'), 'list audit events');
  return events.find((event) => event.targetEmail === targetEmail);
}

export interface ApiOidcProvider {
  providerKey: string;
  enabled: boolean;
  [key: string]: unknown;
}

async function listOidcProviders(api: APIRequestContext): Promise<ApiOidcProvider[]> {
  return json(await api.get('/access/oidc-providers'), 'list oidc providers');
}

export async function findOidcProvider(
  api: APIRequestContext,
  providerKey: string,
): Promise<ApiOidcProvider | undefined> {
  return (await listOidcProviders(api)).find((p) => p.providerKey === providerKey);
}

export interface ApiOtelConnection {
  connection: { id: number; name: string; teamName: string; status: string; organizationId?: string | null };
  credentials: { id: number; status: string }[];
  projects: { name: string }[];
}

async function listOtelConnections(api: APIRequestContext): Promise<ApiOtelConnection[]> {
  return json(await api.get('/plugins/claude_otel/connections'), 'list otel connections');
}

export async function findOtelConnection(
  api: APIRequestContext,
  teamName: string,
): Promise<ApiOtelConnection | undefined> {
  return (await listOtelConnections(api)).find((it) => it.connection.teamName === teamName);
}

// Creates a Claude Code OTel connection placed under the given projects; its one-time credential is not returned.
export async function createOtelConnection(
  api: APIRequestContext,
  teamName: string,
  projectNames: string[],
): Promise<ApiOtelConnection> {
  return json(
    await api.post('/plugins/claude_otel/connections', { data: { teamName, projectNames } }),
    'create otel connection',
  );
}

// Revokes (when still active) and hides every connection of a team, so its projects can be deleted.
export async function retireOtelConnections(api: APIRequestContext, teamName: string): Promise<void> {
  const entries = (await listOtelConnections(api)).filter((it) => it.connection.teamName === teamName);
  for (const { connection } of entries) {
    if (connection.status === 'active') {
      await api.post(`/plugins/claude_otel/connections/${connection.id}/revoke`);
    }
    await api.post(`/plugins/claude_otel/connections/${connection.id}/hide`);
  }
}

// Credential statuses of a connection, sorted so a spec can compare them with toEqual.
export const otelCredentialStatuses = (entry: ApiOtelConnection | undefined): string[] =>
  (entry?.credentials ?? []).map((c) => c.status).sort();

export interface ApiOnboardStore {
  step: number;
  records: unknown[];
  done: boolean;
  projectName?: string;
  plugin?: string;
}

export async function getOnboardStore(api: APIRequestContext): Promise<ApiOnboardStore> {
  return json<ApiOnboardStore>(await api.get('/store/onboard'), 'reading the onboard store');
}

export async function setOnboardStore(api: APIRequestContext, value: ApiOnboardStore): Promise<void> {
  expect((await api.put('/store/onboard', { data: value })).ok(), 'seeding the onboard store').toBe(true);
}
