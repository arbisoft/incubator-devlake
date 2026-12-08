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

import { PIPELINE_STATUS_COPY } from '@/routes/pipeline/status-tone';
import { IPipelineStatus } from '@/types';

export const PROJECT_COLUMN = {
  NAME: 'name',
  CONNECTIONS: 'connections',
  READINESS: 'readiness',
  FREQUENCY: 'frequency',
  CREATED_AT: 'createdAt',
  LAST_RUN_AT: 'lastRunAt',
  LAST_RUN_STATUS: 'lastRunStatus',
  ACTION: 'action',
} as const;

export const PROJECT_FILTER = { CONNECTION: 'connection', LAST_RUN_STATUS: 'lastRunStatus' } as const;

export const LAST_RUN_STATUS_GROUP = {
  PENDING: 'pending',
  IN_PROGRESS: 'inProgress',
  SUCCEEDED: 'succeeded',
  PARTIAL: 'partial',
  FAILED: 'failed',
  CANCELLED: 'cancelled',
} as const;

export const LAST_RUN_STATUS_GROUP_STATUSES = {
  [LAST_RUN_STATUS_GROUP.PENDING]: [IPipelineStatus.CREATED],
  [LAST_RUN_STATUS_GROUP.IN_PROGRESS]: [IPipelineStatus.RUNNING, IPipelineStatus.RESUME, IPipelineStatus.RERUN],
  [LAST_RUN_STATUS_GROUP.SUCCEEDED]: [IPipelineStatus.COMPLETED],
  [LAST_RUN_STATUS_GROUP.PARTIAL]: [IPipelineStatus.PARTIAL],
  [LAST_RUN_STATUS_GROUP.FAILED]: [IPipelineStatus.FAILED],
  [LAST_RUN_STATUS_GROUP.CANCELLED]: [IPipelineStatus.CANCELLED],
} as const;

export const LAST_RUN_STATUS_OPTIONS = Object.values(LAST_RUN_STATUS_GROUP).map((group) => ({
  text: PIPELINE_STATUS_COPY[LAST_RUN_STATUS_GROUP_STATUSES[group][0]],
  value: group,
}));

export const PROJECT_METRICS = [
  { pluginName: 'dora', pluginOption: {}, enable: true },
  { pluginName: 'issue_trace', pluginOption: {}, enable: true },
];

export const NO_CONNECTIONS = 'N/A';
export const MAX_VISIBLE_CONNECTIONS = 5;
export const CONNECTION_ENTRY_KIND = { PLUGIN: 'plugin', OTEL: 'otel' } as const;

export const COPY = {
  title: 'Projects',
  tableLabel: 'Projects',
  searchPlaceholder: 'Search projects',
  newProject: 'New project',
  columns: {
    name: 'Project name',
    connections: 'Data connections',
    readiness: 'Readiness',
    frequency: 'Sync frequency',
    createdAt: 'Created at',
    lastRunAt: 'Last run completed at',
    lastRunStatus: 'Last run status',
    action: 'Action',
  },
  noConnections: NO_CONNECTIONS,
  otelPluginLabel: 'Claude Code OTel',
  moreConnections: (count: number) => `+${count}`,
  connectionsLabel: (names: string[]) => `Data connections: ${names.join(', ')}`,
  connectionsPopover: {
    title: 'Data connections',
    subtitle: (plugin: string, category: string) => `${plugin} · ${category}`,
  },
  readinessPopover: {
    projectSummary: (available: number, total: number) =>
      `${available} of ${total} signals available for this project.`,
  },
  configure: 'Project Configuration',
  empty: {
    title: 'No projects yet',
    description: 'Create a project to start collecting and analysing your engineering data.',
  },
  emptyRestricted: {
    title: 'No projects yet',
    description: 'You do not have access to any project yet. Ask an administrator to add you to one.',
  },
  noResults: {
    title: 'No projects match your search',
    description: 'Try a different project name.',
  },
  create: {
    title: 'Create a New Project',
    submit: 'Save',
    disabledReason: 'Enter a project name.',
    name: {
      label: 'Project name',
      description: 'Give your project a unique name with letters, numbers, -, _ or /',
      placeholder: 'Your Project Name',
    },
  },
};
