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

import { describe, expect, it } from 'vitest';

import { CERTIFICATE_SIZE, COLORS, ELLIPSIS, LAYOUT } from './constants';
import { buildCertificate, certificateFileName, publicUrlLabel, toFont } from './layout';
import type { CertificateContent, MeasureText } from './types';

// Every character is as wide as 0.6 of the font size, so text width is predictable.
const sizeOf = (font: string) => parseInt(font.split(' ').find((part) => part.endsWith('px')) ?? '', 10);
const measure: MeasureText = (text, font) => text.length * 0.6 * sizeOf(font);

const CONTENT: CertificateContent = {
  productName: 'Acme',
  publicUrl: 'https://devlake.example.com/',
  projectName: 'alpha',
  level: 1,
};

const lineWith = (lines: ReturnType<typeof buildCertificate>, text: string) => {
  const found = lines.find((line) => line.text === text);
  if (!found) throw new Error(`no line "${text}"`);
  return found;
};

describe('certificateFileName', () => {
  it.each([
    ['alpha', 1, 'alpha-level-1.png'],
    ['My Team / Core', 2, 'My-Team-Core-level-2.png'],
    ['a:b*c?d"e<f>g|h\\i', 1, 'a-b-c-d-e-f-g-h-i-level-1.png'],
    ['  .hidden.  ', 1, 'hidden-level-1.png'],
    ['tab\u0007name', 1, 'tabname-level-1.png'],
    ['///', 3, 'team-level-3.png'],
    ['', 1, 'team-level-1.png'],
  ])('names the file of %j at level %i %s', (project, level, expected) => {
    expect(certificateFileName(project, level)).toBe(expected);
  });
});

describe('publicUrlLabel', () => {
  it.each([
    ['https://devlake.example.com', 'devlake.example.com'],
    ['HTTP://devlake.example.com/', 'devlake.example.com'],
    ['https://devlake.example.com/app/', 'devlake.example.com/app'],
    ['  devlake.example.com  ', 'devlake.example.com'],
    ['', ''],
  ])('turns %j into %j', (url, expected) => {
    expect(publicUrlLabel(url)).toBe(expected);
  });
});

describe('buildCertificate', () => {
  it('lays out the five lines of the reference with the colours and sides of the reference', () => {
    const lines = buildCertificate(CONTENT, measure);

    expect(lines.map((line) => line.text)).toEqual([
      'Acme',
      'alpha',
      'has achieved',
      'Level',
      '1',
      'devlake.example.com',
    ]);
    expect(lineWith(lines, 'Acme')).toMatchObject({
      color: COLORS.text,
      align: 'left',
      font: toFont({ style: 'normal', weight: 700, size: 170 }),
    });
    expect(lineWith(lines, 'Level')).toMatchObject({ color: COLORS.accent, align: 'left', y: LAYOUT.level.baseline });
    expect(lineWith(lines, '1')).toMatchObject({
      color: COLORS.accent,
      align: 'right',
      x: CERTIFICATE_SIZE.width - LAYOUT.marginRight,
      y: LAYOUT.level.baseline,
    });
    expect(lineWith(lines, 'devlake.example.com').font).toContain('italic');
  });

  it('draws the level number much larger than the word Level', () => {
    const lines = buildCertificate(CONTENT, measure);

    expect(sizeOf(lineWith(lines, '1').font)).toBeGreaterThan(sizeOf(lineWith(lines, 'Level').font));
  });

  it.each([
    ['product name', { productName: '' }, 'Acme'],
    ['product name of only spaces', { productName: '   ' }, 'Acme'],
    ['address', { publicUrl: '' }, 'devlake.example.com'],
  ])('leaves the %s line off when it is empty', (_name, override, gone) => {
    const lines = buildCertificate({ ...CONTENT, ...override }, measure);

    expect(lines.map((line) => line.text)).not.toContain(gone);
    expect(lines.map((line) => line.text)).toContain('alpha');
  });

  it('shrinks a long project name so it never reaches the level number', () => {
    const lines = buildCertificate({ ...CONTENT, projectName: 'a-very-long-team-name-'.repeat(4) }, measure);

    const [, name] = lines;
    const number = lineWith(lines, '1');
    const nameRight = name.x + measure(name.text, name.font);
    const numberLeft = number.x - measure(number.text, number.font);
    expect(sizeOf(name.font)).toBeLessThan(LAYOUT.projectName.size);
    expect(nameRight).toBeLessThanOrEqual(numberLeft - LAYOUT.nameGap);
  });

  it('cuts a name that is too long even at the smallest size', () => {
    const lines = buildCertificate({ ...CONTENT, projectName: 'x'.repeat(400) }, measure);

    const [, name] = lines;
    expect(sizeOf(name.font)).toBe(LAYOUT.projectName.minSize);
    expect(name.text.endsWith(ELLIPSIS)).toBe(true);
    expect(measure(name.text, name.font)).toBeLessThan(CERTIFICATE_SIZE.width);
  });

  it('keeps a long product name and address inside the page', () => {
    const lines = buildCertificate(
      { ...CONTENT, productName: 'P'.repeat(80), publicUrl: 'https://' + 'u'.repeat(200) },
      measure,
    );

    for (const line of [lines[0], lines[lines.length - 1]]) {
      expect(line.x + measure(line.text, line.font)).toBeLessThanOrEqual(CERTIFICATE_SIZE.width - LAYOUT.marginRight);
    }
  });

  it('shrinks a many-digit level to the room right of the word Level', () => {
    const lines = buildCertificate({ ...CONTENT, level: 12 }, measure);

    const number = lineWith(lines, '12');
    const level = lineWith(lines, 'Level');
    expect(sizeOf(number.font)).toBeLessThan(LAYOUT.levelNumber.size);
    expect(number.x - measure('12', number.font)).toBeGreaterThanOrEqual(
      level.x + measure('Level', level.font) + LAYOUT.levelGap,
    );
  });
});
