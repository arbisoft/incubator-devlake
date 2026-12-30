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

const ATTRIBUTION_COPY = TRUST_COPY.attribution;
const PROTECTION_COPY = TRUST_COPY.protection;
const MEAN_DECIMALS = 1;
const VOLUMES = ['commits', 'prs', 'ci', 'deploys', 'issues', 'prompts'] as const;

export const LivenessPart = ({ liveness }: { liveness: DataTrustLiveness }) => {
  const { state, volumes } = liveness;
  const VOLUMES_COPY = TRUST_COPY.volumes;
  return (
    <Part state={liveness.partState} error={liveness.error}>
      <VerdictBanner tone={livenessTone(state)} tag={LIVENESS_COPY[state].tag}>
        {LIVENESS_COPY[state].text}
      </VerdictBanner>
      <VolumeRow role="group" aria-label={TRUST_COPY.volumesLabel}>
        {VOLUMES.map((key) => (
          <MetricTile key={key} label={VOLUMES_COPY[key]} value={formatCount(volumes[key])} bordered />
        ))}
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
          label={ATTRIBUTION_COPY.byRepo}
          value={formatShare(attribution.repoShare)}
          detail={ATTRIBUTION_COPY.byRepoDetail(formatCount(row.byRepo), formatCount(row.attributed))}
          bordered
        />
        <MetricTile
          label={ATTRIBUTION_COPY.byConnection}
          value={formatShare(connection)}
          detail={ATTRIBUTION_COPY.byConnectionDetail}
          bordered
        />
        <MetricTile
          label={ATTRIBUTION_COPY.org}
          value={formatShare(attribution.orgShare)}
          detail={ATTRIBUTION_COPY.orgDetail(formatCount(row.orgAttributed), formatCount(row.orgPrompts))}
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
        <MetricTile label={PROTECTION_COPY.directPushes} value={formatCount(row.directPushes)} bordered />
        <MetricTile
          label={PROTECTION_COPY.withoutApproval}
          value={formatCount(row.mergedWithoutApproval)}
          detail={PROTECTION_COPY.withoutApprovalDetail(
            formatShare(protection.shareWithoutApproval),
            formatCount(row.mergedPrs),
          )}
          bordered
        />
        <MetricTile label={PROTECTION_COPY.approvers} value={formatFixed(row.meanApprovers, MEAN_DECIMALS)} bordered />
      </TileRow>
    </Part>
  );
};
