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

import { COMMON_COPY, FormField } from '@/ui';

import { COPY } from './constants';

type ProjectFieldProps = {
  label: string;
  required: boolean;
  /** '' selects the option with that value, or shows the placeholder when there is none. */
  value: string;
  options: { value: string; label: string }[];
  loading: boolean;
  disabled: boolean;
  failed: boolean;
  onRetry: () => void;
  onChange: (value: string) => void;
};

export const ProjectField = ({
  label,
  required,
  value,
  options,
  loading,
  disabled,
  failed,
  onRetry,
  onChange,
}: ProjectFieldProps) => (
  <>
    <FormField label={label} required={required}>
      {(control) => (
        <Select<string>
          {...control}
          showSearch
          optionFilterProp="label"
          placeholder={COPY.placeholder}
          value={value !== '' || options.some((option) => option.value === '') ? value : undefined}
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
