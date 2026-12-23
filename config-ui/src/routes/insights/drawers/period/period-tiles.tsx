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

import { MetricTile } from '@/ui';

import { COPY } from '../../constants';
import { formatPercentChange, type PeriodPoint } from '../../utils/dora-series';
import { formatCount, formatFixed, formatTokens, formatValue } from '../../utils/format';
import { TileRow } from '../styled';

const T = COPY.dora.period.tiles;
const DECIMALS = 1;

const defects = (rate: number | null, count: number) =>
  rate === null ? COPY.emptyValue : T.escapedValue(formatFixed(rate, DECIMALS), formatCount(count));

export const PeriodTiles = ({ point }: { point: PeriodPoint }) => {
  const usd = (value: number | null) => (value === null ? COPY.emptyValue : formatValue(value, 'USD'));
  const change = formatPercentChange(point.costChangePct);
  return (
    <TileRow>
      <MetricTile
        label={T.tokens}
        value={formatTokens(point.tokens)}
        detail={T.perPr(point.tokensPerPr === null ? COPY.emptyValue : formatTokens(point.tokensPerPr))}
        bordered
      />
      <MetricTile
        label={T.prs}
        value={formatCount(point.prsMerged)}
        detail={T.deployments(formatCount(point.deploys))}
        bordered
      />
      <MetricTile
        label={T.escaped}
        value={defects(point.defectsProdPer100, point.defectsProd)}
        detail={T.staging(defects(point.defectsStagingPer100, point.defectsStaging))}
        valueTone={point.defectsProd > 0 ? 'danger' : undefined}
        bordered
      />
      <MetricTile
        label={T.cost}
        value={usd(point.costUsd)}
        detail={T.costPerPr(usd(point.costPerPr), change ? COPY.dora.card.costChange(change) : '')}
        bordered
      />
    </TileRow>
  );
};
