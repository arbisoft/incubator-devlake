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

import { SEVERITY_CHIP_SIZE } from '../chart-constants';

// Column widths include the table's 16 px horizontal cell padding on both sides.
const CELL_PADDING_X = 16;

export const QUEUE_COLUMN_WIDTH = {
  severity: SEVERITY_CHIP_SIZE + 2 * CELL_PADDING_X,
  type: 140,
  age: 88,
  owner: 128,
} as const;

export const METRIC_COLUMN_WIDTH = { value: 112, n: 96, score: 96, delta: 112 } as const;

export const FORMULA_COLUMN_WIDTH = { metric: 200, window: 96 } as const;

export const PERIOD_PR_COLUMN_WIDTH = {
  pr: 100,
  leadTime: 112,
  outcome: 220,
} as const;
