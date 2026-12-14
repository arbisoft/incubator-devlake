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

import { getTheme } from '@/theme/tokens';
import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { METRIC_TILE_TONE } from './constants';
import { MetricTile } from './metric-tile';

const normaliseColor = (value: string) => {
  const probe = document.createElement('span');
  probe.style.color = value;
  return probe.style.color;
};

describe('MetricTile', () => {
  it('shows its label, value and hint as a term and its descriptions', () => {
    renderWithTheme(<MetricTile label="Failed" value={3} hint="Last 7 days" />);
    expect(screen.getByText('Failed').tagName).toBe('DT');
    expect(screen.getByText('3').tagName).toBe('DD');
    expect(screen.getByText('Last 7 days')).toBeTruthy();
  });

  it('renders the on-brand tone with the same content', () => {
    renderWithTheme(<MetricTile label="DORA metrics" value="4" tone={METRIC_TILE_TONE.ON_BRAND} />);
    expect(screen.getByText('DORA metrics').tagName).toBe('DT');
    expect(screen.getByText('4').getAttribute('title')).toBe('4');
  });

  it('colours the value for the warning and danger tones', () => {
    const { colors } = getTheme('light');
    renderWithTheme(
      <>
        <MetricTile label="Backlog" value="6m" tone={METRIC_TILE_TONE.WARNING} bordered />
        <MetricTile label="Errors" value={5} tone={METRIC_TILE_TONE.DANGER} bordered />
        <MetricTile label="Pending" value={0} />
      </>,
    );
    expect(getComputedStyle(screen.getByText('6m')).color).toBe(normaliseColor(colors.warningText));
    expect(getComputedStyle(screen.getByText('5')).color).toBe(normaliseColor(colors.error));
    expect(getComputedStyle(screen.getByText('0')).color).toBe(normaliseColor(colors.text));
  });

  it('renders a button that calls onClick when the tile is clickable', () => {
    const onClick = vi.fn();
    renderWithTheme(<MetricTile label="Open PRs" value={7} onClick={onClick} />);
    const button = screen.getByRole('button', { name: /Open PRs/ });
    expect(button.getAttribute('type')).toBe('button');
    fireEvent.click(button);
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it('is not a button without onClick', () => {
    renderWithTheme(<MetricTile label="Open PRs" value={7} />);
    expect(screen.queryByRole('button')).toBeNull();
  });

  it('shows the detail line, the adornment and the hover hint', () => {
    renderWithTheme(
      <MetricTile
        label="Open PRs"
        value={7}
        detail="3 older"
        adornment="up 2"
        hoverHint="Drill down"
        hint="Last week"
      />,
    );
    expect(screen.getByText('3 older')).toBeTruthy();
    expect(screen.getByText('up 2')).toBeTruthy();
    expect(screen.getByText('Drill down')).toBeTruthy();
    expect(screen.getByText('Last week')).toBeTruthy();
  });

  it('draws a stripe in the tone colour', () => {
    const { colors } = getTheme('light');
    renderWithTheme(<MetricTile label="Late" value={2} stripeTone={METRIC_TILE_TONE.DANGER} />);
    const stripe = screen.getByText('Late').parentElement?.querySelector('[aria-hidden]') as HTMLElement;
    expect(getComputedStyle(stripe).backgroundColor).toBe(normaliseColor(colors.error));
  });
});
