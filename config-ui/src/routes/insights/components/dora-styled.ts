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

import { DORA_CHART } from '../chart-constants';

export const Strip = styled.div`
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: ${({ theme }) => theme.space.xs}px;
  padding: ${({ theme }) => theme.space.sm}px;
  background: ${({ theme }) => theme.colors.bgTableHeader};
  border: 1px solid ${({ theme }) => theme.colors.border};
  border-radius: ${({ theme }) => theme.radius.md}px;
`;

export const SelectSlot = styled.div`
  flex: none;
  width: ${({ theme }) => theme.layout.insightsToolbarSelectWidth}px;

  .ant-select {
    width: 100%;
  }
`;

export const Frame = styled.div<{ $stacked: boolean; $minHeight: number }>`
  position: relative;
  flex: ${({ $stacked }) => ($stacked ? 'none' : '1 1 0')};
  min-height: ${({ $minHeight }) => $minHeight}px;
  margin-top: ${({ theme }) => theme.space.sm}px;
`;

export const Overlay = styled.div<{ $top: number; $height: number }>`
  position: absolute;
  top: ${({ $top }) => $top}px;
  right: ${DORA_CHART.gridRight}px;
  left: ${DORA_CHART.gridLeft}px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: ${({ theme }) => theme.space.xs}px;
  height: ${({ $height }) => $height}px;
  background: ${({ theme }) => theme.colors.bgContainer};
  border: 1px dashed ${({ theme }) => theme.colors.border};
  border-radius: ${({ theme }) => theme.radius.md}px;
`;

export const Dormant = styled.div<{ $height: number }>`
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: ${({ theme }) => theme.space.xs}px;
  height: ${({ $height }) => $height}px;
  padding: 0 ${({ theme }) => theme.space.xl}px;
  text-align: center;
  background: ${({ theme }) => theme.colors.bgTableHeader};
  border: 1px dashed ${({ theme }) => theme.colors.border};
  border-radius: ${({ theme }) => theme.radius.lg}px;
`;

export const OverlayTitle = styled.strong`
  ${textStyle('bodyMedium')}
  color: ${({ theme }) => theme.colors.text};
`;

export const OverlayText = styled.span`
  ${textStyle('caption')}
  color: ${({ theme }) => theme.colors.textSecondary};
`;

export const Footer = styled.p`
  ${textStyle('caption')}
  margin: ${({ theme }) => theme.space.sm}px 0 0;
  color: ${({ theme }) => theme.colors.textSecondary};
`;
