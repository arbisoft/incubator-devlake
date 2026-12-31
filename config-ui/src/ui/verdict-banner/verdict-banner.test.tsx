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
import { fireEvent, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { VERDICT_TONE } from './constants';
import { VerdictBanner } from './verdict-banner';

const TAG = 'Healthy';
const TEXT = 'Delivery is steady.';
const ACTION = 'View details';

describe('VerdictBanner', () => {
  it('shows the tag and text and runs the action on click', () => {
    const onClick = vi.fn();
    renderWithTheme(
      <VerdictBanner tone={VERDICT_TONE.SUCCESS} tag={TAG} action={{ label: ACTION, onClick }}>
        {TEXT}
      </VerdictBanner>,
    );
    expect(screen.getByText(TAG)).toBeTruthy();
    expect(screen.getByText(TEXT)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: ACTION }));
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it('has no button without an action', () => {
    renderWithTheme(
      <VerdictBanner tone={VERDICT_TONE.NEUTRAL} tag={TAG}>
        {TEXT}
      </VerdictBanner>,
    );
    expect(screen.queryByRole('button')).toBeNull();
  });

  it.each(Object.values(VERDICT_TONE))('marks the %s tone', (tone) => {
    renderWithTheme(
      <VerdictBanner tone={tone} tag={TAG}>
        {TEXT}
      </VerdictBanner>,
    );
    expect(screen.getByText(TEXT).parentElement?.getAttribute('data-tone')).toBe(tone);
  });
});
