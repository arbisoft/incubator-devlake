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

import { CONFIRM_TONE, ConfirmModal } from '@/ui';

import { COPY } from '../constants';
import type { DetachDialogProps } from '../types';

export const DetachDialog = ({ open, webhook, operating, onConfirm, onCancel, afterClose }: DetachDialogProps) => {
  const handleConfirm = async () => {
    if (await onConfirm(webhook)) onCancel();
  };

  return (
    <ConfirmModal
      open={open}
      tone={CONFIRM_TONE.DEFAULT}
      title={COPY.detach.title(webhook.name)}
      description={COPY.detach.description}
      confirmLabel={COPY.detach.confirm}
      loading={operating}
      afterClose={afterClose}
      onConfirm={handleConfirm}
      onCancel={onCancel}
    />
  );
};
