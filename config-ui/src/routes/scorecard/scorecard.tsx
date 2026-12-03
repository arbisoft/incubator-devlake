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

import { useMemo } from 'react';

import API from '@/api';
import { useRefreshData } from '@/hooks';
import { DataTable, ListPage, PageHeader, buildListEmpty, usePendingKeys, useRefreshVersion } from '@/ui';
import { operator } from '@/utils';

import { downloadCertificate } from './certificate';
import { getColumns } from './columns';
import { COPY } from './constants';
import type { ScorecardTeam } from './types';
import { sortTeams, toCertificate } from './utils';

export const Scorecard = () => {
  const { title, description, tableLabel, empty: emptyCopy } = COPY;
  const { version, refresh } = useRefreshVersion();
  const { data, ready, error } = useRefreshData((signal) => API.scorecard.list(signal), [version]);
  const { begin, end, isPending } = usePendingKeys();
  const teams = useMemo(() => sortTeams(data?.teams ?? []), [data]);

  const columns = useMemo(() => {
    const share = async (team: ScorecardTeam) => {
      if (!data || !begin(team.projectName)) return;
      await operator(() => downloadCertificate(toCertificate(data, team)), {
        formatMessage: () => COPY.shared(team.projectName),
        formatReason: () => COPY.shareFailed,
      });
      end(team.projectName);
    };
    return getColumns({ now: new Date(), sharing: isPending, onShare: share });
  }, [data, begin, end, isPending]);

  const empty = buildListEmpty({
    failed: error !== undefined,
    onRetry: refresh,
    filtered: false,
    empty: emptyCopy,
    noResults: emptyCopy,
  });

  return (
    <ListPage>
      <PageHeader title={title} description={description} />
      <DataTable<ScorecardTeam>
        rowKey="projectName"
        ariaLabel={tableLabel}
        loading={!ready && error === undefined}
        columns={columns}
        dataSource={teams}
        pagination={false}
        empty={empty}
      />
    </ListPage>
  );
};
