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

import { useCallback } from 'react';
import { useSearchParams } from 'react-router-dom';

import { PARAM } from '../constants';
import {
  CADENCE,
  DEFAULT_CADENCE,
  DEFAULT_DEFECT_MODE,
  DEFAULT_DORA_METRIC,
  DEFAULT_TOKEN_MODE,
  DEFECT_MODE,
  DORA_METRIC,
  TOKEN_MODE,
} from '../dora-constants';
import type { Cadence, DefectMode, DoraMetric, TokenMode } from '../types';

const pick = <T extends string>(allowed: Record<string, T>, value: string | null, fallback: T): T =>
  Object.values(allowed).find((option) => option === value) ?? fallback;

// The four toolbar controls live in the URL; the default of each is left out of it.
export const useDoraControls = () => {
  const [params, setParams] = useSearchParams();
  const metric = pick<DoraMetric>(DORA_METRIC, params.get(PARAM.DORA_METRIC), DEFAULT_DORA_METRIC);
  const tokenMode = pick<TokenMode>(TOKEN_MODE, params.get(PARAM.TOKENS), DEFAULT_TOKEN_MODE);
  const cadence = pick<Cadence>(CADENCE, params.get(PARAM.CADENCE), DEFAULT_CADENCE);
  const defects = pick<DefectMode>(DEFECT_MODE, params.get(PARAM.DEFECTS), DEFAULT_DEFECT_MODE);

  const set = useCallback(
    (name: string, value: string, fallback: string) =>
      setParams(
        (current) => {
          const next = new URLSearchParams(current);
          if (value === fallback) next.delete(name);
          else next.set(name, value);
          return next;
        },
        { replace: true },
      ),
    [setParams],
  );

  return {
    metric,
    tokenMode,
    cadence,
    defects,
    setMetric: (value: DoraMetric) => set(PARAM.DORA_METRIC, value, DEFAULT_DORA_METRIC),
    setTokenMode: (value: TokenMode) => set(PARAM.TOKENS, value, DEFAULT_TOKEN_MODE),
    setCadence: (value: Cadence) => set(PARAM.CADENCE, value, DEFAULT_CADENCE),
    setDefects: (value: DefectMode) => set(PARAM.DEFECTS, value, DEFAULT_DEFECT_MODE),
  };
};

export type DoraControls = ReturnType<typeof useDoraControls>;
