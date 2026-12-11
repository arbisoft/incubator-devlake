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

import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { COPY } from './constants';
import { RelatedProjectsDialog } from './related-projects-dialog';

vi.mock('../connection-modal', () => ({
  ConnectionModal: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

const renderDialog = (otherProjects: number) =>
  renderWithTheme(
    <RelatedProjectsDialog
      open
      plugin="github"
      title="Edit"
      scopeName="repo"
      projects={[{ name: 'mine', scopes: [{ scopeName: 'repo' }] }]}
      otherProjects={otherProjects}
      onCancel={vi.fn()}
      onContinue={vi.fn()}
      onDuplicate={vi.fn()}
    />,
  );

describe('RelatedProjectsDialog', () => {
  it.each([
    [1, "and 1 other project you can't see"],
    [3, "and 3 other projects you can't see"],
  ])('counts %i projects the caller cannot see', (count, text) => {
    renderDialog(count);

    expect(screen.getByText(text)).toBeTruthy();
  });

  it('says nothing about other projects when there are none', () => {
    renderDialog(0);

    expect(screen.queryByText(COPY.related.others(0))).toBeNull();
  });
});
