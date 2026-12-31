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

export const Page = styled.div`
  display: flex;
  flex-direction: column;
  min-height: 100%;
  gap: ${({ theme }) => theme.space.md}px;
`;

// Panels grow to fill the page but never shrink below their cards, so a tall chart scrolls the page.
export const Panel = styled.div`
  display: flex;
  flex: 1 0 auto;
  flex-direction: column;
  gap: ${({ theme }) => theme.space.md}px;
`;

export const CardSlot = styled.div<{ $stacked: boolean }>`
  display: grid;
  flex: ${({ $stacked }) => ($stacked ? 'none' : '1 0 auto')};
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: ${({ $stacked }) => ($stacked ? 'auto' : 'minmax(min-content, 1fr)')};
  min-height: ${({ theme }) => theme.layout.insightsCardMinHeight}px;
`;
