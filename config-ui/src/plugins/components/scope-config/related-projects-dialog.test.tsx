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

const MINE = [{ name: 'mine', scopes: [{ scopeName: 'repo' }] }];

const renderDialog = (otherProjects: number, projects = MINE, withoutProject = false) =>
  renderWithTheme(
    <RelatedProjectsDialog
      open
      plugin="github"
      title="Edit"
      scopeName="repo"
      projects={projects}
      otherProjects={otherProjects}
      withoutProject={withoutProject}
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

  it.each([
    [1, "The change will apply to 1 project you can't see."],
    [2, "The change will apply to 2 projects you can't see."],
  ])('names the %i hidden projects alone when none is visible', (count, text) => {
    renderDialog(count, []);

    expect(screen.getByText(text)).toBeTruthy();
    expect(screen.queryByText(COPY.related.notice)).toBeNull();
    expect(screen.queryByText(COPY.related.others(count))).toBeNull();
  });

  const { alsoWithoutProject, notice, onlyOthers, others } = COPY.related;

  it.each([
    ['it alone', 0, [], true, [alsoWithoutProject], [onlyOthers(0), notice]],
    ['it and hidden projects', 2, [], true, [onlyOthers(2), alsoWithoutProject], [notice]],
    ['it and a visible project', 0, MINE, true, [notice, 'mine: repo', alsoWithoutProject], [others(0)]],
    ['a visible project only', 0, MINE, false, [notice], [alsoWithoutProject]],
  ])('says who uses the config, with %s', (_, otherProjects, projects, withoutProject, shown, hidden) => {
    renderDialog(otherProjects, projects, withoutProject);

    shown.forEach((text) => expect(screen.getByText(text)).toBeTruthy());
    hidden.forEach((text) => expect(screen.queryByText(text)).toBeNull());
  });

  it('gives a blueprint with no project a name', () => {
    renderDialog(0, [{ name: '', scopes: [{ scopeName: 'repo' }] }]);

    expect(screen.getByText(`${COPY.related.noProject}: repo`)).toBeTruthy();
  });
});
