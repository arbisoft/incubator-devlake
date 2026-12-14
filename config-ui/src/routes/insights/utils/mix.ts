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

import { FAMILY_ORDER } from '../dora-constants';
import type { ModelFamily } from '../types';

import { perPr, type PeriodPoint } from './dora-series';

export type MixRow = {
  id: string;
  kind: 'family' | 'model';
  family: ModelFamily;
  name: string;
  tokens: number;
  share: number;
  perPr: number | null;
  expandable: boolean;
};

const shareOf = (tokens: number, total: number) => (total > 0 ? tokens / total : 0);

// Family rows with tokens, in stack order; an expanded family is followed by its raw models.
export const buildMixRows = (
  point: PeriodPoint,
  familyName: (family: ModelFamily) => string,
  expanded: ReadonlySet<ModelFamily>,
): MixRow[] =>
  FAMILY_ORDER.filter((family) => point.byFamily[family] > 0).flatMap((family) => {
    const models = point.models.filter((model) => model.family === family).sort((a, b) => b.tokens - a.tokens);
    const tokens = point.byFamily[family];
    const head: MixRow = {
      id: family,
      kind: 'family',
      family,
      name: familyName(family),
      tokens,
      share: shareOf(tokens, point.tokens),
      perPr: perPr(tokens, point.prsMerged),
      expandable: models.length > 0,
    };
    const children: MixRow[] = expanded.has(family)
      ? models.map((model) => ({
          id: `${family}:${model.model}`,
          kind: 'model',
          family,
          name: model.model,
          tokens: model.tokens,
          share: shareOf(model.tokens, point.tokens),
          perPr: perPr(model.tokens, point.prsMerged),
          expandable: false,
        }))
      : [];
    return [head, ...children];
  });
