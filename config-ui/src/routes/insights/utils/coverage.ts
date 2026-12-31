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

import { GATE_TYPE, type HealthMetric } from '@/api/insights';

export type CoverageCounts = { applicable: number; scored: number; gated: number };

export const coverageCounts = (metrics: HealthMetric[]): CoverageCounts => {
  const applicable = metrics.filter(({ current }) => current.gate?.type !== GATE_TYPE.NA);
  return {
    applicable: applicable.length,
    scored: applicable.filter(({ current }) => current.score !== null).length,
    gated: metrics.filter(({ current }) => current.gate !== null).length,
  };
};
