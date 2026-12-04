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

import { CERTIFICATE_SIZE, COLORS, LAYOUT } from './constants';
import { drawCertificate } from './draw';
import type { CertificateContext } from './types';

type Call = { op: 'fillRect' | 'fillText'; args: unknown[]; fillStyle: unknown; font: string };

// A recording context: measureText gives each character a width of ten pixels.
const recordingContext = () => {
  const calls: Call[] = [];
  const ctx = {
    font: '',
    fillStyle: '' as CanvasFillStrokeStyles['fillStyle'],
    textAlign: 'left' as CanvasTextAlign,
    textBaseline: 'alphabetic' as CanvasTextBaseline,
    measureText: (text: string) => ({ width: text.length * 10 }) as TextMetrics,
    fillRect: (...args: unknown[]) => calls.push({ op: 'fillRect', args, fillStyle: ctx.fillStyle, font: ctx.font }),
    fillText: (...args: unknown[]) => calls.push({ op: 'fillText', args, fillStyle: ctx.fillStyle, font: ctx.font }),
  };
  return { ctx: ctx as unknown as CertificateContext, calls };
};

describe('drawCertificate', () => {
  it('paints the border, then the blue background inside it, then the text', () => {
    const { ctx, calls } = recordingContext();

    drawCertificate(ctx, {
      productName: 'Acme',
      publicUrl: 'https://devlake.example.com',
      projectName: 'alpha',
      level: 2,
    });

    const { width, height } = CERTIFICATE_SIZE;
    expect(calls[0]).toMatchObject({ op: 'fillRect', args: [0, 0, width, height], fillStyle: COLORS.border });
    expect(calls[1]).toMatchObject({
      op: 'fillRect',
      args: [LAYOUT.borderWidth, LAYOUT.borderWidth, width - 2 * LAYOUT.borderWidth, height - 2 * LAYOUT.borderWidth],
      fillStyle: COLORS.background,
    });
    const texts = calls.filter((call) => call.op === 'fillText');
    expect(texts.map((call) => call.args[0])).toEqual([
      'Acme',
      'alpha',
      'has achieved',
      'Level',
      '2',
      'devlake.example.com',
    ]);
    expect(texts.every((call) => call.font.includes('Open Sans'))).toBe(true);
    expect(texts[4].fillStyle).toBe(COLORS.accent);
    expect(ctx.textBaseline).toBe('alphabetic');
  });

  it('leaves out the lines without content', () => {
    const { ctx, calls } = recordingContext();

    drawCertificate(ctx, { productName: '', publicUrl: '', projectName: 'alpha', level: 1 });

    expect(calls.filter((call) => call.op === 'fillText').map((call) => call.args[0])).toEqual([
      'alpha',
      'has achieved',
      'Level',
      '1',
    ]);
  });
});
