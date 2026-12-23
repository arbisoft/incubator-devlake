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

import styled, { css } from 'styled-components';

import { textStyle } from '@/ui/style-helpers';

const fillColumn = css`
  display: flex;
  flex-direction: column;
  min-height: 0;
`;

export const Root = styled.section<{ $fill: boolean }>`
  ${({ $fill }) =>
    $fill &&
    css`
      ${fillColumn}
      height: 100%;
    `}
  background: ${({ theme }) => theme.colors.bgContainer};
  border: 1px solid ${({ theme }) => theme.colors.border};
  border-radius: ${({ theme }) => theme.radius.lg}px;
`;

export const Head = styled.div<{ $single: boolean }>`
  display: flex;
  flex-wrap: ${({ $single }) => ($single ? 'nowrap' : 'wrap')};
  align-items: center;
  justify-content: space-between;
  gap: ${({ theme }) => theme.space.md}px;
  padding: ${({ theme }) => theme.space.md}px ${({ theme }) => theme.space.lg}px;
  border-bottom: 1px solid ${({ theme }) => theme.colors.borderSubtle};
`;

export const HeadCopy = styled.div<{ $single: boolean }>`
  display: flex;
  flex-direction: column;
  flex: ${({ $single }) => ($single ? '1 1 0' : '0 1 auto')};
  min-width: 0;
`;

export const TitleRow = styled.div`
  display: flex;
  align-items: center;
  gap: ${({ theme }) => theme.space.xs}px;
`;

export const Title = styled.h2<{ $single: boolean }>`
  ${textStyle('h3')}
  margin: 0;
  color: ${({ theme }) => theme.colors.text};
  ${({ $single }) =>
    $single
      ? css`
          overflow: hidden;
          text-overflow: ellipsis;
          white-space: nowrap;
        `
      : css`
          overflow-wrap: anywhere;
        `}
`;

export const Count = styled.span`
  ${textStyle('captionStrong')}
  padding: 0 ${({ theme }) => theme.space.xs}px;
  color: ${({ theme }) => theme.colors.primary};
  background: ${({ theme }) => theme.colors.primarySubtle};
  border: 1px solid ${({ theme }) => theme.colors.borderSubtle};
  border-radius: ${({ theme }) => theme.radius.pill}px;
`;

export const Adornment = styled.span`
  display: inline-flex;
  flex: none;
  align-items: center;
`;

export const Description = styled.p<{ $single: boolean }>`
  ${textStyle('body')}
  margin: 0;
  ${({ $single }) =>
    $single &&
    css`
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    `}
  color: ${({ theme }) => theme.colors.textSecondary};
`;

export const Actions = styled.div<{ $single: boolean }>`
  display: flex;
  flex-wrap: ${({ $single }) => ($single ? 'nowrap' : 'wrap')};
  flex: ${({ $single }) => ($single ? 'none' : '0 1 auto')};
  align-items: ${({ $single }) => ($single ? 'center' : 'stretch')};
  gap: ${({ theme }) => theme.space.xs}px;
`;

export const Body = styled.div<{ $fill: boolean }>`
  ${({ $fill }) =>
    $fill &&
    css`
      ${fillColumn}
      flex: 1 1 auto;
    `}
  padding: ${({ theme }) => theme.space.md}px ${({ theme }) => theme.space.lg}px;
`;
