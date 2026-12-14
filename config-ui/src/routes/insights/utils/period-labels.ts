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

import { COPY } from '../constants';
import { BUCKET } from '../dora-constants';

import { formatMonthLong, formatShortDay, type Period } from './periods';

// 'Week of 16 Nov 2026' or 'November 2026'
export const periodTitle = (period: Period): string =>
  period.bucket === BUCKET.MONTH
    ? formatMonthLong(period.startMs)
    : COPY.dora.period.week(formatShortDay(period.startMs));

// 'Open week of 16 Nov 2026' or 'Open November 2026'
export const periodOpenLabel = (period: Period): string =>
  period.bucket === BUCKET.MONTH
    ? COPY.dora.card.openMonth(formatMonthLong(period.startMs))
    : COPY.dora.card.openWeek(formatShortDay(period.startMs));
