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
import type { AxisStates, DrawerFrame } from '../../types';
import { FooterBar, Stack } from '../styled';

import { DoraTiles } from './dora-tiles';
import { HistogramBlock } from './histogram-block';
import { RecoveryBlock } from './recovery-block';
import { StagesBlock } from './stages-block';

const DORA_DRAWER_COPY = COPY.dora.drawer;

type DoraFrameInput = {
  project: string;
  end: string;
  states: AxisStates;
  onOpenThroughput: () => void;
};

export const doraFrame = ({ project, end, states, onOpenThroughput }: DoraFrameInput): DrawerFrame => ({
  title: DORA_DRAWER_COPY.title,
  eyebrow: DORA_DRAWER_COPY.eyebrow(project),
  footer: (
    <FooterBar>
      <Button onClick={onOpenThroughput}>{DORA_DRAWER_COPY.inspect}</Button>
    </FooterBar>
  ),
  body: (
    <Stack>
      <DoraTiles states={states} />
      <StagesBlock project={project} end={end} />
      <HistogramBlock project={project} end={end} />
      <RecoveryBlock project={project} end={end} />
    </Stack>
  ),
});
