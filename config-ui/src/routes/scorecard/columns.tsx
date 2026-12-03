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

import { DownloadOutlined } from '@ant-design/icons';
import { Button, type TableColumnsType } from 'antd';

import { StatusBadge } from '@/ui';

import { FailingSyncsIcon } from './components';
import { CATEGORY_ORDER, COLUMN, COPY, STATE_TONE } from './constants';
import { LevelCell, Muted } from './styled';
import type { ScorecardColumnsOptions, ScorecardTeam } from './types';
import { canShare, formatLastSeen, formatLevelSince, getCategoryState } from './utils';

export const getColumns = ({ now, sharing, onShare }: ScorecardColumnsOptions): TableColumnsType<ScorecardTeam> => [
  { key: COLUMN.TEAM, title: COPY.columns.team, dataIndex: 'projectName' },
  {
    key: COLUMN.LEVEL,
    title: COPY.columns.level,
    render: (_, team) => (
      <LevelCell>
        {formatLevelSince(team, now)}
        {team.failingSyncs && <FailingSyncsIcon syncs={team.failingSyncs} />}
      </LevelCell>
    ),
  },
  {
    key: COLUMN.PREVIOUS_LEVEL,
    title: COPY.columns.previousLevel,
    render: (_, team) => COPY.level(team.previousLevel),
  },
  ...CATEGORY_ORDER.map((category) => ({
    key: category,
    title: COPY.categories[category],
    render: (_: unknown, team: ScorecardTeam) => {
      const state = getCategoryState(team, category);
      return (
        <>
          <StatusBadge tone={STATE_TONE[state]} label={COPY.state[state]} variant="dot" />
          <Muted>{formatLastSeen(team.lastSeen[category])}</Muted>
        </>
      );
    },
  })),
  {
    key: COLUMN.SHARE,
    title: COPY.columns.share,
    render: (_, team) =>
      canShare(team) && (
        <Button
          size="small"
          icon={<DownloadOutlined />}
          aria-label={COPY.shareLabel(team.projectName)}
          loading={sharing(team.projectName)}
          onClick={() => onShare(team)}
        >
          {COPY.share}
        </Button>
      ),
  },
];
