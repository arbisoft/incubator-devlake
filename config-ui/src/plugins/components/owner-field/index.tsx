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
import type { ComponentProps } from 'react';

import { ProjectField } from '@/components/project-field';
import { OWNER_COPY } from '@/features/connections';

type OwnerFieldProps = {
  hasNoProject: boolean;
  field: ComponentProps<typeof ProjectField>;
};

/** The owner project of the connection, or why there is none to choose. */
export const OwnerField = ({ hasNoProject, field }: OwnerFieldProps) =>
  hasNoProject ? <Alert type="info" showIcon title={OWNER_COPY.noProject} /> : <ProjectField {...field} />;
