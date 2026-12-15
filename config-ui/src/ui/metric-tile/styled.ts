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

import styled, { css, type DefaultTheme } from 'styled-components';

import type { AppThemeColors } from '@/theme/tokens';
import { focusRingStyle, motionTransition, textStyle } from '@/ui/style-helpers';

import { METRIC_TILE_LABEL_VARIANT, METRIC_TILE_TONE, METRIC_TILE_VALUE_VARIANT } from './constants';
import type { MetricTileLabelVariant, MetricTileTone, MetricTileValueVariant } from './types';

type ToneProps = { $tone: MetricTileTone };
type TileProps = ToneProps & { $bordered: boolean };

type TonePalette = { value: keyof AppThemeColors; border: keyof AppThemeColors; bg: keyof AppThemeColors };

const DEFAULT_PALETTE: TonePalette = { value: 'text', border: 'borderSubtle', bg: 'bgContainer' };

const TONE_PALETTE: Partial<Record<MetricTileTone, TonePalette>> = {
  [METRIC_TILE_TONE.WARNING]: { value: 'warningText', border: 'warning', bg: 'warningBg' },
  [METRIC_TILE_TONE.DANGER]: { value: 'error', border: 'error', bg: 'errorBg' },
};

const palette = ({ $tone }: ToneProps) => TONE_PALETTE[$tone] ?? DEFAULT_PALETTE;

const onBrand = ({ $tone }: ToneProps) => $tone === METRIC_TILE_TONE.ON_BRAND;

const STRIPE_WIDTH = 3;

export const HoverHint = styled.dd<ToneProps>`
  ${textStyle('caption')}
  ${motionTransition('opacity')}
  position: absolute;
  top: ${({ theme }) => theme.space.xs}px;
  right: ${({ theme }) => theme.space.sm}px;
  margin: 0;
  opacity: 0;
  color: ${({ theme }) => theme.colors.primary};
`;

const tileStyle = css<TileProps>`
  position: relative;
  display: flex;
  flex-direction: column;
  gap: ${({ theme, $tone }) => (onBrand({ $tone }) ? 0 : theme.space.xs)}px;
  min-width: 0;
  margin: 0;
  padding: ${({ theme, $tone }) => (onBrand({ $tone }) ? 0 : theme.space.md)}px;
  border: ${({ $bordered }) => ($bordered ? 1 : 0)}px solid ${(props) => props.theme.colors[palette(props).border]};
  border-radius: ${({ theme }) => theme.radius.lg}px;
  background: ${(props) => (props.$bordered ? props.theme.colors[palette(props).bg] : 'transparent')};

  &:hover ${HoverHint}, &:focus-visible ${HoverHint} {
    opacity: 1;
  }
`;

export const Stripe = styled.span<{ $color: keyof AppThemeColors }>`
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  width: ${STRIPE_WIDTH}px;
  border-radius: ${({ theme }) => theme.radius.lg}px 0 0 ${({ theme }) => theme.radius.lg}px;
  background: ${({ theme, $color }) => theme.colors[$color]};
`;

const STRIPE_COLOR: Partial<Record<MetricTileTone, keyof AppThemeColors>> = {
  [METRIC_TILE_TONE.SUCCESS]: 'success',
};

export const stripeColorKey = (tone: MetricTileTone): keyof AppThemeColors =>
  STRIPE_COLOR[tone] ?? TONE_PALETTE[tone]?.border ?? 'primary';

export const Tile = styled.dl<TileProps>`
  ${tileStyle}
`;

const LIFT = -2;

export const TileButton = styled.button<TileProps>`
  ${tileStyle}
  ${motionTransition('transform', 'border-color', 'box-shadow')}
  width: 100%;
  border-width: 1px;
  border-style: solid;
  font-family: inherit;
  text-align: left;
  cursor: pointer;
  background: ${({ theme }) => theme.colors.bgContainer};

  &:hover,
  &:focus-visible {
    border-color: ${({ theme }) => theme.colors.primary};
    box-shadow: ${({ theme }) => theme.shadow.popover};
  }

  &:hover {
    transform: translateY(${LIFT}px);
  }

  &:focus-visible {
    ${focusRingStyle}
  }

  @media (prefers-reduced-motion: reduce) {
    &:hover {
      transform: none;
    }
  }
`;

const labelScale = ({ $variant }: { $variant: MetricTileLabelVariant }) =>
  $variant === METRIC_TILE_LABEL_VARIANT.OVERLINE ? 'overline' : 'caption';

export const Label = styled.dt<ToneProps & { $variant: MetricTileLabelVariant; $reserveHint?: boolean }>`
  ${(props) => textStyle(labelScale(props))(props)}
  order: ${(props) => (onBrand(props) ? 2 : 0)};
  padding-inline-end: ${({ theme, $reserveHint }) => ($reserveHint ? theme.layout.metricTileHintReserve : 0)}px;
  color: ${({ theme, $tone }) => (onBrand({ $tone }) ? theme.sidebar.textMuted : theme.colors.textSecondary)};
`;

const valueScale = (props: ToneProps & { $variant: MetricTileValueVariant }) => {
  if (onBrand(props)) return 'h1';
  return props.$variant === METRIC_TILE_VALUE_VARIANT.FIGURE ? 'figure' : 'display';
};

const valueColor = (props: ToneProps & { theme: DefaultTheme; $valueTone?: 'danger' }) => {
  if (onBrand(props)) return props.theme.sidebar.text;
  return props.$valueTone === 'danger' ? props.theme.colors.errorActive : props.theme.colors[palette(props).value];
};

export const Value = styled.dd<ToneProps & { $variant: MetricTileValueVariant; $valueTone?: 'danger' }>`
  ${(props) => textStyle(valueScale(props))(props)}
  order: ${(props) => (onBrand(props) ? 1 : 0)};
  margin: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: ${valueColor};
`;

export const ValueRow = styled.div<ToneProps>`
  display: flex;
  align-items: baseline;
  gap: ${({ theme }) => theme.space.xs}px;
  order: ${(props) => (onBrand(props) ? 1 : 0)};
  min-width: 0;
`;

export const Adornment = styled.dd`
  ${textStyle('caption')}
  flex: none;
  order: 2;
  margin: 0;
  color: ${({ theme }) => theme.colors.textSecondary};
`;

export const Detail = styled.dd<ToneProps>`
  ${textStyle('caption')}
  order: 3;
  margin: 0;
  color: ${({ theme, $tone }) => (onBrand({ $tone }) ? theme.sidebar.textMuted : theme.colors.textSecondary)};
`;

export const Hint = styled.dd<ToneProps>`
  ${textStyle('caption')}
  order: 3;
  margin: 0;
  color: ${({ theme, $tone }) => (onBrand({ $tone }) ? theme.sidebar.textMuted : theme.colors.textSecondary)};
`;
