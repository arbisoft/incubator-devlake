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

import { Alert, Button } from 'antd';

import type { HealthSettingsRequest } from '@/api/insights';

import { SCORING_COPY } from './scoring-copy';
import { Actions, Note } from './styled';
import { useScoringSave } from './use-scoring-save';

type EditFooterProps = {
  request: HealthSettingsRequest | undefined;
  valid: boolean;
  onDone: () => void;
};

// Save sends the one request and closes the edit; a failure keeps the edit open with the server's message.
export const EditFooter = ({ request, valid, onDone }: EditFooterProps) => {
  const { saving, error, save } = useScoringSave();
  return (
    <>
      <Note>{SCORING_COPY.scope}</Note>
      {error && <Alert type="error" showIcon title={error} />}
      <Actions>
        <Button
          type="primary"
          size="small"
          loading={saving}
          disabled={!valid || request === undefined}
          onClick={async () => request && (await save(request)) && onDone()}
        >
          {SCORING_COPY.save}
        </Button>
        <Button size="small" disabled={saving} onClick={onDone}>
          {SCORING_COPY.cancel}
        </Button>
      </Actions>
    </>
  );
};
