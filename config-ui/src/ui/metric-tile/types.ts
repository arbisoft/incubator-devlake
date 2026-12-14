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

import type { ReactNode } from 'react';

import type { METRIC_TILE_LABEL_VARIANT, METRIC_TILE_TONE, METRIC_TILE_VALUE_VARIANT } from './constants';

export type MetricTileTone = (typeof METRIC_TILE_TONE)[keyof typeof METRIC_TILE_TONE];

export type MetricTileLabelVariant = (typeof METRIC_TILE_LABEL_VARIANT)[keyof typeof METRIC_TILE_LABEL_VARIANT];

export type MetricTileValueVariant = (typeof METRIC_TILE_VALUE_VARIANT)[keyof typeof METRIC_TILE_VALUE_VARIANT];

export type MetricTileProps = {
  label: string;
  value: string | number;
  hint?: string;
  tone?: MetricTileTone;
  bordered?: boolean;
  onClick?: () => void;
  stripeTone?: MetricTileTone;
  detail?: ReactNode;
  adornment?: ReactNode;
  hoverHint?: string;
  labelVariant?: MetricTileLabelVariant;
  valueVariant?: MetricTileValueVariant;
  valueTone?: 'danger';
};
