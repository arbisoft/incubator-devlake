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

import { formatRelativeTime } from '@/ui';

import { AXIS_STATUS } from '../../constants';
import { TRUST_COPY } from '../../trust-copy';
import type { AxisStates, DrawerFrame, TrustState, TrustTab } from '../../types';
import { Caption } from '../styled';

import { TrustDrawer } from './trust-drawer';

type TrustFrameInput = {
  project: string;
  trust: TrustState;
  states: AxisStates;
  tab?: TrustTab;
  onRetry: () => void;
};

export const trustFrame = ({ project, trust, states, tab, onRetry }: TrustFrameInput): DrawerFrame => ({
  title: TRUST_COPY.title,
  eyebrow: TRUST_COPY.eyebrow(project),
  footer: (
    <Caption>
      {trust.status === AXIS_STATUS.READY
        ? TRUST_COPY.footerComputed(trust.data.window.days, formatRelativeTime(trust.data.computedAt))
        : TRUST_COPY.footer}
    </Caption>
  ),
  body: <TrustDrawer key={tab} trust={trust} states={states} initialTab={tab} onRetry={onRetry} />,
});
