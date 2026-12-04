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
import type { TableColumnsType } from 'antd';
import { describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { LEVEL_ONE, LEVEL_ZERO, NOW } from './__tests__/fixtures';
import { getColumns } from './columns';
import { CATEGORY, COLUMN, COPY } from './constants';
import type { ScorecardTeam } from './types';

const OPTIONS = { now: NOW, sharing: () => false, onShare: vi.fn() };

const renderCell = (key: string, team: ScorecardTeam, options = OPTIONS) => {
  const column = getColumns(options).find((item) => item.key === key) as TableColumnsType<ScorecardTeam>[number];
  const value = 'dataIndex' in column ? team[column.dataIndex as keyof ScorecardTeam] : undefined;
  return renderWithTheme(<>{'render' in column && column.render?.(value, team, 0)}</>);
};

describe('Scorecard columns', () => {
  it('lists the team, both levels, the five categories and the share button, in order', () => {
    expect(getColumns(OPTIONS).map((item) => item.title)).toEqual([
      COPY.columns.team,
      COPY.columns.level,
      COPY.columns.previousLevel,
      COPY.categories.sonar,
      COPY.categories.pm,
      COPY.categories.vcs,
      COPY.categories.ai,
      COPY.categories.devops,
      COPY.columns.share,
    ]);
  });

  it('shows the current level with how long it has held', () => {
    renderCell(COLUMN.LEVEL, LEVEL_ONE);
    expect(screen.getByText(COPY.levelSince(1, '2026-12-08', 12))).toBeTruthy();
  });

  it('shows the failing syncs behind an icon that is reachable by keyboard, and nothing when healthy', () => {
    const { unmount } = renderCell(COLUMN.LEVEL, LEVEL_ONE);
    const icon = screen.getByRole('img', { name: COPY.failingSyncs(LEVEL_ONE.failingSyncs) });
    expect(icon.getAttribute('tabindex')).toBe('0');
    unmount();

    renderCell(COLUMN.LEVEL, LEVEL_ZERO);
    expect(screen.queryByRole('img', { name: COPY.failingSyncsPattern })).toBeNull();
  });

  it('shows the previous level', () => {
    renderCell(COLUMN.PREVIOUS_LEVEL, LEVEL_ZERO);
    expect(screen.getByText(COPY.level(1))).toBeTruthy();
  });

  it.each([
    [CATEGORY.SONAR, LEVEL_ONE, COPY.state.live, COPY.lastSeen('2026-12-19')],
    [CATEGORY.AI, LEVEL_ONE, COPY.state.atRisk, COPY.lastSeen('2026-12-03')],
    [CATEGORY.SONAR, LEVEL_ZERO, COPY.state.missing, COPY.never],
  ])('shows %s as a state label with its last seen date', (category, team, label, lastSeen) => {
    renderCell(category, team);
    expect(screen.getByText(label)).toBeTruthy();
    expect(screen.getByText(lastSeen)).toBeTruthy();
  });

  it('offers Share at Level 1 and above, and starts the share on click', () => {
    const onShare = vi.fn();
    renderCell(COLUMN.SHARE, LEVEL_ONE, { ...OPTIONS, onShare });
    fireEvent.click(screen.getByRole('button', { name: COPY.shareLabel('alpha') }));
    expect(onShare).toHaveBeenCalledWith(LEVEL_ONE);
  });

  it('leaves Share off at Level 0', () => {
    renderCell(COLUMN.SHARE, LEVEL_ZERO);
    expect(screen.queryByRole('button')).toBeNull();
  });
});
