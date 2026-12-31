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

import { RightOutlined } from '@ant-design/icons';
import { Select } from 'antd';
import styled from 'styled-components';

import { textStyle } from '@/ui/style-helpers';

export const Controls = styled.div`
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: ${({ theme }) => theme.space.sm}px;
`;

export const ControlLabel = styled.label`
  ${textStyle('caption')}
  display: inline-flex;
  align-items: center;
  gap: ${({ theme }) => theme.space.xs}px;
  color: ${({ theme }) => theme.colors.textSecondary};
`;

export const Stamp = styled.span`
  ${textStyle('caption')}
  color: ${({ theme }) => theme.colors.textTertiary};
`;

export const ProjectSelect = styled(Select<string>)`
  width: ${({ theme }) => theme.layout.insightsProjectPickerWidth}px;
`;

export const AsOfSlot = styled.span`
  display: inline-flex;

  .ant-picker {
    width: ${({ theme }) => theme.layout.datePickerWidth}px;
  }
`;

export const DescriptionRow = styled.span`
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: ${({ theme }) => theme.space.sm}px;
`;

export const BadgeGroup = styled.span`
  display: inline-flex;
  align-items: center;
  gap: ${({ theme }) => theme.space.xs}px;
`;

export const ChipIcon = styled(RightOutlined)`
  ${textStyle('caption')}
`;
