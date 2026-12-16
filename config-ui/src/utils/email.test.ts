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

import { hasInvalidEmail, isValidDomain, isValidEmail, normalizeDomain, normalizeEmail } from './email';

describe('utils/email', () => {
  it('normalizes allowed-domain input before it is submitted', () => {
    expect(normalizeDomain(' Example.COM ')).toBe('example.com');
  });

  it('rejects invalid allowed-domain input locally', () => {
    expect(isValidDomain('example.com')).toBe(true);
    expect(isValidDomain('example')).toBe(true);
    expect(isValidDomain('')).toBe(false);
    expect(isValidDomain('example..com')).toBe(false);
    expect(isValidDomain('person@example.com')).toBe(false);
    expect(isValidDomain('@example.com')).toBe(false);
    expect(isValidDomain('[192.168.1.1]')).toBe(false);
    expect(isValidDomain('example.com.')).toBe(false);
  });

  it('rejects invalid email input locally', () => {
    expect(isValidEmail('person@example.com')).toBe(true);
    expect(isValidEmail('person@example')).toBe(true);
    expect(isValidEmail('@example.com')).toBe(false);
    expect(isValidEmail('person@example.com ')).toBe(true);
    expect(isValidEmail('person @example.com')).toBe(false);
    expect(isValidEmail('person@example..com')).toBe(false);
  });

  it.each([
    ['', false],
    ['   ', false],
    ['not-an-email', true],
    [' alice@example.com ', false],
  ])('marks %j as invalid only when something wrong was typed', (email, invalid) => {
    expect(hasInvalidEmail(email)).toBe(invalid);
  });

  it('normalizes an email', () => {
    expect(normalizeEmail(' Alice@Example.COM ')).toBe('alice@example.com');
  });
});
