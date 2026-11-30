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

import { OTEL_ERROR_CODE, OTEL_REPLAY_KIND, OTEL_REPLAY_STATE } from '@/api/otel/constants';
import type { OtelReplayKind, OtelReplayRange, OtelReplayState } from '@/api/otel/types';
import { CONFIRM_TONE } from '@/ui/confirm-modal/constants';
import type { ConfirmConfig } from '@/ui/types';
import { formatPlural } from '@/utils/text';

export const REPLAY_DAY_FORMAT = 'YYYY-MM-DD';
export const REPLAY_MAX_LOOKBACK_DAYS = 89;
export const EMPTY_REPLAY_RANGE: OtelReplayRange = { startDate: '', endDate: '' };
export const ORGANIZATION_ID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export const REPLAY_COLUMN = {
  REQUESTED: 'requested',
  DAYS: 'days',
  STATUS: 'status',
  BATCHES: 'batches',
  ERROR: 'error',
  ACTIONS: 'actions',
} as const;

export const CANCELLABLE_REPLAY_STATES: readonly OtelReplayState[] = [
  OTEL_REPLAY_STATE.PENDING,
  OTEL_REPLAY_STATE.WAITING,
  OTEL_REPLAY_STATE.PROCESSING,
];

export const REPLAY_COPY = {
  rebindAction: (name: string) => `Change organization for ${name}`,
  title: 'Data rebuilds',
  description:
    "Rebuilds recompute every team's metrics, prompts and events for the chosen UTC days from retained telemetry.",
  rebuild: 'Rebuild data',
  tableLabel: 'Data rebuild requests',
  unavailable: 'Data rebuilds could not be loaded.',
  empty: {
    title: 'No data rebuilds yet',
    description: 'Rebuilds appear here when an organization changes or someone rebuilds data.',
  },
  columns: {
    requested: 'Requested',
    days: 'Days (UTC)',
    status: 'Status',
    batches: 'Replayed / skipped',
    error: 'Error',
    actions: 'Actions',
  },
  cancel: 'Cancel',
  replayName: (kind: OtelReplayKind, days: string) => `${REPLAY_COPY.kind[kind].toLowerCase()} for ${days}`,
  cancelFor: (name: string) => `Cancel the rebuild for ${name}`,
  cancelConfirm: {
    tone: CONFIRM_TONE.DANGER,
    title: (name: string) => `Cancel the rebuild for ${name}?`,
    description: () =>
      'A day already being saved finishes first; no further days are rebuilt. You can queue the days again later.',
    confirm: 'Cancel rebuild',
  } satisfies ConfirmConfig,
  keepRebuild: 'Keep rebuild',
  cancelled: (name: string) => `Rebuild cancelled for ${name}.`,
  batches: (replayed: number, skipped: number) => `${replayed} / ${skipped}`,
  kind: {
    [OTEL_REPLAY_KIND.METRICS]: 'Metrics',
    [OTEL_REPLAY_KIND.LOGS]: 'Prompts and events',
  } satisfies Record<OtelReplayKind, string>,
  state: {
    [OTEL_REPLAY_STATE.PENDING]: 'Pending',
    [OTEL_REPLAY_STATE.WAITING]: 'Waiting for end of day',
    [OTEL_REPLAY_STATE.PROCESSING]: 'Processing',
    [OTEL_REPLAY_STATE.COMPLETED]: 'Completed',
    [OTEL_REPLAY_STATE.FAILED]: 'Failed',
  },
  queued: (queued: number, reused: number, waiting: boolean) =>
    [
      queued === 0 ? 'Already queued.' : 'Rebuild queued.',
      reused > 0 && `${formatPlural(reused, 'request')} already pending covered some days.`,
      waiting && 'Today rebuilds after midnight UTC.',
    ]
      .filter(Boolean)
      .join(' '),
  rebuilding: (kind: OtelReplayKind, days: string, team: string | null) => {
    const requester = team ? `requested for ${team}` : 'requested manually';
    const what = REPLAY_COPY.kind[kind].toLowerCase();
    return `Rebuilding ${what} for ${days} (UTC), ${requester}. New telemetry appears once it finishes.`;
  },
  errors: {
    rebind: 'Check the organization ID and the days to rebuild, then try again.',
    replay: 'Pick days within the last 90 days, up to today (UTC).',
    connectionMissing: 'This connection no longer exists. Refresh the page.',
    alreadyBound:
      'This connection is already bound to this organization. Someone may have just changed it; check the current organization.',
    rebindRange:
      "Some of these days can't be rebuilt. Pick days from the connection's first day, within the last 90 days, up to today (UTC).",
    rebindFailed: 'Unable to change the organization. Please try again.',
    replayFailed: 'Unable to queue the rebuild. Please try again.',
    cancelFinished: 'This rebuild already finished. Refresh the list.',
    cancelMissing: 'This rebuild no longer exists. Refresh the list.',
    cancelFailed: 'Unable to cancel the rebuild. Please try again.',
  },
};

export const REBIND_ERROR_MAP: Record<string, string> = {
  [HttpStatusCode.BadRequest]: REPLAY_COPY.errors.rebind,
  [HttpStatusCode.NotFound]: REPLAY_COPY.errors.connectionMissing,
  [OTEL_ERROR_CODE.ALREADY_BOUND]: REPLAY_COPY.errors.alreadyBound,
  [OTEL_ERROR_CODE.REPLAY_RANGE]: REPLAY_COPY.errors.rebindRange,
};

export const REPLAY_ERROR_MAP: Record<string, string> = {
  [HttpStatusCode.BadRequest]: REPLAY_COPY.errors.replay,
  [HttpStatusCode.NotFound]: REPLAY_COPY.errors.connectionMissing,
};

export const CANCEL_REPLAY_ERROR_MAP: Record<string, string> = {
  [HttpStatusCode.NotFound]: REPLAY_COPY.errors.cancelMissing,
  [OTEL_ERROR_CODE.REPLAY_FINISHED]: REPLAY_COPY.errors.cancelFinished,
};
