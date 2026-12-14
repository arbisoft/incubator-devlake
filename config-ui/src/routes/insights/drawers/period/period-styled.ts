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

import { PERCENT } from '../../constants';
import type { ModelFamily } from '../../types';

const BAR_HEIGHT = 11;
const SWATCH_SIZE = 10;

export const MixBar = styled.div`
  display: flex;
  height: ${BAR_HEIGHT}px;
  overflow: hidden;
  background: ${({ theme }) => theme.colors.bgTableHeader};
  border-radius: ${({ theme }) => theme.radius.sm}px;
`;

export const MixSegment = styled.span<{ $family: ModelFamily; $share: number }>`
  flex: 0 0 ${({ $share }) => $share * PERCENT}%;
  background: ${({ theme, $family }) => theme.chart.models[$family]};
  border-right: 1px solid ${({ theme }) => theme.colors.bgContainer};
`;

export const Swatch = styled.span<{ $family: ModelFamily }>`
  display: inline-block;
  flex: none;
  width: ${SWATCH_SIZE}px;
  height: ${SWATCH_SIZE}px;
  background: ${({ theme, $family }) => theme.chart.models[$family]};
  border-radius: ${({ theme }) => theme.radius.sm}px;
`;

export const ModelName = styled.span<{ $child: boolean }>`
  ${textStyle('body')}
  display: inline-flex;
  align-items: center;
  gap: ${({ theme }) => theme.space.xs}px;
  padding-left: ${({ theme, $child }) => ($child ? theme.space.lg : 0)}px;
  color: ${({ theme }) => theme.colors.text};
`;

export const Mono = styled.span`
  ${textStyle('caption')}
  font-family: ${({ theme }) => theme.typography.monoFamily};
`;

export const PagerCaption = styled.p`
  ${textStyle('caption')}
  margin: 0;
  text-align: right;
  color: ${({ theme }) => theme.colors.textSecondary};
`;
