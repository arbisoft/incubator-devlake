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

import { ConfirmModal, CONFIRM_TONE } from '@/ui';

import { COPY } from '../constants';
import type { FollowUpModalsProps } from '../types';

/** Confirms a removal, then offers to collect the data again. */
export const FollowUpModals = ({
  removeProps,
  isOpen,
  isRunning,
  onRecollect,
  onPostpone,
  afterClose,
}: FollowUpModalsProps) => (
  <>
    <ConfirmModal {...removeProps} />
    <ConfirmModal
      open={isOpen}
      tone={CONFIRM_TONE.DEFAULT}
      title={COPY.followUp.title}
      description={COPY.followUp.description}
      confirmLabel={COPY.followUp.confirm}
      cancelLabel={COPY.followUp.cancel}
      loading={isRunning}
      onConfirm={onRecollect}
      onCancel={onPostpone}
      afterClose={afterClose}
    />
  </>
);
