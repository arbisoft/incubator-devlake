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

import { Tabs } from 'antd';
import { useState } from 'react';

import { TRUST_TAB } from '../../trust-constants';
import { TRUST_COPY } from '../../trust-copy';
import type { AxisStates, TrustState, TrustTab } from '../../types';

import { LivenessTab } from './liveness-tab';
import { SuppressedTab } from './suppressed-tab';

type TrustDrawerProps = { trust: TrustState; states: AxisStates; initialTab?: TrustTab; onRetry: () => void };

export const TrustDrawer = ({ trust, states, initialTab = TRUST_TAB.LIVENESS, onRetry }: TrustDrawerProps) => {
  const [tab, setTab] = useState<TrustTab>(initialTab);
  return (
    <Tabs
      activeKey={tab}
      onChange={(key) => setTab(key as TrustTab)}
      items={[
        {
          key: TRUST_TAB.LIVENESS,
          label: TRUST_COPY.tabs.liveness,
          children: <LivenessTab trust={trust} onRetry={onRetry} />,
        },
        { key: TRUST_TAB.SUPPRESSED, label: TRUST_COPY.tabs.suppressed, children: <SuppressedTab states={states} /> },
      ]}
    />
  );
};
