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

import { Link, useSearchParams } from 'react-router-dom';

import { PATHS } from '@/config';
import { BLUEPRINT_VIEW } from '@/config/route-keys';
import { readOrigin } from '@/features/connections/blueprint-origin';

import { DETAIL_COPY } from '../constants';

/** A link to the blueprint that this connection was made for. Shows nothing when the person came from elsewhere. */
export const BackToBlueprint = () => {
  const [searchParams] = useSearchParams();
  const origin = readOrigin(searchParams);
  if (!origin) return null;

  const { blueprintId, projectName } = origin;
  const path = projectName
    ? PATHS.PROJECT_BLUEPRINT_VIEW(projectName, BLUEPRINT_VIEW.CONFIGURATION)
    : PATHS.BLUEPRINT_VIEW(blueprintId, BLUEPRINT_VIEW.CONFIGURATION);
  return <Link to={path}>{DETAIL_COPY.backToBlueprint}</Link>;
};
