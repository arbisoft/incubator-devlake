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

import styled from 'styled-components';

import { textStyle } from '@/ui/style-helpers';

import { DORA_TILE_MIN_WIDTH, SEVERITY_CHIP_SIZE } from '../chart-constants';

export const Stack = styled.div`
  display: flex;
  flex-direction: column;
  gap: ${({ theme }) => theme.space.md}px;
`;

export const Hint = styled.p`
  ${textStyle('caption')}
  margin: 0;
  color: ${({ theme }) => theme.colors.textSecondary};
`;

export const Caption = styled.span`
  ${textStyle('caption')}
  color: ${({ theme }) => theme.colors.textSecondary};
`;

export const Mono = styled.span`
  ${textStyle('caption')}
  font-family: ${({ theme }) => theme.typography.monoFamily};
  color: ${({ theme }) => theme.colors.text};
`;

export const Strong = styled.span`
  ${textStyle('bodyMedium')}
  color: ${({ theme }) => theme.colors.text};
`;

export const DetailLine = styled.span`
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: ${({ theme }) => theme.space.xs}px;
`;

export const Cell = styled.div<{ $align?: 'right' }>`
  display: flex;
  flex-direction: column;
  align-items: ${({ $align }) => ($align === 'right' ? 'flex-end' : 'flex-start')};
  gap: ${({ theme }) => theme.space.xxs}px;
  min-width: 0;
  overflow-wrap: anywhere;
`;

export const Eyebrow = styled.span`
  ${textStyle('overline')}
  font-family: ${({ theme }) => theme.typography.monoFamily};
  color: ${({ theme }) => theme.colors.textSecondary};
`;

export const FooterBar = styled.div`
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: ${({ theme }) => theme.space.sm}px;
`;

export const TileRow = styled.div`
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(${({ theme }) => theme.layout.metricTileMinWidth}px, 1fr));
  gap: ${({ theme }) => theme.space.sm}px;
`;

const VOLUME_COLUMNS = 3;

export const VolumeRow = styled(TileRow)`
  grid-template-columns: repeat(${VOLUME_COLUMNS}, minmax(0, 1fr));
`;

export const DoraTileRow = styled(TileRow)`
  grid-template-columns: repeat(auto-fit, minmax(${DORA_TILE_MIN_WIDTH}px, 1fr));
`;

export const Detail = styled.div`
  display: flex;
  flex-direction: column;
  gap: ${({ theme }) => theme.space.xxs}px;
  padding: ${({ theme }) => theme.space.xs}px 0;
  background: ${({ theme }) => theme.colors.bgTableHeader};
`;

export const ChevronButton = styled.button`
  ${textStyle('bodyMedium')}
  display: inline-flex;
  align-items: center;
  gap: ${({ theme }) => theme.space.xs}px;
  padding: 0;
  color: ${({ theme }) => theme.colors.text};
  text-align: left;
  background: none;
  border: 0;
  cursor: pointer;
`;

export const Delta = styled.span<{ $positive: boolean }>`
  ${textStyle('bodyMedium')}
  color: ${({ theme, $positive }) => ($positive ? theme.colors.successText : theme.colors.errorActive)};
`;

const SEVERITY_FILL: Record<number, 'error' | 'warning' | 'textSecondary'> = { 1: 'error', 2: 'warning' };

export const SeverityChip = styled.span<{ $severity: number }>`
  ${textStyle('captionStrong')}
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: ${SEVERITY_CHIP_SIZE}px;
  height: ${SEVERITY_CHIP_SIZE}px;
  color: ${({ theme }) => theme.colors.textInverse};
  background: ${({ theme, $severity }) => theme.colors[SEVERITY_FILL[$severity] ?? 'textSecondary']};
  border-radius: ${({ theme }) => theme.radius.sm}px;
`;

export const Controls = styled.div`
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: ${({ theme }) => theme.space.sm}px;
`;

export const Heading = styled.h3`
  ${textStyle('bodyMedium')}
  margin: 0;
  color: ${({ theme }) => theme.colors.text};
`;

export const Section = styled.section`
  display: flex;
  flex-direction: column;
  gap: ${({ theme }) => theme.space.sm}px;
`;
