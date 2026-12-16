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
import { HttpStatusCode } from 'axios';

import { ACCESS_ERROR_CODE } from '@/api/access/constants';

export const WEBHOOK_PLUGIN = 'webhook';

/** Query parameter that names the project a new connection is for. */
export const PROJECT_PARAM = 'project';
/** The blueprint a new connection is made for, so that its page can offer a way back. */
export const BLUEPRINT_PARAM = 'blueprint';

export const OWNER_COPY = {
  label: { admin: 'Owner project', member: 'Project' },
  noOwner: 'No owner',
  noOwnerHint: 'Without an owner, only administrators can edit it or add it to a project.',
  required: 'Choose the project it belongs to.',
  blueprintChanged: 'This blueprint has changed since you opened the page. Reload the page and try again.',
  noProject: "You aren't in any project yet. Ask an admin to add you to one.",
  notInProject: 'You can add only connections and webhooks that belong to this project. Reload the page and try again.',
  scopeTaken: 'Another project already collects one of these. Ask an administrator to add it.',
};

/** Why a connection, or a blueprint that uses it, was refused because of the project it belongs to, by error code. */
export const OWNER_ERROR_MAP: Record<string, string> = {
  [ACCESS_ERROR_CODE.CONNECTION_PROJECT_REQUIRED]: OWNER_COPY.required,
  [ACCESS_ERROR_CODE.CONNECTION_NOT_IN_PROJECT]: OWNER_COPY.notInProject,
  [ACCESS_ERROR_CODE.SCOPE_IN_OTHER_PROJECT]: OWNER_COPY.scopeTaken,
};

/** Why a blueprint was not saved. The server answers 409 when the page holds an older copy than the one it stores. */
export const BLUEPRINT_ERROR_MAP: Record<string, string> = {
  ...OWNER_ERROR_MAP,
  [HttpStatusCode.Conflict]: OWNER_COPY.blueprintChanged,
};

export const HEALTH_TTL_MS = 30 * 60 * 1000;
export const HEALTH_CONCURRENCY = 3;
export const HEALTH_PROBE_TIMEOUT_MS = 20 * 1000;
export const HEALTH_STORAGE_KEY = 'devlake.connectionHealth';

export const HEALTH_FAILURE_REASON = {
  CREDENTIALS: 'credentials',
  UNREACHABLE: 'unreachable',
  FAILED: 'failed',
} as const;

export const COPY = {
  connectionNameFallback: (plugin: string, id: ID) => `${plugin}/connection/${id}`,
  shared: 'Shared connection, managed by an admin',
  failure: {
    [HEALTH_FAILURE_REASON.CREDENTIALS]: 'Credentials rejected',
    [HEALTH_FAILURE_REASON.UNREACHABLE]: 'Unreachable',
    [HEALTH_FAILURE_REASON.FAILED]: 'Connection failed',
  },
  testFailed: {
    fallback: 'Error when testing connection. Check the endpoint and the credentials, then try again.',
    credentials: 'Error when testing connection: the credentials were rejected.',
    unreachable: 'Error when testing connection: the server could not be reached.',
  },
};

export const HTTP_STATUS = {
  OK: 200,
  BAD_REQUEST: 400,
  CONFLICT: 409,
  UNAUTHORIZED: 401,
  FORBIDDEN: 403,
  REQUEST_TIMEOUT: 408,
  BAD_GATEWAY: 502,
  SERVICE_UNAVAILABLE: 503,
  GATEWAY_TIMEOUT: 504,
} as const;

export const TEST_ERROR_MAP: Record<string, string> = {
  [HTTP_STATUS.UNAUTHORIZED]: COPY.testFailed.credentials,
  [HTTP_STATUS.FORBIDDEN]: COPY.testFailed.credentials,
  [HTTP_STATUS.REQUEST_TIMEOUT]: COPY.testFailed.unreachable,
  [HTTP_STATUS.BAD_GATEWAY]: COPY.testFailed.unreachable,
  [HTTP_STATUS.SERVICE_UNAVAILABLE]: COPY.testFailed.unreachable,
  [HTTP_STATUS.GATEWAY_TIMEOUT]: COPY.testFailed.unreachable,
};

export const UNREACHABLE_STATUSES: readonly number[] = [
  HTTP_STATUS.REQUEST_TIMEOUT,
  HTTP_STATUS.BAD_GATEWAY,
  HTTP_STATUS.SERVICE_UNAVAILABLE,
  HTTP_STATUS.GATEWAY_TIMEOUT,
];

export const REJECTED_STATUSES: readonly number[] = [HTTP_STATUS.UNAUTHORIZED, HTTP_STATUS.FORBIDDEN];

// Plugins report a rejected credential as a 400, a 200 with success false, or a message only.
export const CREDENTIAL_MESSAGE =
  /unauthori[sz]ed|forbidden|\b40[13]\b|invalid token|bad credentials|verify token failed|authenticat/i;

export const UNREACHABLE_MESSAGE =
  /failed to connect|resolve dns|connection refused|no such host|timed? ?out|network error|i\/o timeout|dial tcp/i;

export const MESSAGE_MAX_LENGTH = 200;

// Marks a Go error dump, whose readable summary is in its first "Wraps" line.
export const ERROR_DUMP_MARKER = 'stack trace';
export const ERROR_DUMP_SUMMARY = /^Wraps: \(\d+\) (.+)$/;
export const ERROR_DUMP_NOISE = 'attached stack trace';
