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

import { METRIC_STATE, type HealthMetric, type HealthMetricSetting } from '@/api/insights';
import { CODE_LANGUAGE, CodeBlock } from '@/ui';

import { COPY } from '../../constants';
import { MetricEdit } from '../../scoring/metric-edit';
import { formatValue } from '../../utils/format';
import { isDescriptive, windowLabel } from '../../utils/metrics';
import { Detail } from '../styled';

type MetricDetailProps = { metric: HealthMetric; setting: HealthMetricSetting | undefined };

const DETAIL_COPY = COPY.drawer.metrics.detail;
const ANCHOR_SEPARATOR = ' / ';

const anchorsLine = (metric: HealthMetric, setting: HealthMetricSetting | undefined): string | undefined => {
  const window = windowLabel(metric);
  if (isDescriptive(metric)) return DETAIL_COPY.anchorsDescriptive(window, metric.minN);
  if (!setting) return undefined;
  const direction = metric.direction < 0 ? DETAIL_COPY.lower : DETAIL_COPY.higher;
  const anchors = setting.anchors.join(ANCHOR_SEPARATOR);
  return DETAIL_COPY.anchors(anchors, direction, window, metric.minN);
};

export const MetricDetail = ({ metric, setting }: MetricDetailProps) => {
  const { current, previous } = metric;
  const { extras } = current;
  const anchors = anchorsLine(metric, setting);
  const isLeadTime = extras !== null && 'p85_h' in extras;
  return (
    <Detail>
      <span>{DETAIL_COPY.formula(metric.formula)}</span>
      {anchors && <span>{anchors}</span>}
      <span>
        {DETAIL_COPY.previous(formatValue(previous.value, metric.unit))}
        {previous.gate ? ` · ${previous.gate.reason}` : ''}
      </span>
      {isLeadTime && (
        <span>
          {DETAIL_COPY.leadTime(
            formatValue(extras.p85_h, metric.unit),
            formatValue(extras.to_merge_p50_h, metric.unit),
          )}
        </span>
      )}
      {current.state === METRIC_STATE.TIMED_OUT && <span>{DETAIL_COPY.timedOut}</span>}
      {current.state === METRIC_STATE.ERROR && <span>{DETAIL_COPY.error}</span>}
      {current.state === METRIC_STATE.ERROR && current.error && (
        <CodeBlock value={current.error} language={CODE_LANGUAGE.SHELL} copyLabel={DETAIL_COPY.copyError} />
      )}
      <MetricEdit setting={setting} />
    </Detail>
  );
};
