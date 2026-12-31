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

import type { HealthAxis, HealthMetric } from '@/api/insights';
import { MetricTile } from '@/ui';

import { COPY, METRIC_KEY, PERCENT } from '../../constants';
import { formatSigned, formatValue } from '../../utils/format';
import { TileRow } from '../styled';

const AI_COPY = COPY.drawer.metrics.ai;
const RATIO_UNIT = 'ratio';

// Change against the previous window in percent points; a ratio is scaled to percent first.
const changeText = ({ current, previous, unit }: HealthMetric): string => {
  if (current.value === null || previous.value === null) return COPY.emptyValue;
  const ratio = unit === RATIO_UNIT;
  const delta = ratio ? (current.value - previous.value) * PERCENT : current.value - previous.value;
  return AI_COPY.change(formatSigned(Math.round(delta), 0), AI_COPY.pp);
};

const Tile = ({ label, metric }: { label: string; metric: HealthMetric | undefined }) =>
  metric && (
    <MetricTile
      label={label}
      value={formatValue(metric.current.value, metric.unit)}
      detail={changeText(metric)}
      bordered
    />
  );

export const AiTiles = ({ axis }: { axis: HealthAxis }) => {
  const find = (key: string) => axis.metrics.find((metric) => metric.key === key);
  return (
    <TileRow>
      <Tile label={AI_COPY.share} metric={find(METRIC_KEY.AI_PR_SHARE)} />
      <Tile label={AI_COPY.adoption} metric={find(METRIC_KEY.AI_ADOPTION)} />
    </TileRow>
  );
};
