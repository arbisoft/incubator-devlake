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

import { getPluginConfig } from '@/plugins';
import { IConnectionAPI, IConnection, IConnectionStatus, IWebhookAPI, IWebhook } from '@/types';

import { OWNER_COPY } from './constants';

export const transformConnection = (plugin: string, connection: IConnectionAPI): IConnection => {
  const config = getPluginConfig(plugin);
  return {
    ...connection,
    unique: `${plugin}-${connection.id}`,
    plugin,
    pluginName: config.name,
    status: IConnectionStatus.IDLE,
    endpoint: connection.endpoint,
    apiKey: connection.apiKey,
    authMethod: connection.authMethod,
    token: connection.token ?? connection.apiKey,
    username: connection.username,
    password: connection.password,
    appId: connection.appId,
    secretKey: connection.secretKey,
    dbUrl: connection.dbUrl,
    proxy: connection.proxy,
    rateLimitPerHour: connection.rateLimitPerHour,
    organization: connection.organization,
    workspaceSlug: connection.workspaceSlug,
    customHeaders: connection.customHeaders,
  };
};

export const transformWebhook = (connection: IWebhookAPI): IWebhook => {
  return {
    id: connection.id,
    name: connection.name,
    ownerProject: connection.ownerProject,
    shared: connection.shared,
    postIssuesEndpoint: connection.postIssuesEndpoint,
    closeIssuesEndpoint: connection.closeIssuesEndpoint,
    postPipelineDeployTaskEndpoint: connection.postPipelineDeployTaskEndpoint,
    postPullRequestsEndpoint: connection.postPullRequestsEndpoint,
    apiKeyId: connection.apiKey?.id,
  };
};

/**
 * Whether a project's picker may offer the connection. The list holds the connections of all of an Editor's
 * projects, and a project's blueprint takes only its own from them.
 */
export const isPickableFor = (
  { ownerProject }: Pick<IConnectionAPI, 'ownerProject'> | Pick<IWebhook, 'ownerProject'>,
  projectName: string,
  isAdmin: boolean,
): boolean => isAdmin || (projectName !== '' && ownerProject === projectName);

/** The project a new connection starts with: the one asked for, else the only one of someone who must name one. */
export const toPresetProject = (names: string[], requested: string | null, isAdmin: boolean): string => {
  if (requested && names.includes(requested)) return requested;
  return !isAdmin && names.length === 1 ? names[0] : '';
};

type OwnerState = { isMissing: boolean; hasNames: boolean; hasNoProject: boolean };

/** Why someone who must name a project can't save yet. Says nothing until their projects are known. */
export const getOwnerBlocker = ({ isMissing, hasNames, hasNoProject }: OwnerState) => {
  if (!isMissing || !hasNames) return undefined;
  return hasNoProject ? OWNER_COPY.noProject : OWNER_COPY.required;
};

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null;

export const getErrorResponse = (error: unknown): { status?: number; data: Record<string, unknown> } | undefined => {
  if (!isRecord(error) || !isRecord(error.response)) return undefined;
  const { status, data } = error.response;
  return { status: typeof status === 'number' ? status : undefined, data: isRecord(data) ? data : {} };
};
