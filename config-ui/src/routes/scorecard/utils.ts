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

import { formatTime } from '@/utils';

import type { CertificateContent } from './certificate';
import { CATEGORY_STATE, COPY, DATE_FORMAT, MIN_SHARE_LEVEL, MS_PER_DAY } from './constants';
import type { CategoryState, ScorecardCategory, ScorecardResponse, ScorecardTeam } from './types';

// getCategoryState says how fresh a category is. At risk comes first because the API also lists at risk
// categories as missing: they are not live.
export const getCategoryState = (team: ScorecardTeam, category: ScorecardCategory): CategoryState => {
  if (team.atRiskCategories.includes(category)) return CATEGORY_STATE.AT_RISK;
  if (team.missingCategories.includes(category)) return CATEGORY_STATE.MISSING;
  return CATEGORY_STATE.LIVE;
};

export const formatLastSeen = (lastSeen: string | null) =>
  lastSeen ? COPY.lastSeen(formatTime(lastSeen, DATE_FORMAT)) : COPY.never;

// daysSince counts whole days from a date to now, never below zero.
export const daysSince = (date: string, now: Date) =>
  Math.max(0, Math.floor((now.getTime() - new Date(date).getTime()) / MS_PER_DAY));

export const formatLevelSince = (team: ScorecardTeam, now: Date) =>
  COPY.levelSince(team.level, formatTime(team.levelChangedAt, DATE_FORMAT), daysSince(team.levelChangedAt, now));

export const canShare = (team: ScorecardTeam) => team.level >= MIN_SHARE_LEVEL;

export const sortTeams = (teams: ScorecardTeam[]) =>
  [...teams].sort((a, b) => a.projectName.localeCompare(b.projectName));

export const toCertificate = (
  { productName, publicUrl }: Pick<ScorecardResponse, 'productName' | 'publicUrl'>,
  { projectName, level }: ScorecardTeam,
): CertificateContent => ({ productName, publicUrl, projectName, level });
