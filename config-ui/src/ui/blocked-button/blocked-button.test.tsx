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

import { BlockedButton } from './blocked-button';
import type { BlockedButtonProps } from './types';

const REASON = 'Choose a project first.';

const setup = (props: Partial<BlockedButtonProps> = {}) => {
  const onClick = vi.fn();
  renderWithTheme(
    <BlockedButton isBlocked={false} onClick={onClick} {...props}>
      Save
    </BlockedButton>,
  );
  return { onClick, button: screen.getByRole<HTMLButtonElement>('button', { name: 'Save' }) };
};

describe('BlockedButton', () => {
  it('calls back while it is not blocked', () => {
    const { button, onClick } = setup();

    fireEvent.click(button);

    expect(button.getAttribute('aria-disabled')).toBeNull();
    expect(onClick).toHaveBeenCalledOnce();
  });

  it('ignores clicks and says why on focus while it is blocked, even when it is disabled too', async () => {
    const { button, onClick } = setup({ isBlocked: true, disabled: true, tooltip: REASON });

    fireEvent.click(button);
    fireEvent.focus(button);

    expect(onClick).not.toHaveBeenCalled();
    expect(button.disabled).toBe(false);
    expect((await screen.findByRole('tooltip')).textContent).toBe(REASON);
  });

  it('is disabled natively when it is only disabled', () => {
    expect(setup({ disabled: true }).button.disabled).toBe(true);
  });
});
