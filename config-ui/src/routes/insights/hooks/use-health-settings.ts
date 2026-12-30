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

import { useCallback, useMemo, useState } from 'react';

import API from '@/api';
import type { HealthMetricSetting, HealthSettingsResponse } from '@/api/insights';
import { useRefreshData } from '@/hooks';

// Weights and anchors are not in the health response; they load once, when the first drawer opens.
export const useHealthSettings = (requested: boolean, pageVersion = 0) => {
  const [version, setVersion] = useState(0);
  const { data: fetched, error } = useRefreshData(
    (signal) => (requested ? API.insights.getHealthSettings(signal) : Promise.resolve(undefined)),
    [requested, version, pageVersion],
  );
  const [last, setLast] = useState<HealthSettingsResponse>();
  if (fetched && fetched !== last) setLast(fetched);
  // Settings are global: a reload keeps showing the last answer, also when it fails, so an open form keeps its edits.
  const data = fetched ?? last;
  const byKey = useMemo(
    () => new Map<string, HealthMetricSetting>((data?.metrics ?? []).map((setting) => [setting.key, setting])),
    [data],
  );
  const reload = useCallback(() => setVersion((current) => current + 1), []);
  return { byKey, data, failed: error !== undefined, reload };
};
