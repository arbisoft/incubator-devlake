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

import { doraRow, tokenRow } from '../__tests__/fixtures';
import { CADENCE } from '../dora-constants';

import { buildPoints } from './dora-series';
import { buildMixRows } from './mix';
import { buildPeriods } from './periods';

const [first] = buildPeriods('2026-12-10T09:30:00Z', CADENCE.WEEKS_4);
const [point] = buildPoints(
  [first],
  [doraRow({ period: first.key, prsMerged: 10 })],
  [
    tokenRow({ period: first.key, model: 'claude-sonnet-4', inputTokens: 600, outputTokens: 0 }),
    tokenRow({ period: first.key, model: 'claude-sonnet-3', inputTokens: 200, outputTokens: 0 }),
    tokenRow({ period: first.key, model: 'gpt-5', inputTokens: 200, outputTokens: 0 }),
  ],
);
const name = (family: string) => family.toUpperCase();

describe('buildMixRows', () => {
  it('lists family rows with share and tokens per PR', () => {
    const rows = buildMixRows(point, name, new Set());
    expect(rows.map((row) => [row.name, row.tokens, row.share, row.perPr])).toEqual([
      ['SONNET', 800, 0.8, 80],
      ['OTHER', 200, 0.2, 20],
    ]);
  });

  it('puts the raw models of an expanded family under it, largest first', () => {
    const rows = buildMixRows(point, name, new Set(['sonnet'] as const));
    expect(rows.map((row) => row.id)).toEqual(['sonnet', 'sonnet:claude-sonnet-4', 'sonnet:claude-sonnet-3', 'other']);
  });
});
