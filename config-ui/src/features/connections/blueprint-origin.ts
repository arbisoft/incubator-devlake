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

import { createSearchParams } from 'react-router-dom';

import { BLUEPRINT_PARAM, PROJECT_PARAM } from './constants';

/** The blueprint that a person left to make a connection. `projectName` is '' for a blueprint without a project. */
type BlueprintOrigin = { blueprintId: ID; projectName: string };

export const toOriginSearch = ({ blueprintId, projectName }: BlueprintOrigin) =>
  `?${createSearchParams({
    [BLUEPRINT_PARAM]: String(blueprintId),
    ...(projectName && { [PROJECT_PARAM]: projectName }),
  })}`;

/** Only the id and the project are read, never a path, so that a crafted link can't lead outside the blueprint pages. */
export const readOrigin = (params: URLSearchParams): BlueprintOrigin | undefined => {
  const blueprintId = params.get(BLUEPRINT_PARAM) ?? '';
  return /^\d+$/.test(blueprintId) ? { blueprintId, projectName: params.get(PROJECT_PARAM) ?? '' } : undefined;
};
