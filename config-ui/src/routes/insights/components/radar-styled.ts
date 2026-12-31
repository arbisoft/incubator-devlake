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

import styled, { css, type RuleSet } from 'styled-components';

import { focusRingStyle, textStyle, visuallyHidden } from '@/ui/style-helpers';

export const Scale = styled.p`
  ${textStyle('caption')}
  margin: 0;
  text-align: center;
  font-family: ${({ theme }) => theme.typography.monoFamily};
  color: ${({ theme }) => theme.colors.textTertiary};
`;

// When it fills the card, the chart is laid over the frame so its own height can't grow the frame it measures.
export const ChartFrame = styled.div<{ $stacked: boolean }>`
  position: relative;
  flex: none;
  min-width: 0;
  min-height: ${({ $stacked, theme }) => ($stacked ? 0 : theme.layout.insightsChartHeight.radar)}px;
  ${({ $stacked }) =>
    !$stacked &&
    css`
      & > [role='img'] {
        position: absolute;
        inset: 0 0 auto;
      }
    `}
`;

// The leading spacer mirrors the side column to centre the radar, and gives way before the chart turns compact.
export const WideBody = styled.div`
  display: grid;
  flex: 1 0 auto;
  grid-template-columns:
    minmax(0, ${({ theme }) => theme.layout.insightsRadarSideWidth}px)
    minmax(${({ theme }) => theme.layout.insightsRadarCompactBreakpoint}px, 1fr)
    ${({ theme }) => theme.layout.insightsRadarSideWidth}px;
  gap: ${({ theme }) => theme.space.md}px;

  &::before {
    content: '';
  }
`;

export const TableSlot = styled.div`
  min-width: 0;
  overflow: auto;
`;

export const SideColumn = styled.div`
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: ${({ theme }) => theme.space.sm}px;

  & > p {
    margin: 0;
    text-align: left;
  }
`;

export const CenterCaption = styled.p`
  ${textStyle('body')}
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  margin: 0;
  padding: 0 ${({ theme }) => theme.space.xl}px;
  text-align: center;
  color: ${({ theme }) => theme.colors.textSecondary};
  pointer-events: none;
`;

export const Legend = styled.ul<{ $vertical?: boolean }>`
  ${textStyle('caption')}
  display: flex;
  flex-direction: ${({ $vertical }) => ($vertical ? 'column' : 'row')};
  flex-wrap: wrap;
  align-items: ${({ $vertical }) => ($vertical ? 'flex-start' : 'stretch')};
  justify-content: ${({ $vertical }) => ($vertical ? 'flex-start' : 'center')};
  gap: ${({ theme }) => theme.space.xxs}px ${({ theme }) => theme.space.md}px;
  margin: ${({ $vertical, theme }) => ($vertical ? 0 : theme.space.sm)}px 0 0;
  padding: 0;
  list-style: none;
  color: ${({ theme }) => theme.colors.textSecondary};
`;

export const LegendItem = styled.li`
  display: inline-flex;
  align-items: center;
  gap: ${({ theme }) => theme.space.xs}px;
`;

const SWATCH_WIDTH = 18;
const SWATCH_LINE = 2;
const HOLLOW_SIZE = 10;

type SwatchKind = 'current' | 'previous' | 'target' | 'hollow';

const SWATCH: Record<SwatchKind, RuleSet<object>> = {
  current: css`
    width: ${SWATCH_WIDTH}px;
    height: ${SWATCH_LINE}px;
    background: ${({ theme }) => theme.chart.current};
  `,
  previous: css`
    width: ${SWATCH_WIDTH}px;
    border-top: ${SWATCH_LINE}px dashed ${({ theme }) => theme.chart.previous};
  `,
  target: css`
    width: ${SWATCH_WIDTH}px;
    border-top: ${SWATCH_LINE}px dotted ${({ theme }) => theme.chart.target};
  `,
  hollow: css`
    width: ${HOLLOW_SIZE}px;
    height: ${HOLLOW_SIZE}px;
    border: ${SWATCH_LINE}px solid ${({ theme }) => theme.chart.muted};
    border-radius: ${({ theme }) => theme.radius.pill}px;
  `,
};

export const Swatch = styled.span<{ $kind: SwatchKind }>`
  display: inline-block;
  ${({ $kind }) => SWATCH[$kind]}
`;

export const PartialCaption = styled.p`
  ${textStyle('caption')}
  margin: ${({ theme }) => theme.space.xs}px 0 0;
  text-align: center;
  color: ${({ theme }) => theme.colors.textSecondary};
`;

// Zero height, so the focused panel opens over the card without moving anything.
export const KeyboardAnchor = styled.div`
  position: relative;
  height: 0;
`;

export const KeyboardList = styled.ul`
  list-style: none;

  &:not(:focus-within) {
    ${visuallyHidden}
  }

  &:focus-within {
    position: absolute;
    top: 0;
    left: 0;
    z-index: ${({ theme }) => theme.zIndex.flyout};
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: ${({ theme }) => theme.space.xxs}px;
    margin: 0;
    padding: ${({ theme }) => theme.space.sm}px;
    background: ${({ theme }) => theme.colors.bgContainer};
    border: 1px solid ${({ theme }) => theme.colors.border};
    border-radius: ${({ theme }) => theme.radius.md}px;
    box-shadow: ${({ theme }) => theme.shadow.popover};
  }

  button {
    ${textStyle('body')}
    padding: ${({ theme }) => theme.space.xxs}px ${({ theme }) => theme.space.xs}px;
    font-family: inherit;
    text-align: left;
    color: ${({ theme }) => theme.colors.text};
    background: transparent;
    border: 0;
    cursor: pointer;
  }

  button:disabled {
    color: ${({ theme }) => theme.colors.textTertiary};
    cursor: default;
  }

  button:focus-visible {
    ${focusRingStyle}
  }
`;
