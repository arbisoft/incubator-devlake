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

import { useState } from 'react';

import { VERDICT_TONE, VerdictBanner } from '@/ui';

import { COPY, SECTION } from './constants';
import { DemoCase, DemoSection } from './demo-section';
import { VERDICT_DEMO } from './fixtures';

export const VerdictBannerDemo = () => {
  const [opened, setOpened] = useState(false);

  return (
    <DemoSection id={SECTION.VERDICT_BANNER} title={COPY.sections.verdictBanner}>
      {Object.values(VERDICT_TONE).map((tone) => (
        <DemoCase key={tone} label={tone}>
          <VerdictBanner
            tone={tone}
            tag={VERDICT_DEMO.tag[tone]}
            action={{ label: VERDICT_DEMO.action, onClick: () => setOpened(true) }}
          >
            {opened ? VERDICT_DEMO.actionDone : VERDICT_DEMO.text}
          </VerdictBanner>
        </DemoCase>
      ))}
    </DemoSection>
  );
};
