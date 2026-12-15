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

import { Alert, Button, Select, Skeleton } from 'antd';
import { useMemo, useState } from 'react';

import API from '@/api';
import type { ProjectSettingsResponse } from '@/api/insights';
import { useRefreshData } from '@/hooks';
import { COMMON_COPY, FormField, SectionCard, formatRelativeTime, toUserMessage, useRefreshVersion } from '@/ui';
import { operator } from '@/utils';

import { INSIGHTS_CARD_COPY as COPY } from './insights-settings-card-copy';
import { Problem, Provenance, WideFieldBox } from './insights-settings-card-styled';
import {
  isInsightsDraftDirty,
  normalizeEnvironments,
  timezoneOptions,
  validateInsightsSettings,
} from './insights-settings-card-utils';
import { Fields, Footer } from './styled';

const HTTP_BAD_REQUEST = '400';
const HTTP_FORBIDDEN = '403';
const HTTP_NOT_FOUND = '404';
const SAVE_ERROR_MAP: Record<string, string> = {
  [HTTP_BAD_REQUEST]: COPY.invalid,
  [HTTP_FORBIDDEN]: COPY.forbidden,
  [HTTP_NOT_FOUND]: COPY.forbidden,
};

type FormProps = {
  project: string;
  settings: ProjectSettingsResponse;
  onSaved: (next: ProjectSettingsResponse) => void;
};

const InsightsForm = ({ project, settings, onSaved }: FormProps) => {
  const [timezone, setTimezone] = useState(settings.timezone);
  const [environments, setEnvironments] = useState(settings.productionEnvironments);
  const [operating, setOperating] = useState(false);
  const draft = { timezone, environments };
  const problems = validateInsightsSettings(draft);
  const dirty = isInsightsDraftDirty(draft, settings);
  const zones = useMemo(
    () => timezoneOptions(settings.timezone).map((zone) => ({ value: zone, label: zone })),
    [settings.timezone],
  );

  const handleSave = async () => {
    const [success, next] = await operator(
      () =>
        API.insights.putProjectSettings(project, {
          timezone: timezone.trim(),
          productionEnvironments: normalizeEnvironments(environments),
        }),
      {
        setOperating,
        formatMessage: () => COPY.saved,
        formatReason: (error) => toUserMessage(error, SAVE_ERROR_MAP, COPY.saveFailed),
      },
    );
    if (success) onSaved(next);
  };

  return (
    <Fields>
      <WideFieldBox>
        <FormField label={COPY.timezone.label} description={COPY.timezone.description} required>
          {(control) => (
            <Select
              {...control}
              showSearch
              value={timezone || undefined}
              placeholder={COPY.timezone.placeholder}
              options={zones}
              status={problems.timezone ? 'error' : undefined}
              onChange={setTimezone}
            />
          )}
        </FormField>
        {problems.timezone && <Problem role="alert">{problems.timezone}</Problem>}
      </WideFieldBox>
      <WideFieldBox>
        <FormField label={COPY.environments.label} description={COPY.environments.description} required>
          {(control) => (
            <Select
              {...control}
              mode="tags"
              value={environments}
              placeholder={COPY.environments.placeholder}
              status={problems.environments ? 'error' : undefined}
              onChange={setEnvironments}
            />
          )}
        </FormField>
        {problems.environments && <Problem role="alert">{problems.environments}</Problem>}
      </WideFieldBox>
      <Provenance>
        {settings.isDefault
          ? COPY.usingDefaults
          : COPY.lastChanged(settings.updatedBy, formatRelativeTime(settings.updatedAt))}
      </Provenance>
      <Footer>
        <Button
          type="primary"
          loading={operating}
          disabled={!dirty || Object.keys(problems).length > 0}
          onClick={handleSave}
        >
          {COPY.save}
        </Button>
        <Button
          disabled={!dirty || operating}
          onClick={() => {
            setTimezone(settings.timezone);
            setEnvironments(settings.productionEnvironments);
          }}
        >
          {COPY.discard}
        </Button>
      </Footer>
    </Fields>
  );
};

export const InsightsSettingsCard = ({ project }: { project: string }) => {
  const { version, refresh } = useRefreshVersion();
  const [saved, setSaved] = useState<{ project: string; settings: ProjectSettingsResponse }>();
  const { data, error } = useRefreshData(
    (signal) => API.insights.getProjectSettings(project, signal),
    [project, version],
  );
  const settings = saved?.project === project ? saved.settings : data;

  const body = () => {
    if (settings === undefined) {
      return error === undefined ? (
        <Skeleton active />
      ) : (
        <Alert
          type="error"
          showIcon
          title={COPY.loadFailed}
          action={<Button onClick={refresh}>{COMMON_COPY.retry}</Button>}
        />
      );
    }
    return (
      <InsightsForm
        key={`${project}:${settings.updatedAt ?? ''}`}
        project={project}
        settings={settings}
        onSaved={(next) => setSaved({ project, settings: next })}
      />
    );
  };

  return <SectionCard title={COPY.title}>{body()}</SectionCard>;
};
