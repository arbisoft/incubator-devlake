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

import { textStyle, toneColors } from '@/ui/style-helpers';

import type { VerdictTone } from './types';

type ToneProps = { $tone: VerdictTone };

export const Banner = styled.div<ToneProps>`
  display: flex;
  align-items: center;
  gap: ${({ theme }) => theme.space.sm}px;
  min-height: ${({ theme }) => theme.layout.verdictBannerMinHeight}px;
  padding: ${({ theme }) => theme.space.xs}px ${({ theme }) => theme.space.md}px;
  border: 1px solid ${(props) => toneColors(props.theme)[props.$tone].dot};
  border-radius: ${({ theme }) => theme.radius.lg}px;
  background: ${(props) => toneColors(props.theme)[props.$tone].bg};
`;

export const Tag = styled.span<ToneProps>`
  ${textStyle('overline')}
  flex: none;
  padding: 0 ${({ theme }) => theme.space.xs}px;
  border-radius: ${({ theme }) => theme.radius.sm}px;
  background: ${(props) => toneColors(props.theme)[props.$tone].text};
  color: ${({ theme }) => theme.colors.bgContainer};
  text-transform: ${({ theme }) => theme.typography.scale.overline.textTransform};
`;

export const Text = styled.span`
  ${textStyle('body')}
  flex: 1 1 auto;
  min-width: 0;
  color: ${({ theme }) => theme.colors.text};
`;
