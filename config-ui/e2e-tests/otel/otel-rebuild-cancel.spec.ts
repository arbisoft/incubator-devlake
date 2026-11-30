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

import { loginAsAdmin } from '../auth-helpers';
import { test, expect } from '../fixtures';
import { OTEL_REPLAY_KIND, REPLAY_COPY } from '../support/app-copy';
import {
  OtelRowMarks,
  deleteOtelReplayRows,
  otelAuditActionsAfter,
  otelReplayRequestsAfter,
  otelRowMarks,
} from '../support/db-otel';
import { requireEnv } from '../support/env';
import { OtelPage } from '../support/pages/otel';
import { OtelRebuildsTable, OtelReplayDialog } from '../support/pages/otel-rebuilds';

const today = new Date().toISOString().slice(0, 10);

test.describe.serial('Claude Code OTel data rebuild cancellation', () => {
  let marks: OtelRowMarks;

  test.beforeAll(() => {
    deleteOtelReplayRows({ pending: true });
  });

  test.beforeEach(async ({ context }) => {
    await loginAsAdmin(context);
    marks = otelRowMarks();
  });

  test.afterEach(() => {
    deleteOtelReplayRows({ after: marks });
  });

  test('cancelling a waiting rebuild marks it failed with the canceller and is audited', async ({ page }) => {
    const otel = new OtelPage(page);
    await otel.open();
    const replay = new OtelReplayDialog(page);
    const table = new OtelRebuildsTable(page);

    await replay.open();
    await replay.setRange(today, today);
    await replay.submit();
    await replay.confirm();
    await expect(otel.toast(REPLAY_COPY.queued(2, 0, true))).toBeVisible();

    const metricsRebuild = table.rowFor(today);
    await expect(metricsRebuild).toBeVisible();
    await expect(await table.stateOf(metricsRebuild)).toHaveText(REPLAY_COPY.state.waiting);
    const name = table.cancelName(today);
    await table.cancel(metricsRebuild);
    await expect(table.cancelConfirmDialog(name)).toBeVisible();
    await table.confirmCancel(name);

    await expect(otel.toast(REPLAY_COPY.cancelled(name))).toBeVisible();
    await expect(await table.stateOf(metricsRebuild)).toHaveText(REPLAY_COPY.state.failed);
    await expect(table.cancelButton(metricsRebuild)).toHaveCount(0);

    const adminEmail = requireEnv('E2E_ADMIN_EMAIL').E2E_ADMIN_EMAIL;
    const metrics = otelReplayRequestsAfter(marks.replayId).find(({ kind }) => kind === OTEL_REPLAY_KIND.METRICS);
    expect(metrics).toMatchObject({ status: 'failed', errorMessage: `Cancelled by ${adminEmail}.` });
    expect(otelAuditActionsAfter(marks.auditId)).toContain('replay_cancelled');
  });
});
