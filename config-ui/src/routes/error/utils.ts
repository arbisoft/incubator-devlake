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

import { HttpStatusCode, isAxiosError } from 'axios';
import { isRouteErrorResponse } from 'react-router-dom';

import { ACCESS_ERROR_CODE } from '@/api/access/constants';
import { COPY as LAYOUT_COPY } from '@/routes/layout/constants';

import { COPY } from './constants';

export const getRouteErrorTitle = (error: unknown): string => {
  if (isRouteErrorResponse(error)) return COPY.requestFailed(error.status);
  if (error instanceof Error && error.message === LAYOUT_COPY.initializationFailed) return error.message;
  return COPY.unknown;
};

// The API answers 403 with this code when the signed-in person has no access to the project a page is about.
export const isProjectForbidden = (error: unknown): boolean =>
  isAxiosError(error) &&
  error.response?.status === HttpStatusCode.Forbidden &&
  error.response.data?.code === ACCESS_ERROR_CODE.PROJECT_FORBIDDEN;
