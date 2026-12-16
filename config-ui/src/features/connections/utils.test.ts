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

import { getErrorResponse, isPickableFor, transformWebhook } from './utils';

describe('getErrorResponse', () => {
  it('reads the status and body of an axios-style error', () => {
    expect(getErrorResponse({ response: { status: 409, data: { code: 1 } } })).toEqual({
      status: 409,
      data: { code: 1 },
    });
  });

  it('tolerates a response with no usable body or status', () => {
    expect(getErrorResponse({ response: { data: 'text' } })).toEqual({ status: undefined, data: {} });
  });

  it('has nothing for an error without a response', () => {
    expect(getErrorResponse(new Error('Network Error'))).toBeUndefined();
    expect(getErrorResponse(undefined)).toBeUndefined();
  });
});

describe('isPickableFor', () => {
  it.each([
    ['any connection for an administrator', 'p2', true, true],
    ['an unowned connection for an administrator', '', true, true],
    ["the project's own connection for an editor", 'p1', false, true],
    ["another project's connection for an editor", 'p2', false, false],
    ['an unowned connection for an editor', '', false, false],
  ])('answers for %s', (_, ownerProject, isAdmin, expected) => {
    expect(isPickableFor({ ownerProject }, 'p1', isAdmin)).toBe(expected);
  });

  it('offers an editor nothing on a blueprint with no project', () => {
    expect(isPickableFor({ ownerProject: '' }, '', false)).toBe(false);
  });
});

describe('transformWebhook', () => {
  it('keeps the shared mark of a webhook', () => {
    expect(transformWebhook({ id: 1, name: 'w', shared: true, apiKey: { id: 2 } } as never).shared).toBe(true);
  });
});
