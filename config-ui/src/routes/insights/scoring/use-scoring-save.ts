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

import { message } from 'antd';
import { useCallback, useState } from 'react';

import API from '@/api';
import type { HealthSettingsRequest } from '@/api/insights';
import { toUserMessage } from '@/ui';
import { operator } from '@/utils';

import { serverMessage } from '../utils/scoring';

import { useScoringEdit } from './scoring-context';
import { SCORING_COPY } from './scoring-copy';

const HTTP_FORBIDDEN = '403';
const ERROR_MAP: Record<string, string> = { [HTTP_FORBIDDEN]: SCORING_COPY.forbidden };

// One PUT for one block; a 400 keeps the message for the block's Alert and leaves the edit open.
export const useScoringSave = () => {
  const { onChanged } = useScoringEdit();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string>();

  const save = useCallback(
    async (patch: HealthSettingsRequest) => {
      setError(undefined);
      const [ok, reason] = await operator(() => API.insights.putHealthSettings(patch), {
        setOperating: setSaving,
        hideToast: true,
      });
      if (!ok) {
        setError(serverMessage(reason) ?? toUserMessage(reason, ERROR_MAP, SCORING_COPY.saveFailed));
        return false;
      }
      message.success(SCORING_COPY.saved);
      onChanged();
      return true;
    },
    [onChanged],
  );

  const clearError = useCallback(() => setError(undefined), []);
  return { saving, error, save, clearError };
};
