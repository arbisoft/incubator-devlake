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
  { id: 1, name: 'first', ownerProject: 'p1' },
  { id: 2, name: 'second', ownerProject: 'p1' },
  { id: 3, name: 'other', ownerProject: 'p2' },
];
const [FIRST, SECOND] = WEBHOOKS;

const access = vi.hoisted(() => ({ isAdmin: false }));

vi.mock('@/features', () => ({ selectWebhooks: () => WEBHOOKS }));

vi.mock('@/hooks', () => ({
  useAppSelector: (selector: () => unknown) => selector(),
  useAccessPermissions: () => access,
}));

const pickAndSubmit = (multiple: boolean, names: string[]) => {
  const onSubmit = vi.fn();
  renderWithTheme(
    <SelectorDialog open saving={false} projectName="p1" multiple={multiple} onCancel={vi.fn()} onSubmit={onSubmit} />,
  );

  names.forEach((name) => fireEvent.click(screen.getByText(name)));
  fireEvent.click(screen.getByRole('button', { name: COPY.select.submit }));

  return onSubmit;
};

describe('SelectorDialog', () => {
  it.each([
    [['first', 'second'], SECOND],
    [['second', 'first'], FIRST],
  ])('submits only the last of %j when one webhook may be picked', (names, last) => {
    expect(pickAndSubmit(false, names)).toHaveBeenCalledWith([last]);
  });

  it('submits every pick when several may be picked', () => {
    expect(pickAndSubmit(true, ['first', 'second'])).toHaveBeenCalledWith([FIRST, SECOND]);
  });

  it.each([
    ['an editor only the project', false, null],
    ['an administrator every project', true, 'other'],
  ])("offers %s's webhooks", (_, isAdmin, otherProjects) => {
    access.isAdmin = isAdmin;
    renderWithTheme(<SelectorDialog open saving={false} projectName="p1" onCancel={vi.fn()} onSubmit={vi.fn()} />);

    expect(screen.getByText('first')).toBeTruthy();
    expect(screen.queryByText('other')?.textContent ?? null).toBe(otherProjects);
    access.isAdmin = false;
  });
});
