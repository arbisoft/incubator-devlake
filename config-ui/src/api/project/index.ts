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

import { encodeName } from '@/routes';
import type { IProject } from '@/types';
import { request } from '@/utils';

import type { AccessRole } from '../access';
import type { KeywordParams, SortParams } from '../types';
import { toSearchParams } from '../utils';

export type ListParams = Pagination &
  KeywordParams &
  SortParams<'name' | 'createdAt' | 'lastRunAt'> & {
    connection?: string[];
    lastRunStatus?: string[];
    namesOnly?: boolean;
  };

export const list = (data: ListParams, signal?: AbortSignal): Promise<{ count: number; projects: IProject[] }> =>
  request('/projects', { data: toSearchParams(data), signal });

/** The most projects a picker lists. */
const NAMES_LIMIT = 1000;

/** The names of the projects that the person may pick: every project for an administrator, else their own. */
export const listNames = async (signal?: AbortSignal): Promise<string[]> => {
  const { projects } = await list({ page: 1, pageSize: NAMES_LIMIT, namesOnly: true }, signal);
  return projects.map(({ name }) => name);
};

export const get = (name: string, signal?: AbortSignal): Promise<IProject> =>
  request(`/projects/${encodeName(name)}`, { signal });

export const checkName = (name: string) => request(`/projects/${encodeName(name)}/check`);

export const create = (data: Pick<IProject, 'name' | 'description' | 'metrics'>) =>
  request('/projects', {
    method: 'post',
    data,
  });

export const remove = (name: string) =>
  request(`/projects/${encodeName(name)}`, {
    method: 'delete',
  });

export const update = (name: string, data: Pick<IProject, 'name' | 'description' | 'metrics'>) =>
  request(`/projects/${encodeName(name)}`, {
    method: 'patch',
    data,
  });

export type ProjectUserRole = {
  email: string;
  /** True when the person already has a DevLake sign-in entry. */
  exists: boolean;
  /** The person's role when they exist and are not blocked. Adding them to a project never changes it. */
  role?: AccessRole;
  /** True when an administrator disabled or hid the person. They cannot be added to a project. */
  blocked: boolean;
};

export type AddProjectUserInput = { email: string; name?: string };

export type AddedProjectUser = {
  mapping: { projectName: string; email: string; role: AccessRole };
  /** False when the person was added but no invite email could be queued. */
  inviteQueued: boolean;
};

export const userRole = (name: string, email: string, signal?: AbortSignal): Promise<ProjectUserRole> =>
  request(`/projects/${encodeName(name)}/users/role`, { method: 'post', data: { email }, signal });

export const addUser = (name: string, data: AddProjectUserInput): Promise<AddedProjectUser> =>
  request(`/projects/${encodeName(name)}/users`, { method: 'post', data });
