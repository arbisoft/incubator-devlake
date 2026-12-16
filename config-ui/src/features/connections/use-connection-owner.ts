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

import { useState } from 'react';
import { useSearchParams } from 'react-router-dom';

import API from '@/api';
import { OTEL_INTEGRATION_KEY } from '@/api/otel/constants';
import { useAccessPermissions, useRefreshData } from '@/hooks';
import { useRefreshVersion } from '@/ui';

import { OWNER_COPY, OWNER_PROJECTS_LIMIT, PROJECT_PARAM } from './constants';
import { toPresetProject } from './utils';

type ConnectionOwnerOptions = {
  plugin: string;
  /** Left out for a connection that doesn't exist yet. */
  connectionId?: ID;
  enabled?: boolean;
};

/**
 * The owner project of a connection, as a form field. Everyone picks it for a new connection; only an
 * administrator sees and changes it afterwards.
 */
export const useConnectionOwner = ({ plugin, connectionId, enabled = true }: ConnectionOwnerOptions) => {
  const { isAdmin } = useAccessPermissions();
  const [searchParams] = useSearchParams();
  const isNew = connectionId === undefined;
  // Claude Code OTel keeps its own list of projects per connection, so it has no owner project
  const isVisible = enabled && plugin !== OTEL_INTEGRATION_KEY && (isAdmin || isNew);
  const { version, refresh } = useRefreshVersion();

  const projects = useRefreshData(
    async (signal) => {
      if (!isVisible) return [];
      const query = { page: 1, pageSize: OWNER_PROJECTS_LIMIT, namesOnly: true };
      const response = await API.project.list(query, signal);
      return response.projects.map(({ name }) => name);
    },
    [isVisible, version],
  );
  const saved = useRefreshData(
    async (signal) => {
      if (!isVisible || connectionId === undefined) return undefined;
      const owner = await API.connectionOwner.get(plugin, connectionId, signal);
      return owner.projectName;
    },
    [isVisible, plugin, connectionId, version],
  );

  // A choice belongs to the connection it was made for.
  const key = `${plugin}:${connectionId ?? ''}`;
  const [choice, setChoice] = useState<{ key: string; value: string }>();
  const selected = choice?.key === key ? choice.value : undefined;

  const names = projects.data ?? [];
  const requested = searchParams.get(PROJECT_PARAM);
  const preset = toPresetProject(names, requested, isAdmin);
  const value = selected ?? (isNew ? preset : (saved.data ?? ''));

  const options = names.map((name) => ({ value: name, label: name }));

  return {
    isVisible,
    /** True once someone who must name a project turns out to be in none. */
    hasNoProject: isVisible && isNew && !isAdmin && projects.ready && names.length === 0,
    /** True while someone who must name a project hasn't. */
    isMissing: isVisible && !isAdmin && value === '',
    /** What to send when the connection is created. */
    projectName: isVisible && isNew && value !== '' ? value : undefined,
    isChanged: isVisible && !isNew && saved.ready && selected !== undefined && selected !== saved.data,
    save: async () => {
      if (connectionId !== undefined) await API.connectionOwner.update(plugin, connectionId, value);
    },
    reset: () => setChoice(undefined),
    field: {
      label: isAdmin ? OWNER_COPY.label.admin : OWNER_COPY.label.member,
      required: !isAdmin,
      value,
      options: isAdmin ? [{ value: '', label: OWNER_COPY.noOwner }, ...options] : options,
      loading: projects.pending || (!isNew && saved.pending),
      disabled: !isNew && !saved.ready,
      failed: projects.error !== undefined || saved.error !== undefined,
      onRetry: refresh,
      onChange: (next: string) => setChoice({ key, value: next }),
    },
  };
};
