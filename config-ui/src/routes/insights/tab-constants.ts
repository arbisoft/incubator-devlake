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

import { PATHS } from '@/config';
import type { RouteTab } from '@/ui/types';

export const OVERVIEW_TAB = { HEALTH: 'health', DELIVERY: 'delivery' } as const;

const TAB_COPY = {
  health: 'Health',
  delivery: 'Delivery & AI',
} as const;

export const OVERVIEW_TABS: RouteTab[] = [
  { key: OVERVIEW_TAB.HEALTH, label: TAB_COPY.health, path: PATHS.OVERVIEW() },
  { key: OVERVIEW_TAB.DELIVERY, label: TAB_COPY.delivery, path: PATHS.OVERVIEW_DELIVERY() },
];
