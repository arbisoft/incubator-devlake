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

import { Button, Skeleton, Space } from 'antd';
import { useNavigate } from 'react-router-dom';

import API from '@/api';
import { PATHS } from '@/config';
import { useRefreshData } from '@/hooks';
import { COMMON_COPY, EMPTY_ILLUSTRATION, EMPTY_STATE_SIZE, EmptyState, PageHeader, useRefreshVersion } from '@/ui';

import { COPY } from './constants';
import { useProjectChoice } from './hooks/use-project-choice';
import { ProjectOverview } from './project-overview';
import { Page } from './styled';

export const OverviewPage = () => {
  const navigate = useNavigate();
  const { version, refresh } = useRefreshVersion();
  const { data, error } = useRefreshData((signal) => API.insights.listProjects(signal), [version]);
  const names = (data ?? []).map(({ name }) => name);
  const { project, setProject } = useProjectChoice(names);
  const openProjects = () => navigate(PATHS.PROJECTS());

  if (project !== undefined) {
    return <ProjectOverview projects={names} project={project} onProjectChange={setProject} />;
  }
  return (
    <Page>
      <PageHeader title={COPY.title} description={COPY.description} />
      {error !== undefined && (
        <EmptyState
          illustration={EMPTY_ILLUSTRATION.ERROR}
          size={EMPTY_STATE_SIZE.PAGE}
          title={COPY.projectsFailed.title}
          action={
            <Space>
              <Button onClick={refresh}>{COMMON_COPY.retry}</Button>
              <Button onClick={openProjects}>{COPY.noProjects.action}</Button>
            </Space>
          }
        />
      )}
      {error === undefined && data === undefined && <Skeleton active />}
      {data !== undefined && (
        <EmptyState
          illustration={EMPTY_ILLUSTRATION.EMPTY}
          size={EMPTY_STATE_SIZE.PAGE}
          title={COPY.noProjects.title}
          description={COPY.noProjects.description}
          action={
            <Button type="primary" onClick={openProjects}>
              {COPY.noProjects.action}
            </Button>
          }
        />
      )}
    </Page>
  );
};
