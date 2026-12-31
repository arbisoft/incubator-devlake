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
import { QUERY_ID, type DoraSeriesRow, type TokensByModelRow } from '@/api/insights';
import { useRefreshData } from '@/hooks';

import type { Cadence } from '../types';
import { buildPoints, type PeriodPoint } from '../utils/dora-series';
import { activeFamilies } from '../utils/models';
import { buildPeriods, rangeFor, type Period } from '../utils/periods';

type Scope = {
  project: string;
  end: string;
  asOf?: string;
  cadence: Cadence;
  settled: boolean;
  enabled: boolean;
  reload: number;
};

// The two chart queries start once the tab is open and the radar has settled; each retries on its own.
export const useLandingCharts = ({ project, end, asOf, cadence, settled: radarSettled, enabled, reload }: Scope) => {
  const [retries, setRetries] = useState({ dora: 0, tokens: 0 });
  const range = useMemo(() => rangeFor(end, cadence, asOf), [end, cadence, asOf]);
  const periods: Period[] = useMemo(() => buildPeriods(end, cadence, asOf), [end, cadence, asOf]);
  const params = { from: range.from, to: range.to, bucket: range.bucket };
  const scopeKey = `${project}|${end}|${cadence}|${reload}`;
  const [latch, setLatch] = useState({ key: scopeKey, settled: radarSettled });
  if (latch.key !== scopeKey || (radarSettled && !latch.settled)) setLatch({ key: scopeKey, settled: radarSettled });
  // Once settled, a retried axis in the same scope doesn't reset the charts.
  const settled = enabled && (radarSettled || (latch.key === scopeKey && latch.settled));

  const dora = useRefreshData(
    (signal) =>
      settled
        ? API.insights.runQuery<DoraSeriesRow>(QUERY_ID.DORA_SERIES, project, params, signal)
        : Promise.resolve(undefined),
    [project, range.from, range.to, range.bucket, settled, reload, retries.dora],
  );
  const tokens = useRefreshData(
    (signal) =>
      settled
        ? API.insights.runQuery<TokensByModelRow>(QUERY_ID.TOKENS_BY_MODEL, project, params, signal)
        : Promise.resolve(undefined),
    [project, range.from, range.to, range.bucket, settled, reload, retries.tokens],
  );

  const doraRows = dora.data?.rows;
  const tokenRows = tokens.data?.rows;
  const points: PeriodPoint[] = useMemo(
    () => buildPoints(periods, doraRows ?? [], tokenRows ?? []),
    [periods, doraRows, tokenRows],
  );
  const families = useMemo(() => activeFamilies(points), [points]);
  const retryDora = useCallback(() => setRetries((current) => ({ ...current, dora: current.dora + 1 })), []);
  const retryTokens = useCallback(() => setRetries((current) => ({ ...current, tokens: current.tokens + 1 })), []);

  return {
    settled,
    bucket: range.bucket,
    periods,
    points,
    families,
    doraError: dora.error,
    tokensError: tokens.error,
    doraLoaded: doraRows !== undefined,
    tokensLoaded: tokenRows !== undefined,
    hasRows: (doraRows?.length ?? 0) + (tokenRows?.length ?? 0) > 0,
    retryDora,
    retryTokens,
  };
};

export type LandingCharts = ReturnType<typeof useLandingCharts>;
