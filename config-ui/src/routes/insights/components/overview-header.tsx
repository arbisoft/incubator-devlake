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

import { ReloadOutlined } from '@ant-design/icons';
import { DatePicker, Tooltip } from 'antd';
import dayjs from 'dayjs';
import type { ReactNode } from 'react';

import type { HealthResponse } from '@/api/insights';
import { DATE_TIME_FORMAT, IconButton, PageHeader, formatDateTime, formatRelativeTime } from '@/ui';

import { AS_OF_FORMAT, COPY, SECOND_MS } from '../constants';
import type { TrustState } from '../types';

import { AsOfSlot, BadgeGroup, ControlLabel, Controls, DescriptionRow, ProjectSelect, Stamp } from './header-styled';
import { TrustPill } from './trust-pill';

type OverviewHeaderProps = {
  projects: string[];
  project: string;
  onProjectChange: (project: string) => void;
  asOf: string | undefined;
  onAsOfChange: (asOf: string | undefined) => void;
  stamp: Pick<HealthResponse, 'computedAt' | 'tookMs'> | undefined;
  onReload: () => void;
  trust: TrustState;
  onOpenTrust: () => void;
  verdict?: ReactNode;
};

// Picking today means "now", so it clears the date instead of pinning it.
const TODAY_PRESETS = [{ label: COPY.asOfToday, value: () => dayjs() }];

export const OverviewHeader = ({
  projects,
  project,
  onProjectChange,
  asOf,
  onAsOfChange,
  stamp,
  onReload,
  trust,
  onOpenTrust,
  verdict,
}: OverviewHeaderProps) => {
  const options = projects.map((name) => ({ label: name, value: name }));

  return (
    <PageHeader
      title={COPY.title}
      description={
        <DescriptionRow>
          <span>{COPY.description}</span>
          <BadgeGroup>
            {verdict}
            <TrustPill state={trust} onOpen={onOpenTrust} />
          </BadgeGroup>
        </DescriptionRow>
      }
      switcher={
        <ProjectSelect
          showSearch
          aria-label={COPY.projectLabel}
          placeholder={COPY.projectPlaceholder}
          options={options}
          value={project}
          optionFilterProp="label"
          onChange={onProjectChange}
          popupMatchSelectWidth={false}
        />
      }
      actions={
        <Controls>
          <ControlLabel>
            {COPY.asOfLabel}
            <AsOfSlot>
              <DatePicker
                aria-label={COPY.asOfLabel}
                placeholder={COPY.asOfToday}
                presets={TODAY_PRESETS}
                value={asOf ? dayjs(asOf) : null}
                disabledDate={(date) => date.isAfter(dayjs(), 'day')}
                onChange={(date) =>
                  onAsOfChange(date && !date.isSame(dayjs(), 'day') ? date.format(AS_OF_FORMAT) : undefined)
                }
              />
            </AsOfSlot>
          </ControlLabel>
          {stamp && (
            <Tooltip
              title={`${formatDateTime(stamp.computedAt, DATE_TIME_FORMAT)} · ${COPY.tookSeconds(Math.round(stamp.tookMs / SECOND_MS))}`}
            >
              <Stamp>{COPY.computed(formatRelativeTime(stamp.computedAt))}</Stamp>
            </Tooltip>
          )}
          <IconButton icon={<ReloadOutlined />} label={COPY.reload} onClick={onReload} />
        </Controls>
      }
    />
  );
};
