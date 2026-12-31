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

// Pure token values with no imports, so unit tests and e2e specs can import this file by relative path.

const WHITE = '#FFFFFF';
const SIDEBAR_BG_LIGHT = '#1E1A40';
const SELECTED_BG_LIGHT = '#D1CCFF';
const SELECTED_BG_DARK = '#352F6A';
const SIDEBAR_TEXT_MUTED = 'rgba(255, 255, 255, 0.65)';
const SIDEBAR_ITEM_HOVER_BG = 'rgba(255, 255, 255, 0.08)';
const SIDEBAR_LOGO_FILTER = 'brightness(0) invert(1)';

export const CONNECTOR_BRAND_COLORS = {
  asana: { light: '#ED4E4E', dark: '#F06A6A' },
  hubspot: { light: '#FF3705', dark: '#FF7A59' },
  linear: { light: '#5E6AD2', dark: '#6873D5' },
  bamboo: { light: '#0052CC', dark: '#1473FF' },
  sonarqube: { light: '#126ED3', dark: '#1479E8' },
} as const;

export const PALETTE = {
  light: {
    brand: { onPrimary: WHITE },
    colors: {
      primary: '#473D99',
      primaryHover: '#685DA6',
      primaryActive: '#2E2873',
      link: '#473D99',
      primarySubtle: '#FAFAFF',
      primarySubtleEnd: '#F4F2FF',
      primarySubtleBorder: '#D2CCFF',
      selectedBg: SELECTED_BG_LIGHT,
      onSelected: SIDEBAR_BG_LIGHT,
      focusRing: '#685DA6',
      iconBrand: '#473D99',
      text: '#141414',
      textSecondary: '#6E6E6E',
      textDisabled: '#BFBFBF',
      border: '#D9D9D9',
      borderSubtle: '#F0F0F0',
      bgLayout: WHITE,
      bgContainer: WHITE,
      bgTableHeader: '#FAFAFA',
      error: '#F5222D',
      errorActive: '#CF1322',
      successText: '#027A48',
      warningText: '#B54708',
      infoText: '#0958D9',
      warningBg: '#FFF7E6',
      infoTintBg: '#E6F7FF',
      infoBg: '#E6F7FF',
    },
    sidebar: {
      bg: SIDEBAR_BG_LIGHT,
      divider: '#332E5C',
      text: WHITE,
      icon: WHITE,
      textMuted: SIDEBAR_TEXT_MUTED,
      itemHoverBg: SIDEBAR_ITEM_HOVER_BG,
      itemActiveBg: SELECTED_BG_LIGHT,
      itemActiveText: SIDEBAR_BG_LIGHT,
      logoFilter: SIDEBAR_LOGO_FILTER,
    },
    chart: {
      current: '#473D99',
      previous: '#6E6E6E',
      target: '#8C8C8C',
      muted: '#6E6E6E',
      grid: '#F0F0F0',
      gridStrong: '#D9D9D9',
      dora: '#4D4E5F',
      models: {
        fable: '#C2409A',
        opus: '#2E2873',
        sonnet: '#5B4FB8',
        haiku: '#8478D9',
        mixed: '#0E7C86',
        other: '#70727F',
        total: '#5B4FB8',
      },
      defectProd: '#CF1322',
      defectStaging: '#B54708',
      stages: { coding: '#473D99', pickup: '#B54708', review: '#0E7C86', deploy: '#CF1322' },
      status: {
        good: '#027A48',
        warning: '#B54708',
        serious: '#D4380D',
        critical: '#CF1322',
      },
    },
  },
  dark: {
    brand: { onPrimary: WHITE },
    colors: {
      primary: '#685DA6',
      primaryHover: '#8A81B3',
      primaryActive: '#605697',
      link: '#9D93E0',
      primarySubtle: '#1B192C',
      primarySubtleEnd: '#262340',
      primarySubtleBorder: '#3F3A75',
      selectedBg: SELECTED_BG_DARK,
      onSelected: WHITE,
      focusRing: '#9D93E0',
      iconBrand: '#9D93E0',
      text: '#E3E3E6',
      textSecondary: '#A0A1A8',
      textDisabled: '#70727F',
      border: '#3A3A3C',
      borderSubtle: '#2D2D2F',
      bgLayout: '#1B1B1D',
      bgContainer: '#242526',
      bgTableHeader: '#2D2D2F',
      error: '#FF4D4F',
      errorActive: '#FF7875',
      successText: '#6CCB8B',
      warningText: '#F4BE55',
      infoText: '#69B1FF',
      warningBg: '#33290F',
      infoTintBg: '#162033',
    },
    sidebar: {
      bg: '#141225',
      divider: '#2B2650',
      text: WHITE,
      icon: WHITE,
      textMuted: SIDEBAR_TEXT_MUTED,
      itemHoverBg: SIDEBAR_ITEM_HOVER_BG,
      itemActiveBg: SELECTED_BG_DARK,
      itemActiveText: WHITE,
      logoFilter: SIDEBAR_LOGO_FILTER,
    },
    chart: {
      current: '#9D93E0',
      previous: '#A0A1A8',
      target: '#70727F',
      muted: '#70727F',
      grid: '#2D2D2F',
      gridStrong: '#3A3A3C',
      dora: '#A0A1A8',
      models: {
        fable: '#D66FB0',
        opus: '#C9C2F5',
        sonnet: '#9D93E0',
        haiku: '#7D72C9',
        mixed: '#4FC1C9',
        other: '#94959F',
        total: '#9D93E0',
      },
      defectProd: '#FF7875',
      defectStaging: '#F4BE55',
      stages: { coding: '#9D93E0', pickup: '#F4BE55', review: '#4FC1C9', deploy: '#FF7875' },
      status: {
        good: '#6CCB8B',
        warning: '#F4BE55',
        serious: '#FF9C6E',
        critical: '#FF7875',
      },
    },
  },
} as const;
