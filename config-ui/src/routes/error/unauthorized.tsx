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

import { Button } from 'antd';
import { useNavigate } from 'react-router-dom';

import { PATHS } from '@/config';
import { EMPTY_ILLUSTRATION, EMPTY_STATE_SIZE, EmptyState } from '@/ui';

import { COPY } from './constants';

// Shown in place of a screen when the API refuses the project it is about. Hiding links is not enough, because a typed
// URL skips them, so every page that loads a project, blueprint or pipeline answers with this.
export const Unauthorized = () => {
  const navigate = useNavigate();

  return (
    <EmptyState
      illustration={EMPTY_ILLUSTRATION.ERROR}
      size={EMPTY_STATE_SIZE.SECTION}
      title={COPY.unauthorized.title}
      description={COPY.unauthorized.description}
      action={<Button onClick={() => navigate(PATHS.PROJECTS())}>{COPY.unauthorized.back}</Button>}
    />
  );
};
