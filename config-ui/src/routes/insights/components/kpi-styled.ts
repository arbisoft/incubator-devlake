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

import { toneColors } from '@/ui/style-helpers';

// Three over two on tablets, so the fifth tile never sits alone on its row.
export const Grid = styled.div`
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(${({ theme }) => theme.layout.insightsTileMinWidth}px, 1fr));
  gap: ${({ theme }) => theme.space.md}px;

  @media (min-width: ${({ theme }) => theme.layout.breakpointTablet}px) {
    grid-template-columns: repeat(6, minmax(0, 1fr));

    & > * {
      grid-column: span 2;
    }

    & > :nth-child(n + 4) {
      grid-column: span 3;
    }
  }

  @media (min-width: ${({ theme }) => theme.layout.breakpointDesktop}px) {
    grid-template-columns: repeat(5, minmax(0, 1fr));

    & > *,
    & > :nth-child(n + 4) {
      grid-column: auto;
    }
  }
`;

export const Urgent = styled.span<{ $urgent: boolean }>`
  color: ${({ theme, $urgent }) => toneColors(theme)[$urgent ? 'error' : 'success'].text};
`;
