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

import { Root } from './styled';
import type { BlockedButtonProps } from './types';

const TOOLTIP_TRIGGERS: ('hover' | 'focus')[] = ['hover', 'focus'];

/**
 * A button that can say why it can't be used. A natively disabled button gets no hover or focus, so a blocked one is
 * only aria-disabled and ignores clicks. `disabled` still disables it natively while it isn't blocked.
 */
export const BlockedButton = ({ isBlocked, tooltip, disabled, type, onClick, ...props }: BlockedButtonProps) => (
  <Tooltip title={tooltip} trigger={TOOLTIP_TRIGGERS}>
    <Root
      {...props}
      type={type}
      $hasSurface={type !== 'text'}
      aria-disabled={isBlocked || undefined}
      disabled={!isBlocked && disabled}
      onClick={isBlocked ? undefined : onClick}
    />
  </Tooltip>
);
