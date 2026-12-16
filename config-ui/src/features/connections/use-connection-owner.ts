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
import { forRole } from '@/utils/role-copy';

import { OWNER_COPY, PROJECT_PARAM } from './constants';
import { getOwnerBlocker, toPresetProject } from './utils';

const NO_NAMES: string[] = [];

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

  const {
    data: names = NO_NAMES,
    ready: hasNames,
    pending: isLoadingNames,
    error: namesError,
  } = useRefreshData(async (signal) => (isVisible ? API.project.listNames(signal) : NO_NAMES), [isVisible, version]);
  const {
    data: savedName = '',
    ready: hasSavedName,
    pending: isLoadingSavedName,
    error: savedNameError,
  } = useRefreshData(
    async (signal) => {
      if (!isVisible || connectionId === undefined) return undefined;
      const { projectName } = await API.connectionOwner.get(plugin, connectionId, signal);
      return projectName;
    },
    [isVisible, plugin, connectionId, version],
  );

  // A choice belongs to the connection it was made for.
  const key = `${plugin}:${connectionId ?? ''}`;
  const [choice, setChoice] = useState<{ key: string; value: string }>();
  const selected = choice?.key === key ? choice.value : undefined;

  const original = isNew ? '' : savedName;
  const preset = isNew ? toPresetProject(names, searchParams.get(PROJECT_PARAM), isAdmin) : savedName;
  const value = selected ?? preset;
  const isOwnerKnown = isNew || hasSavedName;
  const isMissing = isVisible && !isAdmin && value === '';
  const hasNoProject = isMissing && hasNames && names.length === 0;

  const options = names.map((name) => ({ value: name, label: name }));

  return {
    isVisible,
    /** True once someone who must name a project turns out to be in none. */
    hasNoProject,
    /** True while someone who must name a project hasn't. */
    isMissing,
    /** Why the connection can't be saved yet. Left out while the projects load, or when they could not be loaded. */
    blockedReason: getOwnerBlocker({ isMissing, hasNames, hasNoProject }),
    /** What to send with the connection: the new owner, '' to remove the owner, or nothing when it stays the same. */
    projectName: isVisible && isOwnerKnown && value !== original ? value : undefined,
    reset: () => setChoice(undefined),
    field: {
      label: forRole(OWNER_COPY.label, isAdmin),
      description: isAdmin && value === '' && isOwnerKnown ? OWNER_COPY.noOwnerHint : undefined,
      required: !isAdmin,
      value,
      options: isAdmin ? [{ value: '', label: OWNER_COPY.noOwner }, ...options] : options,
      loading: isLoadingNames || (!isNew && isLoadingSavedName),
      disabled: !isOwnerKnown,
      failed: namesError !== undefined || savedNameError !== undefined,
      onRetry: refresh,
      onChange: (next: string) => setChoice({ key, value: next }),
    },
  };
};

export type ConnectionOwner = ReturnType<typeof useConnectionOwner>;
