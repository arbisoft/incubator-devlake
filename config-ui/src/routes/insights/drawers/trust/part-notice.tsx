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

import { Alert } from 'antd';
import type { ReactNode } from 'react';

import { PART_STATE, type PartState } from '@/api/insights';
import { CODE_LANGUAGE, CodeBlock } from '@/ui';

import { TRUST_COPY } from '../../trust-copy';
import { Stack } from '../styled';

type PartProps = { state: PartState; error?: string; children: ReactNode };

// A part that did not compute shows a notice (and the admin-only message) in place of its content.
export const Part = ({ state, error, children }: PartProps) => {
  if (state === PART_STATE.OK) return <>{children}</>;
  return (
    <Stack>
      <Alert
        showIcon
        type="warning"
        title={state === PART_STATE.TIMED_OUT ? TRUST_COPY.partTimedOut : TRUST_COPY.partError}
      />
      {error && <CodeBlock value={error} copyLabel={TRUST_COPY.copyError} language={CODE_LANGUAGE.SHELL} />}
    </Stack>
  );
};
