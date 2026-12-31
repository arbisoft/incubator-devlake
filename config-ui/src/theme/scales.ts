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

import { theme as antdTheme } from 'antd';

import type { ResolvedTheme } from './tokens';

export type BrandTokens = { onPrimary: string };

export type SidebarTokens = {
  bg: string;
  divider: string;
  text: string;
  icon: string;
  textMuted: string;
  itemHoverBg: string;
  itemActiveBg: string;
  itemActiveText: string;
  logoFilter: string;
};

export type ChartTokens = {
  current: string;
  previous: string;
  target: string;
  muted: string;
  grid: string;
  gridStrong: string;
  dora: string;
  models: { fable: string; opus: string; sonnet: string; haiku: string; mixed: string; other: string; total: string };
  defectProd: string;
  defectStaging: string;
  stages: { coding: string; pickup: string; review: string; deploy: string };
  status: { good: string; warning: string; serious: string; critical: string };
};

type TypographyStyle = {
  fontSize: number;
  lineHeight: number;
  fontWeight: number;
  letterSpacing: number;
  textTransform?: 'uppercase';
};
type TypographyKey =
  | 'hero'
  | 'display'
  | 'h1'
  | 'h2'
  | 'h3'
  | 'body'
  | 'bodyMedium'
  | 'bodyLarge'
  | 'caption'
  | 'captionStrong'
  | 'overline'
  | 'figure';
export type TypographyTokens = {
  fontFamily: string;
  monoFamily: string;
  scale: Record<TypographyKey, TypographyStyle>;
};

export type SpaceTokens = { xxs: number; xs: number; sm: number; md: number; lg: number; xl: number; xxl: number };
export type RadiusTokens = { sm: number; md: number; lg: number; pill: number };
export type ShadowTokens = {
  buttonPrimary: string;
  buttonSecondary: string;
  segmentSelected: string;
  flyout: string;
  popover: string;
};
export type ZIndexTokens = { sidebar: number; flyout: number; drawer: number; modal: number };
export type MotionTokens = { fast: number; base: number; easing: string };

const FONT_FAMILY = '"Figtree", -apple-system, "Segoe UI", sans-serif';
const MONO_FAMILY = 'ui-monospace, "SFMono-Regular", Menlo, Consolas, monospace';

export const WEIGHT = { regular: 400, medium: 500, semibold: 600, bold: 700 } as const;

const OVERLINE_SIZE = 11;
const OVERLINE_TRACKING = OVERLINE_SIZE * 0.06;

export const TYPOGRAPHY: TypographyTokens = {
  fontFamily: FONT_FAMILY,
  monoFamily: MONO_FAMILY,
  scale: {
    hero: { fontSize: 34, lineHeight: 40, fontWeight: WEIGHT.bold, letterSpacing: -0.8 },
    display: { fontSize: 30, lineHeight: 36, fontWeight: WEIGHT.semibold, letterSpacing: -0.6 },
    h1: { fontSize: 24, lineHeight: 32, fontWeight: WEIGHT.bold, letterSpacing: -0.4 },
    h2: { fontSize: 20, lineHeight: 28, fontWeight: WEIGHT.semibold, letterSpacing: -0.2 },
    h3: { fontSize: 16, lineHeight: 24, fontWeight: WEIGHT.semibold, letterSpacing: 0 },
    body: { fontSize: 14, lineHeight: 22, fontWeight: WEIGHT.regular, letterSpacing: 0 },
    bodyMedium: { fontSize: 14, lineHeight: 22, fontWeight: WEIGHT.medium, letterSpacing: 0 },
    bodyLarge: { fontSize: 15, lineHeight: 22, fontWeight: WEIGHT.regular, letterSpacing: 0 },
    caption: { fontSize: 12, lineHeight: 18, fontWeight: WEIGHT.regular, letterSpacing: 0 },
    captionStrong: { fontSize: 12, lineHeight: 18, fontWeight: WEIGHT.semibold, letterSpacing: 0 },
    overline: {
      fontSize: OVERLINE_SIZE,
      lineHeight: 16,
      fontWeight: WEIGHT.semibold,
      letterSpacing: OVERLINE_TRACKING,
      textTransform: 'uppercase',
    },
    figure: { fontSize: 26, lineHeight: 32, fontWeight: WEIGHT.semibold, letterSpacing: 0 },
  },
};

export const SPACE: SpaceTokens = { xxs: 4, xs: 8, sm: 12, md: 16, lg: 24, xl: 32, xxl: 48 };

export const RADIUS: RadiusTokens = { sm: 4, md: 6, lg: 8, pill: 999 };

export const CONTROL_HEIGHT = { sm: 24, md: 32, lg: 40 } as const;

// antd's popup layer is 1000 (modal, drawer); dropdowns 1050; the sidebar sits below them.
export const Z_INDEX: ZIndexTokens = { sidebar: 100, flyout: 900, drawer: 1000, modal: 1000 };

export const MOTION: MotionTokens = { fast: 120, base: 200, easing: 'ease-out' };

export const buildShadow = (mode: ResolvedTheme): ShadowTokens => ({
  buttonPrimary: '0 2px 0 rgba(0, 0, 0, 0.043)',
  buttonSecondary: '0 2px 0 rgba(0, 0, 0, 0.016)',
  segmentSelected: '0 2px 8px rgba(0, 0, 0, 0.05)',
  flyout: '0 6px 16px rgba(0, 0, 0, 0.24)',
  popover: antdTheme.getDesignToken({
    algorithm: mode === 'dark' ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
  }).boxShadowSecondary,
});
