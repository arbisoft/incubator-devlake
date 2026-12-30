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

import { COPY } from '../../constants';
import { isBusy } from '../../utils/busy';
import { Caption, Controls } from '../styled';

const DORA_DRAWER_COPY = COPY.dora.drawer;

// A block that failed shows a small notice and a retry; it never takes the other blocks down.
export const BlockFailed = ({ error, onRetry }: { error: unknown; onRetry: () => void }) => (
  <Controls>
    <Caption>{isBusy(error) ? COPY.dora.card.busy : DORA_DRAWER_COPY.blockFailed}</Caption>
    <Button size="small" onClick={onRetry}>
      {DORA_DRAWER_COPY.retry}
    </Button>
  </Controls>
);
