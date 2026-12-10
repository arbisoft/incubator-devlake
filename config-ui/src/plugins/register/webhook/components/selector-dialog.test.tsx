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

import { fireEvent, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY } from '../constants';

import { SelectorDialog } from './selector-dialog';

const WEBHOOKS = [
  { id: 1, name: 'first' },
  { id: 2, name: 'second' },
];

vi.mock('@/features', () => ({ selectWebhooks: () => WEBHOOKS }));

vi.mock('@/hooks', () => ({ useAppSelector: (selector: () => unknown) => selector() }));

const pickAndSubmit = (multiple: boolean, names: string[]) => {
  const onSubmit = vi.fn();
  renderWithTheme(<SelectorDialog open saving={false} multiple={multiple} onCancel={vi.fn()} onSubmit={onSubmit} />);

  names.forEach((name) => fireEvent.click(screen.getByText(name)));
  fireEvent.click(screen.getByRole('button', { name: COPY.select.submit }));

  return onSubmit;
};

describe('SelectorDialog', () => {
  it.each([
    [['first', 'second'], WEBHOOKS[1]],
    [['second', 'first'], WEBHOOKS[0]],
  ])('submits only the last of %j when one webhook may be picked', (names, last) => {
    expect(pickAndSubmit(false, names)).toHaveBeenCalledWith([last]);
  });

  it('submits every pick when several may be picked', () => {
    expect(pickAndSubmit(true, ['first', 'second'])).toHaveBeenCalledWith(WEBHOOKS);
  });
});
