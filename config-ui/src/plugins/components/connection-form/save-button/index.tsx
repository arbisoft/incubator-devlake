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

import { Tooltip } from 'antd';

import { SubmitButton } from '@/ui';

import { COPY } from '../constants';

type SaveButtonProps = {
  disabled: boolean;
  loading: boolean;
  /** Blocks the button and says why, on hover and on keyboard focus. */
  blockedReason?: string;
  onClick: () => void;
};

const triggers: ('hover' | 'focus')[] = ['hover', 'focus'];

export const SaveButton = ({ disabled, loading, blockedReason, onClick }: SaveButtonProps) => {
  const isBlocked = blockedReason !== undefined;
  return (
    <Tooltip title={blockedReason} trigger={triggers}>
      {/* a natively disabled button gets no hover or focus, so a blocked one is only aria-disabled */}
      <SubmitButton
        htmlType="button"
        type="primary"
        loading={loading}
        disabled={!isBlocked && disabled}
        aria-disabled={isBlocked || undefined}
        onClick={isBlocked ? undefined : onClick}
      >
        {COPY.save.label}
      </SubmitButton>
    </Tooltip>
  );
};
