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

import {
  AXIS,
  type HealthAxisSetting,
  type HealthGateThreshold,
  type HealthMetricSetting,
  type HealthSettingsResponse,
} from '@/api/insights';

export const metricSetting = (overrides: Partial<HealthMetricSetting> = {}): HealthMetricSetting => ({
  key: 'lead_time_h_p50',
  axis: AXIS.THROUGHPUT,
  label: 'Change lead time (p50)',
  direction: -1,
  weight: 1,
  enabled: true,
  anchors: [24, 168, 720, 4320],
  minN: 10,
  defaults: { weight: 1, enabled: true, anchors: [24, 168, 720, 4320], minN: 10 },
  overridden: { weight: false, enabled: false, anchors: false, minN: false },
  ...overrides,
});

export const axisSetting = (overrides: Partial<HealthAxisSetting> = {}): HealthAxisSetting => ({
  key: AXIS.THROUGHPUT,
  weight: 1,
  defaultWeight: 1,
  overridden: false,
  ...overrides,
});

export const gateThreshold = (overrides: Partial<HealthGateThreshold> = {}): HealthGateThreshold => ({
  key: 'team_size',
  value: 3,
  default: 3,
  min: 1,
  max: 50,
  overridden: false,
  ...overrides,
});

export const settingsResponse = (overrides: Partial<HealthSettingsResponse> = {}): HealthSettingsResponse => ({
  axes: [axisSetting()],
  metrics: [metricSetting()],
  gateThresholds: [gateThreshold()],
  ...overrides,
});
