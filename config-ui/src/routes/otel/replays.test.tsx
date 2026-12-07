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

import { fireEvent, screen, waitFor } from '@testing-library/react';
import { message } from 'antd';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import API from '@/api';
import { OTEL_ERROR_CODE, OTEL_REPLAY_KIND, OTEL_REPLAY_STATE, type OtelReplay } from '@/api/otel';
import { COMMON_COPY } from '@/ui';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { silenceFeedback } from './components/__tests__/modal-test-utils';
import { CANCELLABLE_REPLAY_STATES, REPLAY_COPY } from './replay-constants';
import { OtelReplays } from './replays';
import { formatReplayName } from './utils';

vi.mock('@/api', () => ({ default: { otel: { listReplays: vi.fn(), createReplay: vi.fn(), cancelReplay: vi.fn() } } }));

const otel = vi.mocked(API.otel);

const replay = (overrides: Partial<OtelReplay>): OtelReplay => ({
  id: 1,
  requestedForConnectionId: null,
  kind: OTEL_REPLAY_KIND.METRICS,
  rangeStart: '2026-10-19T00:00:00Z',
  rangeEnd: '2026-10-20T00:00:00Z',
  state: OTEL_REPLAY_STATE.WAITING,
  replayedBatches: 3,
  skippedBatches: 1,
  errorMessage: null,
  requestedBy: 'admin@example.com',
  createdAt: '2026-10-19T08:00:00Z',
  completedAt: null,
  ...overrides,
});

const cancelLabel = (replay: OtelReplay) => REPLAY_COPY.cancelFor(formatReplayName(replay));

const MULTI_DAY_RANGE = '2026-10-01 – 2026-10-19';

const ROWS = [
  replay({ id: 1 }),
  replay({
    id: 2,
    requestedForConnectionId: 5,
    rangeStart: '2026-10-01T00:00:00Z',
    state: OTEL_REPLAY_STATE.FAILED,
    errorMessage: 'converter failed',
  }),
  replay({ id: 3, kind: OTEL_REPLAY_KIND.LOGS, state: OTEL_REPLAY_STATE.COMPLETED, requestedBy: null }),
];

describe('OtelReplays', () => {
  beforeEach(silenceFeedback);

  it('lists rebuild requests with state, kind, inclusive days and the error in a fixed layout', async () => {
    otel.listReplays.mockResolvedValue({ replays: ROWS, count: ROWS.length });
    renderWithTheme(<OtelReplays version={0} />);

    expect(await screen.findByText(MULTI_DAY_RANGE)).toBeTruthy();
    expect(screen.getByRole('table', { name: REPLAY_COPY.tableLabel }).style.tableLayout).toBe('fixed');
    expect(screen.getAllByText('2026-10-19')).toHaveLength(2);
    expect(screen.getByText(MULTI_DAY_RANGE)).toBeTruthy();
    expect(screen.getByText(REPLAY_COPY.state[OTEL_REPLAY_STATE.WAITING])).toBeTruthy();
    expect(screen.getByText(REPLAY_COPY.state[OTEL_REPLAY_STATE.FAILED])).toBeTruthy();
    expect(screen.getByText(REPLAY_COPY.state[OTEL_REPLAY_STATE.COMPLETED])).toBeTruthy();
    expect(screen.getAllByText(REPLAY_COPY.batches(3, 1))).toHaveLength(ROWS.length);
    expect(screen.getByText('converter failed')).toBeTruthy();
    expect(screen.getAllByText(REPLAY_COPY.kind[OTEL_REPLAY_KIND.METRICS])).toHaveLength(2);
    expect(screen.getAllByText(REPLAY_COPY.kind[OTEL_REPLAY_KIND.LOGS])).toHaveLength(1);
  });

  it('requests the next server page when the page changes', async () => {
    otel.listReplays.mockResolvedValue({ replays: ROWS, count: 25 });
    renderWithTheme(<OtelReplays version={0} />);
    await screen.findByText(MULTI_DAY_RANGE);
    expect(otel.listReplays).toHaveBeenLastCalledWith({ page: 1, pageSize: 10 }, expect.anything());

    fireEvent.click(screen.getByTitle('2'));

    await waitFor(() =>
      expect(otel.listReplays).toHaveBeenLastCalledWith({ page: 2, pageSize: 10 }, expect.anything()),
    );
  });

  it('shows the empty state when nothing was requested', async () => {
    otel.listReplays.mockResolvedValue({ replays: [], count: 0 });
    renderWithTheme(<OtelReplays version={0} />);

    expect(await screen.findByText(REPLAY_COPY.empty.title)).toBeTruthy();
  });

  it('offers a retry when the list cannot be loaded', async () => {
    otel.listReplays.mockRejectedValueOnce(new Error('network error'));
    otel.listReplays.mockResolvedValueOnce({ replays: ROWS, count: ROWS.length });
    renderWithTheme(<OtelReplays version={0} />);

    expect(await screen.findByText(REPLAY_COPY.unavailable)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: COMMON_COPY.retry }));

    expect(await screen.findByText(MULTI_DAY_RANGE)).toBeTruthy();
    expect(otel.listReplays).toHaveBeenCalledTimes(2);
  });

  it('offers Cancel only on pending, waiting and processing rebuilds', async () => {
    const rows = [
      replay({
        id: 11,
        state: OTEL_REPLAY_STATE.PENDING,
        rangeStart: '2026-10-11T00:00:00Z',
        rangeEnd: '2026-10-12T00:00:00Z',
      }),
      replay({
        id: 12,
        state: OTEL_REPLAY_STATE.WAITING,
        rangeStart: '2026-10-12T00:00:00Z',
        rangeEnd: '2026-10-13T00:00:00Z',
      }),
      replay({
        id: 13,
        state: OTEL_REPLAY_STATE.PROCESSING,
        rangeStart: '2026-10-13T00:00:00Z',
        rangeEnd: '2026-10-14T00:00:00Z',
      }),
      replay({
        id: 14,
        state: OTEL_REPLAY_STATE.COMPLETED,
        rangeStart: '2026-10-14T00:00:00Z',
        rangeEnd: '2026-10-15T00:00:00Z',
      }),
      replay({
        id: 15,
        state: OTEL_REPLAY_STATE.FAILED,
        rangeStart: '2026-10-15T00:00:00Z',
        rangeEnd: '2026-10-16T00:00:00Z',
      }),
    ];
    otel.listReplays.mockResolvedValue({ replays: rows, count: rows.length });
    renderWithTheme(<OtelReplays version={0} />);
    await screen.findByText('2026-10-11');

    rows.forEach((row) => {
      const expected = CANCELLABLE_REPLAY_STATES.includes(row.state) ? 1 : 0;
      expect(screen.queryAllByRole('button', { name: cancelLabel(row) })).toHaveLength(expected);
    });
  });

  it('cancels a rebuild after confirming and refreshes the list', async () => {
    const target = replay({ id: 7 });
    const name = formatReplayName(target);
    otel.listReplays.mockResolvedValue({ replays: [target], count: 1 });
    otel.cancelReplay.mockResolvedValue({ ...target, state: OTEL_REPLAY_STATE.FAILED });
    renderWithTheme(<OtelReplays version={0} />);

    fireEvent.click(await screen.findByRole('button', { name: cancelLabel(target) }));
    expect(await screen.findByRole('dialog', { name: REPLAY_COPY.cancelConfirm.title(name) })).toBeTruthy();
    expect(screen.getByRole('button', { name: REPLAY_COPY.keepRebuild })).toBeTruthy();
    const listCalls = otel.listReplays.mock.calls.length;
    fireEvent.click(screen.getByRole('button', { name: REPLAY_COPY.cancelConfirm.confirm }));

    await waitFor(() => expect(otel.cancelReplay).toHaveBeenCalledWith(target.id));
    await waitFor(() => expect(message.success).toHaveBeenCalledWith(REPLAY_COPY.cancelled(name)));
    await waitFor(() => expect(otel.listReplays.mock.calls.length).toBeGreaterThan(listCalls));
  });

  it('keeps the confirm open with the mapped message when the rebuild already finished', async () => {
    const target = replay({ id: 8 });
    const name = formatReplayName(target);
    otel.listReplays.mockResolvedValue({ replays: [target], count: 1 });
    otel.cancelReplay.mockRejectedValue({
      response: { status: 409, data: { code: OTEL_ERROR_CODE.REPLAY_FINISHED, message: 'finished' } },
    });
    renderWithTheme(<OtelReplays version={0} />);

    fireEvent.click(await screen.findByRole('button', { name: cancelLabel(target) }));
    fireEvent.click(await screen.findByRole('button', { name: REPLAY_COPY.cancelConfirm.confirm }));

    await waitFor(() => expect(message.error).toHaveBeenCalledWith(REPLAY_COPY.errors.cancelFinished));
    expect(screen.getByRole('dialog', { name: REPLAY_COPY.cancelConfirm.title(name) })).toBeTruthy();
  });
});
