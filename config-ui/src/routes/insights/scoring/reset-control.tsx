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

import { UndoOutlined } from '@ant-design/icons';
import { useCallback } from 'react';

import API from '@/api';
import type { HealthSettingKind } from '@/api/insights';
import { CONFIRM_TONE, ConfirmModal, IconButton, toUserMessage, useConfirmFlow } from '@/ui';
import { operator } from '@/utils';

import { useScoringEdit } from './scoring-context';
import { SCORING_COPY } from './scoring-copy';

export type ResetControlProps = { kind: HealthSettingKind; settingKey: string; name: string; onDone?: () => void };

const HTTP_FORBIDDEN = '403';
const ERROR_MAP: Record<string, string> = { [HTTP_FORBIDDEN]: SCORING_COPY.forbidden };
const CONFIRM_COPY = SCORING_COPY.confirm;

export const ResetControl = ({ kind, settingKey, name, onDone }: ResetControlProps) => {
  const { onChanged } = useScoringEdit();
  const resolve = useCallback(
    () => ({
      name,
      config: {
        tone: CONFIRM_TONE.DEFAULT,
        title: CONFIRM_COPY.title,
        description: CONFIRM_COPY.description,
        confirm: CONFIRM_COPY.confirm,
      },
    }),
    [name],
  );
  const run = useCallback(
    async (_pending: true, setLoading: (loading: boolean) => void) => {
      const [ok] = await operator(() => API.insights.resetHealthSetting(kind, settingKey), {
        setOperating: setLoading,
        formatMessage: () => SCORING_COPY.resetDone(name),
        formatReason: (error) => toUserMessage(error, ERROR_MAP, SCORING_COPY.resetFailed),
      });
      if (ok) {
        onChanged();
        onDone?.();
      }
      return ok;
    },
    [kind, settingKey, name, onChanged, onDone],
  );
  const { request, confirmProps } = useConfirmFlow<true>({ resolve, run });
  return (
    <>
      <IconButton icon={<UndoOutlined aria-hidden />} label={SCORING_COPY.reset} onClick={() => request(true)} />
      <ConfirmModal {...confirmProps} />
    </>
  );
};
