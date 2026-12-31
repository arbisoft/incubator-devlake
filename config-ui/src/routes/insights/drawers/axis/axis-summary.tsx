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

import { Alert, Button } from 'antd';

import type { HealthAxis } from '@/api/insights';
import { VerdictBanner } from '@/ui';

import { COPY } from '../../constants';
import { AxisWeightEdit } from '../../scoring/axis-weight-edit';
import { coverageCounts } from '../../utils/coverage';
import { formatCoverage, formatScore, formatSigned } from '../../utils/format';
import { summaryTone } from '../../utils/tones';

const SUMMARY_COPY = COPY.drawer.summary;

const summaryText = (axis: HealthAxis): string => {
  const { applicable, scored, gated } = coverageCounts(axis.metrics);
  const parts = [
    ...(axis.score === null && axis.suppressedReason ? [axis.suppressedReason] : []),
    SUMMARY_COPY.coverage(formatCoverage(axis.coverage), scored, applicable),
    SUMMARY_COPY.comparable(formatSigned(axis.change), axis.comparableMetrics.length),
    ...(gated > 0 ? [SUMMARY_COPY.gated(gated)] : []),
  ];
  return parts.join(' · ');
};

type AxisSummaryProps = { axis: HealthAxis; onRetry: () => void };

export const AxisSummary = ({ axis, onRetry }: AxisSummaryProps) => (
  <>
    <VerdictBanner
      tone={summaryTone(axis.score)}
      tag={axis.score === null ? SUMMARY_COPY.suppressed : SUMMARY_COPY.score(formatScore(axis.score))}
    >
      {summaryText(axis)}
    </VerdictBanner>
    <AxisWeightEdit axis={axis.key} label={axis.label} />
    {axis.incomplete && (
      <Alert
        showIcon
        type="warning"
        title={COPY.drawer.incomplete}
        action={
          <Button size="small" onClick={onRetry}>
            {COPY.drawer.retryAxis}
          </Button>
        }
      />
    )}
  </>
);
