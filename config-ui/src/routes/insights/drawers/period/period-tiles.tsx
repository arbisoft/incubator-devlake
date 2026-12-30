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
import type { ChartAvailability } from '../../types';
import { formatPercentChange, type PeriodPoint } from '../../utils/dora-series';
import { formatCount, formatFixed, formatTokens, formatValue } from '../../utils/format';
import { TileRow } from '../styled';

const T = COPY.dora.period.tiles;
const DECIMALS = 1;

const defects = (rate: number | null, count: number) =>
  rate === null ? COPY.emptyValue : T.escapedValue(formatFixed(rate, DECIMALS), formatCount(count));

export const PeriodTiles = ({ point, available }: { point: PeriodPoint; available: ChartAvailability }) => {
  const { tokens, tokensPerPr, prsMerged, deploys, costUsd, costPerPr, costChangePct } = point;
  const { defectsProd, defectsProdPer100, defectsStaging, defectsStagingPer100 } = point;
  const perPr = available.dora && available.tokens;
  const count = (value: number) => (available.dora ? formatCount(value) : COPY.emptyValue);
  const escaped = (rate: number | null, total: number) => (available.dora ? defects(rate, total) : COPY.emptyValue);
  const usd = (value: number | null) => (value === null ? COPY.emptyValue : formatValue(value, 'USD'));
  const change = available.tokens ? formatPercentChange(costChangePct) : '';
  return (
    <TileRow>
      <MetricTile
        label={T.tokens}
        value={available.tokens ? formatTokens(tokens) : COPY.emptyValue}
        detail={T.perPr(perPr && tokensPerPr !== null ? formatTokens(tokensPerPr) : COPY.emptyValue)}
        bordered
      />
      <MetricTile label={T.prs} value={count(prsMerged)} detail={T.deployments(count(deploys))} bordered />
      <MetricTile
        label={T.escaped}
        value={escaped(defectsProdPer100, defectsProd)}
        detail={T.staging(escaped(defectsStagingPer100, defectsStaging))}
        valueTone={available.dora && defectsProd > 0 ? 'danger' : undefined}
        bordered
      />
      <MetricTile
        label={T.cost}
        value={usd(available.tokens ? costUsd : null)}
        detail={T.costPerPr(usd(perPr ? costPerPr : null), change ? COPY.dora.card.costChange(change) : '')}
        bordered
      />
    </TileRow>
  );
};
