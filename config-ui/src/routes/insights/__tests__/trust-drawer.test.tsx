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

import { fireEvent, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { PART_STATE } from '@/api/insights';
import { formatRelativeTime } from '@/ui';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { AXIS_STATUS, LIVENESS_COPY } from '../constants';
import { TrustDrawer } from '../drawers/trust/trust-drawer';
import { trustFrame } from '../drawers/trust/trust-frame';
import { TRUST_TAB } from '../trust-constants';
import { TRUST_COPY } from '../trust-copy';
import type { AxisState, TrustState } from '../types';

import { allReady, FAILED, metric, PENDING, period, ready, statesOf } from './fixtures';
import { readyTrust, trustResponse } from './fixtures-trust';

const open = (trust: TrustState, states = allReady(), initialTab?: 'suppressed', onRetry = vi.fn()) =>
  renderWithTheme(<TrustDrawer trust={trust} states={states} initialTab={initialTab} onRetry={onRetry} />);

const rowsOf = (name: string) => within(screen.getByRole('table', { name }));

describe('TrustDrawer footer', () => {
  it('names the days the response covers', () => {
    const { window, computedAt } = trustResponse();
    const frame = trustFrame({ project: 'Demo', trust: readyTrust(), states: allReady(), onRetry: vi.fn() });
    renderWithTheme(<>{frame.footer}</>);
    expect(screen.getByText(TRUST_COPY.footerComputed(window.days, formatRelativeTime(computedAt)))).toBeTruthy();
  });
});

describe('TrustDrawer liveness tab', () => {
  it('shows the liveness banner, six volumes and the check table with failing checks first', () => {
    open(readyTrust());
    expect(screen.getByText(LIVENESS_COPY.active.tag)).toBeTruthy();
    expect(screen.getByText(LIVENESS_COPY.active.text)).toBeTruthy();
    Object.values(TRUST_COPY.volumes).forEach((label) => expect(screen.getByText(label)).toBeTruthy());
    const rows = rowsOf(TRUST_COPY.checksLabel).getAllByRole('row').slice(1);
    expect(rows).toHaveLength(4);
    expect(rows[0].textContent).toContain('PR to deployment link');
    expect(rows[0].textContent).toContain('62% of 40 PRs linked');
    expect(rows[0].textContent).toContain('Partial');
    expect(rows[1].textContent).toContain('Sonar analysis freshness');
    expect(rows[1].textContent).toContain('none found');
    expect(rows[1].textContent).toContain('Dead');
    expect(rows[2].textContent).toContain('Git commits freshness');
    expect(rowsOf(TRUST_COPY.checksLabel).getByText('Not expected')).toBeTruthy();
  });

  it('shows the attribution basis and the branch protection tiles', () => {
    open(readyTrust());
    expect(screen.getByText('800 of 1,000 attributed prompts')).toBeTruthy();
    expect(screen.getByText('20%')).toBeTruthy();
    expect(screen.getByText(TRUST_COPY.attribution.byConnectionDetail)).toBeTruthy();
    expect(screen.getByText('1,100 of 1,500 prompts')).toBeTruthy();
    expect(screen.getByText('20% of 40 merged PRs')).toBeTruthy();
    expect(screen.getByText('1.4')).toBeTruthy();
  });

  it('replaces only the failing parts with a notice, and shows the admin message in a code block', () => {
    const data = trustResponse({
      checks: { passing: 0, total: 0, rows: [], partState: PART_STATE.TIMED_OUT },
      attribution: {
        ...trustResponse().attribution,
        partState: PART_STATE.ERROR,
        error: 'Error 1054: unknown column',
      },
    });
    open(readyTrust(data));
    expect(screen.getByText(TRUST_COPY.partTimedOut)).toBeTruthy();
    expect(screen.getByText(TRUST_COPY.partError)).toBeTruthy();
    expect(screen.getByText('Error 1054: unknown column')).toBeTruthy();
    expect(screen.queryByRole('table', { name: TRUST_COPY.checksLabel })).toBeNull();
    expect(screen.getByText(LIVENESS_COPY.active.tag)).toBeTruthy();
    expect(screen.getByText(TRUST_COPY.protection.directPushes)).toBeTruthy();
  });

  it('shows a notice without a code block when the part has no message', () => {
    const data = trustResponse({ protection: { ...trustResponse().protection, partState: PART_STATE.ERROR } });
    open(readyTrust(data));
    expect(screen.getByText(TRUST_COPY.partError)).toBeTruthy();
    expect(screen.queryByRole('region', { name: /code/i })).toBeNull();
  });

  it('offers a retry when the whole request failed', () => {
    const onRetry = vi.fn();
    open({ status: AXIS_STATUS.FAILED, error: new Error('x') }, allReady(), undefined, onRetry);
    expect(screen.getByText(TRUST_COPY.failed.title)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: TRUST_COPY.failed.retry }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('shows a skeleton while the request is pending', () => {
    const { container } = open({ status: AXIS_STATUS.PENDING });
    expect(container.querySelector('.ant-skeleton')).toBeTruthy();
  });
});

describe('TrustDrawer suppressed tab', () => {
  const gated = metric({
    key: 'ai_pr_share',
    label: 'AI PR share',
    current: period({ value: null, score: null, gate: { type: 'insufficient', reason: 'Fewer than 10 PRs' } }),
  });

  it('lists the metrics that are not scoring, with the intro count', () => {
    const states = statesOf((key) => (key === 'ai_leverage' ? ready(key, { metrics: [gated] }) : ready(key)));
    open(readyTrust(), states, TRUST_TAB.SUPPRESSED);
    expect(screen.getByText(TRUST_COPY.suppressed.intro(1, 8))).toBeTruthy();
    const table = rowsOf(TRUST_COPY.suppressed.tableLabel);
    expect(table.getByText('AI PR share')).toBeTruthy();
    expect(table.queryByText('ai_pr_share')).toBeNull();
    expect(table.getByText('Insufficient')).toBeTruthy();
    expect(table.getByText('Fewer than 10 PRs')).toBeTruthy();
  });

  it('says every metric is scoring when none is gated', () => {
    open(readyTrust(), allReady(), TRUST_TAB.SUPPRESSED);
    expect(screen.getByText(TRUST_COPY.suppressed.none)).toBeTruthy();
  });

  it('says the failed axes are missing instead of claiming every metric scores', () => {
    open(
      readyTrust(),
      statesOf(() => FAILED),
      TRUST_TAB.SUPPRESSED,
    );
    expect(screen.getByText(TRUST_COPY.suppressed.failed(8))).toBeTruthy();
    expect(screen.queryByText(TRUST_COPY.suppressed.none)).toBeNull();
  });

  it('says how many axes it is still waiting for, and works without the Data Trust request', () => {
    const outcome: Record<string, AxisState> = { flow: PENDING, quality: PENDING, stability: FAILED };
    const states = statesOf((key) => outcome[key] ?? ready(key));
    open({ status: AXIS_STATUS.FAILED, error: new Error('x') }, states, TRUST_TAB.SUPPRESSED);
    expect(screen.getByText(TRUST_COPY.suppressed.waiting(2))).toBeTruthy();
    expect(screen.queryByText(TRUST_COPY.suppressed.none)).toBeNull();
  });
});
