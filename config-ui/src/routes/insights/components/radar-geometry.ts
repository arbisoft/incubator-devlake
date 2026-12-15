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

import type { AppTheme } from '@/theme/tokens';

import { RADAR } from '../chart-constants';
import { COPY } from '../constants';

type Size = { width: number; height: number };

const PERCENT_DIVISOR = 100;
const share = (value: string) => parseFloat(value) / PERCENT_DIVISOR;
const HALF = 2;

// Polar radius in pixels, shrunk so the two-line axis labels above and below the rings stay inside the canvas.
export const polarRadius = ({ width, height }: Size, compact: boolean): number => {
  const preferred = (share(compact ? RADAR.radiusCompact : RADAR.radius) * Math.min(width, height)) / HALF;
  const cy = share(RADAR.center[1]);
  const reserve = RADAR.labelMargin + RADAR.labelLines * RADAR.labelLineHeight;
  return Math.max(0, Math.min(preferred, cy * height - reserve, (1 - cy) * height - reserve));
};

// Dormant note drawn at the polar centre, wrapped to fit inside the rings.
export const dormantNote = (size: Size, compact: boolean, colors: AppTheme['colors'], fontFamily: string) => ({
  type: 'text',
  silent: true,
  x: share(RADAR.center[0]) * size.width,
  y: share(RADAR.center[1]) * size.height,
  style: {
    text: COPY.radar.dormant,
    width: polarRadius(size, compact) * RADAR.captionWidthFactor,
    overflow: 'break',
    align: 'center',
    verticalAlign: 'middle',
    fill: colors.textSecondary,
    fontFamily,
  },
});
