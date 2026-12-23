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

import type { DataTrustAttribution, DataTrustLiveness, DataTrustProtection } from '@/api/insights';
import { MetricTile, VerdictBanner } from '@/ui';

import { LIVENESS_COPY } from '../../constants';
import { TRUST_COPY } from '../../trust-copy';
import { formatCount, formatFixed, formatShare } from '../../utils/format';
import { livenessTone } from '../../utils/trust';
import { TileRow, VolumeRow } from '../styled';

import { Part } from './part-notice';

const A = TRUST_COPY.attribution;
const P = TRUST_COPY.protection;
const MEAN_DECIMALS = 1;

export const LivenessPart = ({ liveness }: { liveness: DataTrustLiveness }) => {
  const { state, volumes } = liveness;
  const V = TRUST_COPY.volumes;
  return (
    <Part state={liveness.partState} error={liveness.error}>
      <VerdictBanner tone={livenessTone(state)} tag={LIVENESS_COPY[state].tag}>
        {LIVENESS_COPY[state].text}
      </VerdictBanner>
      <VolumeRow role="group" aria-label={TRUST_COPY.volumesLabel}>
        <MetricTile label={V.commits} value={formatCount(volumes.commits)} bordered />
        <MetricTile label={V.prs} value={formatCount(volumes.prs)} bordered />
        <MetricTile label={V.ci} value={formatCount(volumes.ci)} bordered />
        <MetricTile label={V.deploys} value={formatCount(volumes.deploys)} bordered />
        <MetricTile label={V.issues} value={formatCount(volumes.issues)} bordered />
        <MetricTile label={V.prompts} value={formatCount(volumes.prompts)} bordered />
      </VolumeRow>
    </Part>
  );
};

export const AttributionPart = ({ attribution }: { attribution: DataTrustAttribution }) => {
  const { row } = attribution;
  const connection = row.attributed > 0 ? row.byConnection / row.attributed : null;
  return (
    <Part state={attribution.partState} error={attribution.error}>
      <TileRow>
        <MetricTile
          label={A.byRepo}
          value={formatShare(attribution.repoShare)}
          detail={A.byRepoDetail(formatCount(row.byRepo), formatCount(row.attributed))}
          bordered
        />
        <MetricTile label={A.byConnection} value={formatShare(connection)} detail={A.byConnectionDetail} bordered />
        <MetricTile
          label={A.org}
          value={formatShare(attribution.orgShare)}
          detail={A.orgDetail(formatCount(row.orgAttributed), formatCount(row.orgPrompts))}
          bordered
        />
      </TileRow>
    </Part>
  );
};

export const ProtectionPart = ({ protection }: { protection: DataTrustProtection }) => {
  const { row } = protection;
  return (
    <Part state={protection.partState} error={protection.error}>
      <TileRow>
        <MetricTile label={P.directPushes} value={formatCount(row.directPushes)} bordered />
        <MetricTile
          label={P.withoutApproval}
          value={formatCount(row.mergedWithoutApproval)}
          detail={P.withoutApprovalDetail(formatShare(protection.shareWithoutApproval), formatCount(row.mergedPrs))}
          bordered
        />
        <MetricTile label={P.approvers} value={formatFixed(row.meanApprovers, MEAN_DECIMALS)} bordered />
      </TileRow>
    </Part>
  );
};
