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

import { Button } from 'antd';

import { STATUS_BADGE_VARIANT, StatusBadge } from '@/ui';

import type { TrustState } from '../types';
import { trustPill } from '../utils/trust';

type TrustPillProps = { state: TrustState; onOpen: () => void };

export const TrustPill = ({ state, onOpen }: TrustPillProps) => {
  const { label, tone } = trustPill(state);
  return (
    <Button onClick={onOpen}>
      <StatusBadge tone={tone} label={label} variant={STATUS_BADGE_VARIANT.DOT} />
    </Button>
  );
};
