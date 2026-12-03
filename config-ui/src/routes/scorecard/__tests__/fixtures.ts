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

import type { ScorecardResponse, ScorecardTeam } from '../types';

export const NOW = new Date('2026-12-20T12:00:00Z');

const SEEN = '2026-12-19T09:00:00Z';
const EVALUATED = '2026-12-20T00:05:00Z';

// A team at Level 1 whose AI data is at risk and whose Jira sync is failing.
export const LEVEL_ONE: ScorecardTeam = {
  projectName: 'alpha',
  level: 1,
  previousLevel: 0,
  levelChangedAt: '2026-12-08T10:00:00Z',
  lastEvaluatedAt: EVALUATED,
  missingCategories: ['ai'],
  atRiskCategories: ['ai'],
  failingSyncs: 'Jira (connection "Jira Cloud") failing since 2026-12-19',
  lastSeen: { sonar: SEEN, pm: SEEN, vcs: SEEN, ai: '2026-12-03T09:00:00Z', devops: SEEN },
};

// A team at Level 0 with no code quality data and healthy syncs.
export const LEVEL_ZERO: ScorecardTeam = {
  projectName: 'beta',
  level: 0,
  previousLevel: 1,
  levelChangedAt: EVALUATED,
  lastEvaluatedAt: EVALUATED,
  missingCategories: ['sonar'],
  atRiskCategories: [],
  failingSyncs: '',
  lastSeen: { sonar: null, pm: SEEN, vcs: SEEN, ai: SEEN, devops: SEEN },
};

export const RESPONSE: ScorecardResponse = {
  productName: 'Acme',
  publicUrl: 'https://devlake.example.com',
  teams: [LEVEL_ZERO, LEVEL_ONE],
};
