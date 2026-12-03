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

import { STATUS_TONE } from '@/ui/constants';

// The five categories of Level 1. Keys are the API's category names.
export const CATEGORY = { SONAR: 'sonar', PM: 'pm', VCS: 'vcs', AI: 'ai', DEVOPS: 'devops' } as const;

export const CATEGORY_ORDER = [CATEGORY.SONAR, CATEGORY.PM, CATEGORY.VCS, CATEGORY.AI, CATEGORY.DEVOPS] as const;

export const CATEGORY_STATE = { LIVE: 'live', AT_RISK: 'atRisk', MISSING: 'missing' } as const;

export const STATE_TONE = {
  [CATEGORY_STATE.LIVE]: STATUS_TONE.SUCCESS,
  [CATEGORY_STATE.AT_RISK]: STATUS_TONE.WARNING,
  [CATEGORY_STATE.MISSING]: STATUS_TONE.ERROR,
} as const;

export const COLUMN = {
  TEAM: 'team',
  LEVEL: 'level',
  PREVIOUS_LEVEL: 'previousLevel',
  SHARE: 'share',
} as const;

// The lowest level that has a certificate to share.
export const MIN_SHARE_LEVEL = 1;

export const DATE_FORMAT = 'YYYY-MM-DD';

export const MS_PER_DAY = 24 * 60 * 60 * 1000;

const formatDays = (days: number) => (days === 1 ? '1 day' : `${days} days`);

export const COPY = {
  title: 'Scorecard',
  description: "Every team's level, worked out once a day from the data DevLake receives.",
  tableLabel: 'Team levels',
  columns: {
    team: 'Team',
    level: 'Current level',
    previousLevel: 'Previous level',
    share: 'Share',
  },
  categories: {
    sonar: 'Code quality',
    pm: 'Project management',
    vcs: 'Version control',
    ai: 'AI usage',
    devops: 'DevOps',
  },
  state: { live: 'Live', atRisk: 'At risk', missing: 'Missing' },
  lastSeen: (date: string) => `Last seen ${date}`,
  never: 'Never seen',
  level: (level: number) => `Level ${level}`,
  levelSince: (level: number, date: string, days: number) =>
    `Level ${level} \u00b7 since ${date} (${formatDays(days)})`,
  failingSyncs: (syncs: string) => `Failing syncs: ${syncs}`,
  failingSyncsPattern: /^Failing syncs: /,
  share: 'Share',
  shareLabel: (team: string) => `Share the certificate of ${team}`,
  shared: (team: string) => `Certificate of ${team} downloaded.`,
  shareFailed: 'The certificate could not be created. Reload the page and try again.',
  empty: { title: 'No teams yet', description: 'Teams appear here after the first daily evaluation.' },
};
