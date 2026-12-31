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

import { isAxiosError } from 'axios';

import { request, type RequestConfig } from '@/utils';

import {
  BUSY_STATUS,
  HEALTH_TIMEOUT_MS,
  INSIGHTS_BASE_PATH,
  QUERY_TIMEOUT_MS,
  RETRY_DELAY_MS,
  RETRY_JITTER_MS,
  UINT32_RANGE,
} from './constants';
import type { QueryId, QueryResult } from './query-types';
import type {
  Axis,
  DataTrustResponse,
  HealthResponse,
  HealthSettingKind,
  HealthSettingsRequest,
  HealthSettingsResponse,
  ProjectSettingsRequest,
  ProjectSettingsResponse,
  ProjectSummary,
  TrendResponse,
} from './types';

export * from './constants';
export * from './query-types';
export * from './types';

const jitterFraction = () => crypto.getRandomValues(new Uint32Array(1))[0] / UINT32_RANGE;

const waitOrAbort = (ms: number, signal?: AbortSignal) =>
  new Promise<void>((resolve, reject) => {
    if (signal?.aborted) {
      reject(signal.reason);
      return;
    }
    const onAbort = () => {
      clearTimeout(timer);
      reject(signal?.reason);
    };
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', onAbort);
      resolve();
    }, ms);
    signal?.addEventListener('abort', onAbort, { once: true });
  });

// GET with one retry after a 503 "busy" answer; other errors and an aborted wait are not retried.
const getWithRetry = async <T>(path: string, config: RequestConfig): Promise<T> => {
  try {
    return await request(path, config);
  } catch (error) {
    if (!isAxiosError(error) || error.response?.status !== BUSY_STATUS) throw error;
    await waitOrAbort(RETRY_DELAY_MS + jitterFraction() * RETRY_JITTER_MS, config.signal);
    return request(path, config);
  }
};

const projectPath = (project: string) => `${INSIGHTS_BASE_PATH}/health/projects/${encodeURIComponent(project)}`;
const settingsPath = (project: string) => `${INSIGHTS_BASE_PATH}/projects/${encodeURIComponent(project)}/settings`;
const HEALTH_SETTINGS_PATH = `${INSIGHTS_BASE_PATH}/health/settings`;

export const listProjects = (signal?: AbortSignal): Promise<ProjectSummary[]> =>
  getWithRetry(`${INSIGHTS_BASE_PATH}/projects`, { signal, timeout: QUERY_TIMEOUT_MS });

export const getHealth = (
  project: string,
  { axis, asOf }: { axis?: Axis; asOf?: string } = {},
  signal?: AbortSignal,
): Promise<HealthResponse> =>
  getWithRetry(projectPath(project), { data: { axis, asOf }, signal, timeout: HEALTH_TIMEOUT_MS });

export const getTrend = (
  project: string,
  axis: Axis,
  { asOf }: { asOf?: string } = {},
  signal?: AbortSignal,
): Promise<TrendResponse> =>
  getWithRetry(`${projectPath(project)}/axes/${axis}/trend`, { data: { asOf }, signal, timeout: HEALTH_TIMEOUT_MS });

export const getDataTrust = (project: string, signal?: AbortSignal): Promise<DataTrustResponse> =>
  getWithRetry(`${INSIGHTS_BASE_PATH}/data-trust/projects/${encodeURIComponent(project)}`, {
    signal,
    timeout: QUERY_TIMEOUT_MS,
  });

export const runQuery = <Row>(
  id: QueryId,
  project: string,
  params: Record<string, string | number> = {},
  signal?: AbortSignal,
): Promise<QueryResult<Row>> =>
  getWithRetry(`${INSIGHTS_BASE_PATH}/query`, {
    data: { ...params, query: id, projects: project },
    signal,
    timeout: QUERY_TIMEOUT_MS,
  });

export const getProjectSettings = (project: string, signal?: AbortSignal): Promise<ProjectSettingsResponse> =>
  getWithRetry(settingsPath(project), { signal, timeout: QUERY_TIMEOUT_MS });

export const putProjectSettings = (
  project: string,
  data: ProjectSettingsRequest,
  signal?: AbortSignal,
): Promise<ProjectSettingsResponse> => request(settingsPath(project), { method: 'PUT', data, signal });

export const getHealthSettings = (signal?: AbortSignal): Promise<HealthSettingsResponse> =>
  getWithRetry(HEALTH_SETTINGS_PATH, { signal, timeout: QUERY_TIMEOUT_MS });

export const putHealthSettings = (data: HealthSettingsRequest, signal?: AbortSignal): Promise<HealthSettingsResponse> =>
  request(HEALTH_SETTINGS_PATH, { method: 'PUT', data, signal });

export const resetHealthSetting = (
  kind: HealthSettingKind,
  key: string,
  signal?: AbortSignal,
): Promise<HealthSettingsResponse> =>
  request(`${HEALTH_SETTINGS_PATH}/${encodeURIComponent(kind)}/${encodeURIComponent(key)}`, {
    method: 'DELETE',
    signal,
  });
