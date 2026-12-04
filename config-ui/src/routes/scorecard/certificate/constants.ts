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

import { CERTIFICATE_COLORS } from '@/theme/palette';

export const FONT_FAMILY = 'Open Sans';

export const FONT_STYLE = { NORMAL: 'normal', ITALIC: 'italic' } as const;

export const FONT_WEIGHT = { REGULAR: 400, BOLD: 700 } as const;

export const TEXT_ALIGN = { LEFT: 'left', RIGHT: 'right' } as const;

export const TEXT_BASELINE = 'alphabetic';

export const CERTIFICATE_SIZE = { width: 2400, height: 1800 } as const;

export const IMAGE_TYPE = 'image/png';

export const FILE_EXTENSION = '.png';

// Characters a file name can't hold on common systems. Control characters are dropped separately.
export const UNSAFE_FILE_CHARS = /[\\/:*?"<>|]+/g;

export const FIRST_PRINTABLE_CODE = 32;

export const FALLBACK_FILE_STEM = 'team';

export const ELLIPSIS = '\u2026';

export const URL_SCHEME = /^https?:\/\//i;

// Positions and sizes are in canvas pixels, taken from the reference image scaled to CERTIFICATE_SIZE.
export const LAYOUT = {
  borderWidth: 16,
  marginLeft: 108,
  marginRight: 94,
  productName: { baseline: 290, size: 170, minSize: 60 },
  projectName: { baseline: 720, size: 210, minSize: 80 },
  hasAchieved: { baseline: 1000, size: 140 },
  level: { baseline: 1470, size: 540 },
  levelNumber: { size: 1500, minSize: 300 },
  publicUrl: { baseline: 1675, size: 90, minSize: 40 },
  // Space kept between "Level" and the number, and between the project name and the number.
  levelGap: 150,
  nameGap: 90,
} as const;

export const COLORS = CERTIFICATE_COLORS;

export const CERTIFICATE_COPY = { hasAchieved: 'has achieved', level: 'Level' } as const;
