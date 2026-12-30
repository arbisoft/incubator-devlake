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

import type { TokensByModelRow } from '@/api/insights';

import { FAMILY_ORDER, MODEL_FAMILY } from '../dora-constants';
import type { ModelFamily } from '../types';

// Family by substring of the lower-cased model name; 'mixed' is its own family, the rest is Other.
export const familyOf = (model: string): ModelFamily => {
  const name = model.toLowerCase();
  if (name.includes(MODEL_FAMILY.FABLE)) return MODEL_FAMILY.FABLE;
  if (name.includes(MODEL_FAMILY.OPUS)) return MODEL_FAMILY.OPUS;
  if (name.includes(MODEL_FAMILY.SONNET)) return MODEL_FAMILY.SONNET;
  if (name.includes(MODEL_FAMILY.HAIKU)) return MODEL_FAMILY.HAIKU;
  return name === MODEL_FAMILY.MIXED ? MODEL_FAMILY.MIXED : MODEL_FAMILY.OTHER;
};

// All four token kinds count toward a row's tokens.
export const tokensOf = (row: TokensByModelRow): number =>
  row.inputTokens + row.outputTokens + row.cacheReadTokens + row.cacheCreationTokens;

export const emptyByFamily = (): Record<ModelFamily, number> =>
  Object.fromEntries(FAMILY_ORDER.map((family) => [family, 0])) as Record<ModelFamily, number>;

// Families with tokens in the whole range, in stack order; the rest stay out of the stack and the legend.
export const activeFamilies = (rows: { byFamily: Record<ModelFamily, number> }[]): ModelFamily[] =>
  FAMILY_ORDER.filter((family) => rows.some((row) => row.byFamily[family] > 0));
