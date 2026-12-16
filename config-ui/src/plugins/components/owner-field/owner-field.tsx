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

import { Alert, Button, Select } from 'antd';

import { OWNER_COPY, type ConnectionOwner } from '@/features/connections';
import { COMMON_COPY, FormField } from '@/ui';

import { COPY } from './constants';
import { toSelectValue } from './utils';

type OwnerFieldProps = Pick<ConnectionOwner, 'hasNoProject' | 'field'>;

/** The owner project of the connection, or why there is none to choose. */
export const OwnerField = ({ hasNoProject, field }: OwnerFieldProps) => {
  if (hasNoProject) return <Alert type="info" showIcon title={OWNER_COPY.noProject} />;

  const { label, description, required, value, options, loading, disabled, failed, onRetry, onChange } = field;
  return (
    <>
      <FormField label={label} description={description} required={required}>
        {(control) => (
          <Select<string>
            {...control}
            showSearch
            optionFilterProp="label"
            placeholder={COPY.placeholder}
            value={toSelectValue({ value, options })}
            options={options}
            loading={loading}
            disabled={disabled}
            onChange={onChange}
          />
        )}
      </FormField>
      {failed && (
        <Alert
          type="error"
          title={COPY.failed}
          action={
            <Button type="link" onClick={onRetry}>
              {COMMON_COPY.retry}
            </Button>
          }
        />
      )}
    </>
  );
};
