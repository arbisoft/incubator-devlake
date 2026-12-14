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

import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { renderWithTheme } from '@/ui/__tests__/render-with-theme';

import { SectionCard } from './section-card';

describe('SectionCard', () => {
  it('shows the title, description, actions and body', () => {
    renderWithTheme(
      <SectionCard title="Health" description="Scores" actions={<button type="button">Act</button>}>
        Body
      </SectionCard>,
    );
    expect(screen.getByRole('region', { name: 'Health' })).toBeTruthy();
    expect(screen.getByText('Scores').getAttribute('title')).toBeNull();
    expect(screen.getByRole('button', { name: 'Act' })).toBeTruthy();
    expect(screen.getByText('Body')).toBeTruthy();
  });

  it('renders the title adornment next to the title', () => {
    renderWithTheme(
      <SectionCard title="Health" titleAdornment={<span>Chip</span>}>
        Body
      </SectionCard>,
    );
    expect(screen.getByText('Chip').parentElement?.parentElement).toBe(screen.getByText('Health').parentElement);
  });

  it('puts the full description in a title attribute on a single-line head', () => {
    renderWithTheme(
      <SectionCard title="Health" description="A long description" singleLineHead>
        Body
      </SectionCard>,
    );
    const description = screen.getByText('A long description');
    expect(description.getAttribute('title')).toBe('A long description');
    expect(getComputedStyle(description).whiteSpace).toBe('nowrap');
  });

  it('turns the body into a growing column when it fills', () => {
    renderWithTheme(
      <SectionCard title="Health" fill>
        Body
      </SectionCard>,
    );
    const body = screen.getByText('Body');
    expect(getComputedStyle(body).flexDirection).toBe('column');
    expect(getComputedStyle(body).flexGrow).toBe('1');
  });
});
