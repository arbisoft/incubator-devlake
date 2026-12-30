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

import { stagesRow } from '../__tests__/fixtures';

import { stageInsight, stageTotal } from './stage-insight';

const previous = stagesRow({ window: 'previous', codingH: 20, pickupH: 10, reviewH: 10, deployH: 10 });

describe('stageInsight', () => {
  it.each([
    [
      'coding fell and total rose',
      { codingH: 10, pickupH: 25, reviewH: 10, deployH: 10 },
      'error',
      'Queue, not speed',
      'Coding fell 50% yet total lead time rose +10%. Pickup (wait) grew the most.',
    ],
    [
      'coding fell and total followed',
      { codingH: 10, pickupH: 10, reviewH: 10, deployH: 10 },
      'success',
      'Real gain',
      'Coding fell 50% and total lead time followed, down 20%.',
    ],
    [
      'coding fell and total barely moved',
      { codingH: 10, pickupH: 18, reviewH: 10, deployH: 10 },
      'neutral',
      'Queue share 58%',
      'Pickup and deploy waits are 58% of total cycle time.',
    ],
    [
      'coding steady',
      { codingH: 20, pickupH: 10, reviewH: 10, deployH: 10 },
      'neutral',
      'Queue share 40%',
      'Pickup and deploy waits are 40% of total cycle time.',
    ],
  ])('%s', (_name, hours, tone, tag, text) => {
    expect(stageInsight(stagesRow(hours), previous)).toEqual({ tone, tag, text });
  });

  it.each([
    ['Pickup (wait)', { pickupH: 20, reviewH: 20, deployH: 10 }],
    ['Review', { pickupH: 10, reviewH: 30, deployH: 10 }],
    ['Deploy (wait)', { pickupH: 2, reviewH: 2, deployH: 60 }],
  ])('names %s as the stage that grew the most', (stage, hours) => {
    const current = stagesRow({ codingH: 5, ...hours });
    expect(stageInsight(current, previous)?.text).toContain(`${stage} grew the most.`);
  });

  it('falls back to the queue share without a previous window', () => {
    expect(stageInsight(stagesRow(), undefined)?.tag).toBe('Queue share 50%');
  });

  it.each([
    ['no row', undefined],
    ['no PRs', stagesRow({ n: 0 })],
    ['no hours', stagesRow({ codingH: null, pickupH: null, reviewH: null, deployH: null })],
  ])('has no banner for %s', (_name, row) => {
    expect(stageInsight(row, previous)).toBeNull();
  });

  it('sums the four stages, null as zero', () => {
    expect(stageTotal(stagesRow({ codingH: null }))).toBe(30);
  });
});
