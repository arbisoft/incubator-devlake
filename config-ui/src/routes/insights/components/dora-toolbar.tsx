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

import { Segmented, Select } from 'antd';

import { COPY } from '../constants';
import { CADENCE, DEFECT_MODE, DORA_METRIC, TOKEN_MODE } from '../dora-constants';
import type { DoraControls } from '../hooks/use-dora-controls';
import type { Cadence, DefectMode, DoraMetric, TokenMode } from '../types';

import { SelectSlot, Strip } from './dora-styled';

const CARD_COPY = COPY.dora.card;

const options = <T extends string>(values: Record<string, T>, labels: Record<T, string>) =>
  Object.values(values).map((value) => ({ value, label: labels[value] }));

const shortLabel = <T extends string>(labels: Record<T, string>) => {
  const render = ({ value }: { value: unknown }) => labels[value as T];
  return render;
};

const METRIC_OPTIONS = options(DORA_METRIC, CARD_COPY.metrics);
const TOKEN_OPTIONS = options(TOKEN_MODE, CARD_COPY.tokens);
const CADENCE_OPTIONS = options(CADENCE, CARD_COPY.cadences);
const DEFECT_OPTIONS = options(DEFECT_MODE, CARD_COPY.defects);
const renderMetric = shortLabel(CARD_COPY.shortMetrics);
const renderDefect = shortLabel(CARD_COPY.shortDefects);

export const DoraToolbar = ({
  controls: { metric, setMetric, tokenMode, setTokenMode, cadence, setCadence, defects, setDefects },
}: {
  controls: DoraControls;
}) => (
  <Strip role="group" aria-label={CARD_COPY.title}>
    <SelectSlot>
      <Select<DoraMetric>
        size="small"
        popupMatchSelectWidth={false}
        aria-label={CARD_COPY.metricLabel}
        options={METRIC_OPTIONS}
        labelRender={renderMetric}
        value={metric}
        onChange={setMetric}
      />
    </SelectSlot>
    <Segmented<TokenMode>
      size="small"
      aria-label={CARD_COPY.tokenLabel}
      options={TOKEN_OPTIONS}
      value={tokenMode}
      onChange={setTokenMode}
    />
    <Segmented<Cadence>
      size="small"
      aria-label={CARD_COPY.cadenceLabel}
      options={CADENCE_OPTIONS}
      value={cadence}
      onChange={setCadence}
    />
    <SelectSlot>
      <Select<DefectMode>
        size="small"
        popupMatchSelectWidth={false}
        aria-label={CARD_COPY.defectLabel}
        options={DEFECT_OPTIONS}
        labelRender={renderDefect}
        value={defects}
        onChange={setDefects}
      />
    </SelectSlot>
  </Strip>
);
