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

import {
  CERTIFICATE_COPY,
  CERTIFICATE_SIZE,
  COLORS,
  ELLIPSIS,
  FALLBACK_FILE_STEM,
  FILE_EXTENSION,
  FIRST_PRINTABLE_CODE,
  FONT_FAMILY,
  FONT_STYLE,
  FONT_WEIGHT,
  LAYOUT,
  TEXT_ALIGN,
  UNSAFE_FILE_CHARS,
  URL_SCHEME,
} from './constants';
import type { CertificateContent, FontSpec, MeasureText, TextLine } from './types';

const BOLD_NORMAL = { style: FONT_STYLE.NORMAL, weight: FONT_WEIGHT.BOLD } as const;
const REGULAR_NORMAL = { style: FONT_STYLE.NORMAL, weight: FONT_WEIGHT.REGULAR } as const;
const REGULAR_ITALIC = { style: FONT_STYLE.ITALIC, weight: FONT_WEIGHT.REGULAR } as const;

export const toFont = ({ style, weight, size }: FontSpec) => `${style} ${weight} ${size}px "${FONT_FAMILY}"`;

// The fonts the certificate draws with, so they can be loaded before drawing.
export const CERTIFICATE_FONTS = [BOLD_NORMAL, REGULAR_NORMAL, REGULAR_ITALIC].map((spec) =>
  toFont({ ...spec, size: LAYOUT.hasAchieved.size }),
);

// trimEdges removes the given characters from both ends of the text.
const trimEdges = (text: string, chars: string, ends: 'both' | 'end' = 'both') => {
  let start = 0;
  let end = text.length;
  while (ends === 'both' && start < end && chars.includes(text[start])) start += 1;
  while (end > start && chars.includes(text[end - 1])) end -= 1;
  return text.slice(start, end);
};

// certificateFileName is "<project>-level-<n>.png" with characters a file name can't hold replaced by "-".
export const certificateFileName = (projectName: string, level: number) => {
  const printable = [...projectName].filter((char) => char.charCodeAt(0) >= FIRST_PRINTABLE_CODE).join('');
  const stem = trimEdges(printable.replace(UNSAFE_FILE_CHARS, '-').replace(/[\s-]+/g, '-'), '-.') || FALLBACK_FILE_STEM;
  return `${stem}-level-${level}${FILE_EXTENSION}`;
};

// publicUrlLabel is the address without its http(s):// scheme and trailing slashes.
export const publicUrlLabel = (url: string) => trimEdges(url.trim().replace(URL_SCHEME, ''), '/', 'end');

const truncate = (text: string, fits: (candidate: string) => boolean) => {
  let end = text.length;
  while (end > 0 && !fits(text.slice(0, end) + ELLIPSIS)) end -= 1;
  return text.slice(0, end) + ELLIPSIS;
};

type Fit = { text: string; size: number };

// fitText keeps text on one line within maxWidth: it shrinks the font from size down to minSize, and cuts the
// text with an ellipsis only when minSize is still too wide.
const fitText = (
  text: string,
  style: Pick<FontSpec, 'style' | 'weight'>,
  { size, minSize }: { size: number; minSize: number },
  maxWidth: number,
  measure: MeasureText,
): Fit => {
  const widthAt = (candidate: string, fontSize: number) => measure(candidate, toFont({ ...style, size: fontSize }));
  const fullWidth = widthAt(text, size);
  if (fullWidth <= maxWidth) return { text, size };
  let fitted = Math.max(minSize, Math.floor((size * maxWidth) / fullWidth));
  while (fitted > minSize && widthAt(text, fitted) > maxWidth) fitted -= 1;
  if (widthAt(text, fitted) <= maxWidth) return { text, size: fitted };
  return { text: truncate(text, (candidate) => widthAt(candidate, minSize) <= maxWidth), size: minSize };
};

// buildCertificate lays the certificate out as text lines. The level number is fitted first, to the room right
// of "Level"; the project name then takes the room left of the number, so the two never meet. A blank product
// name or address leaves its line off.
export const buildCertificate = (content: CertificateContent, measure: MeasureText): TextLine[] => {
  const { width } = CERTIFICATE_SIZE;
  const { marginLeft, marginRight, levelGap, nameGap } = LAYOUT;
  const rightEdge = width - marginRight;
  const fullWidth = rightEdge - marginLeft;

  const levelWord = { ...BOLD_NORMAL, text: CERTIFICATE_COPY.level, size: LAYOUT.level.size };
  const levelWidth = measure(levelWord.text, toFont(levelWord));
  const number = fitText(
    String(content.level),
    BOLD_NORMAL,
    LAYOUT.levelNumber,
    rightEdge - (marginLeft + levelWidth + levelGap),
    measure,
  );
  const numberWidth = measure(number.text, toFont({ ...BOLD_NORMAL, size: number.size }));
  const name = fitText(
    content.projectName,
    REGULAR_NORMAL,
    LAYOUT.projectName,
    rightEdge - numberWidth - nameGap - marginLeft,
    measure,
  );

  const line = (
    text: string,
    spec: Pick<FontSpec, 'style' | 'weight'> & { size: number },
    color: string,
    y: number,
    align: TextLine['align'] = TEXT_ALIGN.LEFT,
  ): TextLine => ({ text, font: toFont(spec), color, align, x: align === TEXT_ALIGN.LEFT ? marginLeft : rightEdge, y });

  const lines: TextLine[] = [];
  const productName = content.productName.trim();
  if (productName) {
    const fit = fitText(productName, BOLD_NORMAL, LAYOUT.productName, fullWidth, measure);
    lines.push(line(fit.text, { ...BOLD_NORMAL, size: fit.size }, COLORS.text, LAYOUT.productName.baseline));
  }
  lines.push(
    line(name.text, { ...REGULAR_NORMAL, size: name.size }, COLORS.text, LAYOUT.projectName.baseline),
    line(
      CERTIFICATE_COPY.hasAchieved,
      { ...REGULAR_NORMAL, size: LAYOUT.hasAchieved.size },
      COLORS.text,
      LAYOUT.hasAchieved.baseline,
    ),
    line(levelWord.text, levelWord, COLORS.accent, LAYOUT.level.baseline),
    line(number.text, { ...BOLD_NORMAL, size: number.size }, COLORS.accent, LAYOUT.level.baseline, TEXT_ALIGN.RIGHT),
  );
  const address = publicUrlLabel(content.publicUrl);
  if (address) {
    const fit = fitText(address, REGULAR_ITALIC, LAYOUT.publicUrl, fullWidth, measure);
    lines.push(line(fit.text, { ...REGULAR_ITALIC, size: fit.size }, COLORS.text, LAYOUT.publicUrl.baseline));
  }
  return lines;
};
