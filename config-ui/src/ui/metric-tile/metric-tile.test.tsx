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

import { METRIC_TILE_LABEL_VARIANT, METRIC_TILE_TONE, METRIC_TILE_VALUE_VARIANT } from './constants';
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

  it('colours only the value text for the danger value tone', () => {
    const { colors } = getTheme('light');
    renderWithTheme(<MetricTile label="Escaped" value="2.9" valueTone="danger" bordered />);
    expect(getComputedStyle(screen.getByText('2.9')).color).toBe(normaliseColor(colors.errorActive));
    expect(getComputedStyle(screen.getByText('Escaped')).color).not.toBe(normaliseColor(colors.errorActive));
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

  it('reserves room at the end of the label only when the hover hint is shown', () => {
    const { layout } = getTheme('light');
    renderWithTheme(
      <>
        <MetricTile label="With hint" value={1} hoverHint="Drill down" onClick={vi.fn()} />
        <MetricTile label="No hint" value={2} />
      </>,
    );
    expect(getComputedStyle(screen.getByText('With hint')).paddingInlineEnd).toBe(`${layout.metricTileHintReserve}px`);
    expect(getComputedStyle(screen.getByText('No hint')).paddingInlineEnd).toBe('0px');
  });

  it('draws a stripe in the tone colour', () => {
    const { colors } = getTheme('light');
    renderWithTheme(<MetricTile label="Late" value={2} stripeTone={METRIC_TILE_TONE.DANGER} />);
    const stripe = screen.getByText('Late').parentElement?.querySelector('[aria-hidden]') as HTMLElement;
    expect(getComputedStyle(stripe).backgroundColor).toBe(normaliseColor(colors.error));
  });

  it('draws a success stripe in the success colour and none without a stripe tone', () => {
    const { colors } = getTheme('light');
    renderWithTheme(
      <>
        <MetricTile label="Healthy" value={90} stripeTone={METRIC_TILE_TONE.SUCCESS} />
        <MetricTile label="Plain" value={1} />
      </>,
    );
    const stripe = screen.getByText('Healthy').parentElement?.querySelector('[aria-hidden]') as HTMLElement;
    expect(getComputedStyle(stripe).backgroundColor).toBe(normaliseColor(colors.success));
    expect(screen.getByText('Plain').parentElement?.querySelector('[aria-hidden]')).toBeNull();
  });

  it('sets the label and value type styles from the variants', () => {
    const { typography } = getTheme('light');
    renderWithTheme(
      <>
        <MetricTile label="Overline" value="A" labelVariant={METRIC_TILE_LABEL_VARIANT.OVERLINE} />
        <MetricTile label="Figure" value="B" valueVariant={METRIC_TILE_VALUE_VARIANT.FIGURE} />
        <MetricTile label="Plain" value="C" />
      </>,
    );
    expect(getComputedStyle(screen.getByText('Overline')).fontSize).toBe(`${typography.scale.overline.fontSize}px`);
    expect(getComputedStyle(screen.getByText('Plain')).fontSize).toBe(`${typography.scale.caption.fontSize}px`);
    expect(getComputedStyle(screen.getByText('B')).fontSize).toBe(`${typography.scale.figure.fontSize}px`);
    expect(getComputedStyle(screen.getByText('C')).fontSize).toBe(`${typography.scale.display.fontSize}px`);
  });
});
