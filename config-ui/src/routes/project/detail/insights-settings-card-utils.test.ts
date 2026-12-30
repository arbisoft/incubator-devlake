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

import { describe, expect, it } from 'vitest';

import {
  isInsightsDraftDirty,
  normalizeEnvironments,
  timezoneOptions,
  validateInsightsSettings,
} from './insights-settings-card-utils';

const draft = (timezone: string, environments: string[]) => ({ timezone, environments });
const long = (length: number) => 'x'.repeat(length);

describe('validateInsightsSettings', () => {
  it.each([
    ['a valid draft', draft('Asia/Karachi', ['production']), []],
    ['an empty timezone', draft('', ['production']), ['timezone']],
    ['a blank timezone', draft('   ', ['production']), ['timezone']],
    ['the Local zone', draft('Local', ['production']), ['timezone']],
    ['an unknown zone', draft('Mars/Olympus', ['production']), ['timezone']],
    ['no environments', draft('UTC', []), ['environments']],
    ['only blank environments', draft('UTC', ['  ']), ['environments']],
    [
      '20 environments',
      draft(
        'UTC',
        Array.from({ length: 20 }, (_, i) => `env${i}`),
      ),
      [],
    ],
    [
      '21 environments',
      draft(
        'UTC',
        Array.from({ length: 21 }, (_, i) => `env${i}`),
      ),
      ['environments'],
    ],
    ['duplicates count once', draft('UTC', [...Array.from({ length: 20 }, (_, i) => `env${i}`), 'ENV1']), []],
    ['a 64 character entry', draft('UTC', [long(64)]), []],
    ['a 65 character entry', draft('UTC', [long(65)]), ['environments']],
    ['a control character', draft('UTC', ['pro\u0007d']), ['environments']],
    ['both wrong', draft('', []), ['environments', 'timezone']],
  ])('%s', (_name, input, expected) => {
    expect(Object.keys(validateInsightsSettings(input)).sort()).toEqual(expected);
  });
});

describe('normalizeEnvironments', () => {
  it.each([
    [
      [' prod ', 'staging'],
      ['prod', 'staging'],
    ],
    [['prod', 'PROD', 'Prod '], ['prod']],
    [[], []],
  ])('%j', (input, expected) => {
    expect(normalizeEnvironments(input)).toEqual(expected);
  });
});

describe('isInsightsDraftDirty', () => {
  const saved = { timezone: 'UTC', productionEnvironments: ['prod', 'live'] };

  it.each([
    ['the same values', draft('UTC', ['prod', 'live']), false],
    ['the same values in other case', draft('UTC', ['Prod', 'LIVE']), false],
    ['padding only', draft(' UTC ', [' prod', 'live ']), false],
    ['another timezone', draft('Asia/Karachi', ['prod', 'live']), true],
    ['an added entry', draft('UTC', ['prod', 'live', 'eu']), true],
    ['a removed entry', draft('UTC', ['prod']), true],
  ])('%s', (_name, input, expected) => {
    expect(isInsightsDraftDirty(input, saved)).toBe(expected);
  });
});

describe('timezoneOptions', () => {
  it('lists UTC first and once, with current zone names beside the old ones', () => {
    const zones = timezoneOptions('UTC');
    expect(zones[0]).toBe('UTC');
    expect(zones.filter((zone) => zone === 'UTC')).toHaveLength(1);
    expect(zones).toEqual(expect.arrayContaining(['Asia/Kolkata', 'Asia/Calcutta']));
  });

  it('lists the platform zones and keeps a saved zone the platform omits', () => {
    expect(timezoneOptions('Asia/Karachi')).toContain('Asia/Karachi');
    expect(timezoneOptions('Custom/Zone')[0]).toBe('Custom/Zone');
  });
});
