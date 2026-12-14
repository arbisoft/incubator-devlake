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

import { COPY } from '../../constants';
import type { ActionSummary } from '../../hooks/use-action-summary';
import { QUEUE_ALL } from '../../trust-constants';
import type { DrawerFrame, QueueAxis } from '../../types';
import { queueTitle } from '../../utils/queue';
import { Caption } from '../styled';

import { QueueDrawer } from './queue-drawer';

type QueueFrameInput = { project: string; axis?: QueueAxis; summary: ActionSummary };

export const queueFrame = ({ project, axis, summary }: QueueFrameInput): DrawerFrame => ({
  title: queueTitle(summary.rows),
  eyebrow: COPY.drawer.queueDrawer.eyebrow(project),
  footer: <Caption>{COPY.drawer.queueDrawer.footer}</Caption>,
  body: <QueueDrawer key={axis ?? QUEUE_ALL} project={project} initialAxis={axis} summary={summary} />,
});
