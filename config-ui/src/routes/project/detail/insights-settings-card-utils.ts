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

import { INSIGHTS_CARD_COPY } from './insights-settings-card-copy';

const MAX_ENVIRONMENTS = 20;
const MAX_ENVIRONMENT_LENGTH = 64;
const LOCAL_ZONE = 'Local';
const UTC_ZONE = 'UTC';
// Intl.supportedValuesOf omits UTC and still lists some zones under their old names only.
const CURRENT_ZONE_NAMES = [
  'America/Nuuk',
  'Asia/Ho_Chi_Minh',
  'Asia/Kathmandu',
  'Asia/Kolkata',
  'Asia/Yangon',
  'Europe/Kyiv',
];
const C0_END = 0x1f;
const DELETE_CODE = 0x7f;
const C1_END = 0x9f;
const PROBLEMS_COPY = INSIGHTS_CARD_COPY.problems;

export type InsightsSettingsDraft = { timezone: string; environments: string[] };
export type InsightsSettingsProblems = { timezone?: string; environments?: string };

// C0 and C1 control characters, like unicode.IsControl.
const isControl = (char: string): boolean => {
  const code = char.charCodeAt(0);
  return code <= C0_END || (code >= DELETE_CODE && code <= C1_END);
};

const isKnownZone = (zone: string): boolean => {
  try {
    new Intl.DateTimeFormat('en-US', { timeZone: zone });
    return true;
  } catch {
    return false;
  }
};

// Trims every entry and drops later duplicates, ignoring case, as the backend does.
export const normalizeEnvironments = (environments: string[]): string[] => {
  const seen = new Set<string>();
  return environments
    .map((entry) => entry.trim())
    .filter((entry) => {
      const key = entry.toLowerCase();
      if (seen.has(key)) return false;
      seen.add(key);
      return true;
    });
};

const validateTimezone = (value: string): string | undefined => {
  const zone = value.trim();
  if (!zone) return PROBLEMS_COPY.timezoneRequired;
  if (zone === LOCAL_ZONE) return PROBLEMS_COPY.timezoneLocal;
  return isKnownZone(zone) ? undefined : PROBLEMS_COPY.timezoneUnknown;
};

const validateEnvironments = (environments: string[]): string | undefined => {
  const entries = normalizeEnvironments(environments);
  if (entries.length < 1 || entries.length > MAX_ENVIRONMENTS) return PROBLEMS_COPY.environmentCount(MAX_ENVIRONMENTS);
  if (entries.some((entry) => entry.length < 1 || [...entry].length > MAX_ENVIRONMENT_LENGTH)) {
    return PROBLEMS_COPY.environmentLength(MAX_ENVIRONMENT_LENGTH);
  }
  return entries.some((entry) => [...entry].some(isControl)) ? PROBLEMS_COPY.environmentControl : undefined;
};

// Mirrors the backend rules for a project's insights settings.
export const validateInsightsSettings = ({
  timezone,
  environments,
}: InsightsSettingsDraft): InsightsSettingsProblems => {
  const timezoneProblem = validateTimezone(timezone);
  const environmentsProblem = validateEnvironments(environments);
  return {
    ...(timezoneProblem && { timezone: timezoneProblem }),
    ...(environmentsProblem && { environments: environmentsProblem }),
  };
};

export const isInsightsDraftDirty = (
  draft: InsightsSettingsDraft,
  saved: { timezone: string; productionEnvironments: string[] },
): boolean => {
  const lower = (entries: string[]) => normalizeEnvironments(entries).map((entry) => entry.toLowerCase());
  const same = lower(draft.environments).join('\n') === lower(saved.productionEnvironments).join('\n');
  return draft.timezone.trim() !== saved.timezone || !same;
};

export const timezoneOptions = (current: string): string[] => {
  const platform = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [];
  const named = new Set([...platform, ...CURRENT_ZONE_NAMES.filter(isKnownZone)]);
  named.delete(UTC_ZONE);
  const zones = [UTC_ZONE, ...[...named].sort()];
  return current && !zones.includes(current) ? [current, ...zones] : zones;
};
