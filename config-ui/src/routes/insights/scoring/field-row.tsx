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

import type { ReactNode } from 'react';

import type { HealthSettingKind } from '@/api/insights';
import { STATUS_BADGE_VARIANT, STATUS_TONE, StatusBadge } from '@/ui';

import { ResetControl } from './reset-control';
import { SCORING_COPY } from './scoring-copy';
import { Controls, Note, Problem, Row, RowHead } from './styled';

type FieldRowProps = {
  label: string;
  control: ReactNode;
  defaultText: string;
  overridden: boolean;
  reset: { kind: HealthSettingKind; settingKey: string; name: string };
  problem?: string;
};

// One edited value: its control, its default, the Overridden chip and a Reset when overridden.
export const FieldRow = ({ label, control, defaultText, overridden, reset, problem }: FieldRowProps) => (
  <Row>
    <RowHead>{label}</RowHead>
    <Controls>
      {control}
      <Note>{SCORING_COPY.defaultValue(defaultText)}</Note>
      {overridden && (
        <>
          <StatusBadge tone={STATUS_TONE.NEUTRAL} label={SCORING_COPY.overridden} variant={STATUS_BADGE_VARIANT.CHIP} />
          <ResetControl {...reset} />
        </>
      )}
    </Controls>
    {problem && <Problem role="alert">{problem}</Problem>}
  </Row>
);
