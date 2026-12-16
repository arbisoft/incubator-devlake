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

import { COPY } from './constants';
import { SavedDialog } from './saved-dialog';

vi.mock('../connection-modal', () => ({
  ConnectionModal: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

const projects = [
  { name: 'p1', blueprintId: 3 },
  { name: '', blueprintId: 4 },
];

describe('SavedDialog', () => {
  it('names a blueprint with no project and runs it', () => {
    const onRun = vi.fn();
    renderWithTheme(
      <SavedDialog plugin="github" projects={projects} operating={false} onRun={onRun} onClose={vi.fn()} />,
    );

    expect(screen.getByText(COPY.related.noProject)).toBeTruthy();
    fireEvent.click(screen.getAllByRole('button', { name: COPY.saved.multipleAction })[1]);

    expect(onRun).toHaveBeenCalledWith(projects[1]);
  });
});
