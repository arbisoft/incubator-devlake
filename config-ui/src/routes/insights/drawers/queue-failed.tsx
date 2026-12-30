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

import { EMPTY_STATE_SIZE, EmptyState } from '@/ui';

import { COPY } from '../constants';
import { isBusy } from '../utils/busy';

const QUEUE_COPY = COPY.drawer.queue;

export const QueueFailed = ({ error, onRetry }: { error: unknown; onRetry: () => void }) => (
  <EmptyState
    size={EMPTY_STATE_SIZE.SECTION}
    title={QUEUE_COPY.failed}
    description={isBusy(error) ? QUEUE_COPY.busy : undefined}
    action={<Button onClick={onRetry}>{QUEUE_COPY.retry}</Button>}
  />
);
