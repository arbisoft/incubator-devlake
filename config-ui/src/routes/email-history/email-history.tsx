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

import { useDebounce } from 'ahooks';
import { DatePicker } from 'antd';
import dayjs from 'dayjs';
import { useCallback, useMemo, useState } from 'react';

import API from '@/api';
import { useRefreshData } from '@/hooks';
import {
  DataTable,
  ListPage,
  ListToolbar,
  PageHeader,
  SEARCH_DEBOUNCE_MS,
  buildListEmpty,
  useListState,
  useRefreshVersion,
} from '@/ui';
import { operator } from '@/utils';

import { getColumns } from './columns';
import { EmailDrawer, MailStatusBanner } from './components';
import { COPY, DEFAULT_FILTERS, FILTER_PARAM, PROJECT_OPTIONS_LIMIT, SELECT_FILTERS } from './constants';
import { FilterSelect, ProjectSelect } from './styled';
import type { EmailHistoryItem, HistoryFilters, HistorySortKey } from './types';
import { useQueuedPoll } from './use-queued-poll';
import { buildHistoryQuery, buildProjectOptions, toDateRange, toOptions } from './utils';

export const EmailHistory = () => {
  const list = useListState<HistorySortKey, HistoryFilters>({ filters: DEFAULT_FILTERS });
  const { query: listQuery, filters, setFilter, setFilters, isFiltered } = list;
  const { projectName, from, to } = filters;
  const { projectName: projectLabel, from: fromLabel, to: toLabel } = COPY.filters;
  const {
    title,
    description,
    searchPlaceholder,
    tableLabel,
    empty: emptyCopy,
    noResults,
    banner: { testQueued },
  } = COPY;
  const { version, refresh } = useRefreshVersion();
  const [openId, setOpenId] = useState<number>();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [sending, setSending] = useState(false);

  const query = useMemo(() => buildHistoryQuery(listQuery, filters), [listQuery, filters]);
  const { data, ready, error } = useRefreshData((signal) => API.mail.history(query, signal), [version, query]);
  const { items = [], count = 0 } = data ?? {};
  useQueuedPoll(data, query, refresh);
  const { data: status, error: statusError } = useRefreshData((signal) => API.mail.status(signal), []);
  const [projectKeyword, setProjectKeyword] = useState('');
  const projectSearch = useDebounce(projectKeyword, { wait: SEARCH_DEBOUNCE_MS });
  const { data: projects } = useRefreshData(
    (signal) =>
      API.project.list({ keyword: projectSearch, page: 1, pageSize: PROJECT_OPTIONS_LIMIT, namesOnly: true }, signal),
    [projectSearch],
  );
  const projectOptions = useMemo(
    () =>
      buildProjectOptions(
        projectName,
        (projects?.projects ?? []).map(({ name }) => name),
      ),
    [projectName, projects],
  );

  const openRow = useCallback((row: EmailHistoryItem) => {
    setOpenId(row.id);
    setDrawerOpen(true);
  }, []);
  const columns = useMemo(() => getColumns(openRow), [openRow]);

  const sendTest = async () => {
    const [success] = await operator(() => API.mail.sendTest(), {
      setOperating: setSending,
      formatMessage: () => testQueued,
    });
    if (success) refresh();
  };

  const empty = buildListEmpty({
    failed: error !== undefined,
    onRetry: refresh,
    filtered: isFiltered,
    empty: emptyCopy,
    noResults,
  });

  const toolbarFilters = (
    <>
      {SELECT_FILTERS.map(({ param, choices }) => {
        const label = COPY.filters[param];
        return (
          <FilterSelect
            key={param}
            allowClear
            aria-label={label}
            placeholder={label}
            options={toOptions(choices)}
            value={filters[param] || undefined}
            onChange={(value) => setFilter(param, String(value ?? ''))}
          />
        );
      })}
      <ProjectSelect
        allowClear
        showSearch={{ filterOption: false, onSearch: setProjectKeyword }}
        aria-label={projectLabel}
        placeholder={projectLabel}
        options={projectOptions}
        value={projectName || undefined}
        onChange={(value) => setFilter(FILTER_PARAM.PROJECT, String(value ?? ''))}
        onOpenChange={(open) => !open && setProjectKeyword('')}
      />
      <DatePicker.RangePicker
        aria-label={`${fromLabel} – ${toLabel}`}
        placeholder={[fromLabel, toLabel]}
        value={[from ? dayjs(from) : null, to ? dayjs(to) : null]}
        onChange={(dates) => setFilters(toDateRange(dates?.[0]?.toDate(), dates?.[1]?.toDate()))}
      />
    </>
  );

  return (
    <ListPage>
      <PageHeader title={title} description={description} />
      <MailStatusBanner status={status} failed={statusError !== undefined} sending={sending} onSendTest={sendTest} />
      <ListToolbar list={list} searchPlaceholder={searchPlaceholder} filters={toolbarFilters} />
      <DataTable<EmailHistoryItem, HistorySortKey>
        rowKey="id"
        ariaLabel={tableLabel}
        loading={!ready && error === undefined}
        columns={columns}
        dataSource={items}
        empty={empty}
        list={list}
        total={count}
      />
      <EmailDrawer open={drawerOpen} emailId={openId} onClose={() => setDrawerOpen(false)} />
    </ListPage>
  );
};
