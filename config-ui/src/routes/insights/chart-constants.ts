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

export const RADAR = {
  radius: '64%',
  radiusCompact: '60%',
  center: ['50%', '52%'],
  loopAngle: 8,
  ringMax: 100,
  ringSplits: 4,
  angleSplitAlpha: 0.5,
  radiusSplitAlpha: 0.45,
  fillAlpha: 0.14,
  targetWidth: 1.2,
  targetDash: [2, 4],
  previousWidth: 1.6,
  previousDash: 'dashed',
  currentWidth: 2.6,
  symbolSize: 9,
  symbolBorder: 2,
  suppressedSize: 11,
  labelSize: 12.5,
  changeSize: 11,
  labelWeight: 600,
  labelMargin: 22,
} as const;

export const RADAR_SERIES = {
  TARGET: 'target',
  PREVIOUS: 'previous',
  CURRENT: 'current',
  SUPPRESSED: 'suppressed',
} as const;
export const RADAR_RICH = { NAME: 'name', SCORE: 'score', CHANGE: 'change', MUTED: 'muted', WARN: 'warn' } as const;

export const TREND = {
  grid: { left: 40, right: 48, top: 14, bottom: 28 },
  lineWidth: 2.5,
  symbolSize: 6,
  axisMax: 100,
  bandErrorTo: 55,
  bandWarningTo: 80,
  bandAlphaLight: 0.06,
  bandAlphaDark: 0.1,
  targetWidth: 1.2,
  markLabelSize: 11,
  label: { current: 'Current', prefix: 'W-' },
  dateFormat: 'D MMM YYYY',
} as const;

export const SEVERITY_CHIP_SIZE = 26;
