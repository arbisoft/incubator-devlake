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

import type { IProject } from '@/types';

type ProjectMetric = IProject['metrics'][number];

export const PROJECT_PLUGIN = {
  DORA: 'dora',
  LINKER: 'linker',
  ISSUE_TRACE: 'issue_trace',
  INSIGHTS: 'insights',
} as const;

// Always on: it stores the daily health values, so every project payload carries it.
export const INSIGHTS_METRIC = {
  pluginName: PROJECT_PLUGIN.INSIGHTS,
  pluginOption: {},
  enable: true,
} as const satisfies ProjectMetric;

const defaultProjectMetrics = [
  { pluginName: PROJECT_PLUGIN.DORA, pluginOption: {}, enable: true },
  { pluginName: PROJECT_PLUGIN.ISSUE_TRACE, pluginOption: {}, enable: true },
  INSIGHTS_METRIC,
] as const satisfies readonly ProjectMetric[];

export const buildNewProjectPayload = (name: string) => ({
  name,
  description: '',
  metrics: [...defaultProjectMetrics],
});
