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

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { downloadCertificate } from './download';

const CONTENT = { productName: 'Acme', publicUrl: '', projectName: 'My Team', level: 1 };

type FontsStub = { load: ReturnType<typeof vi.fn>; check: ReturnType<typeof vi.fn> };

const stubDocumentFonts = (fonts: FontsStub) =>
  Object.defineProperty(document, 'fonts', { value: fonts, configurable: true });

const stubCanvas = (blob: Blob | null) => {
  const ctx = {
    measureText: () => ({ width: 10 }),
    fillRect: vi.fn(),
    fillText: vi.fn(),
  };
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(ctx as unknown as CanvasRenderingContext2D);
  vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation((callback) => callback(blob));
  return ctx;
};

describe('downloadCertificate', () => {
  let click: ReturnType<typeof vi.spyOn>;
  let downloads: string[];

  beforeEach(() => {
    downloads = [];
    click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      downloads.push(this.download);
    });
    URL.createObjectURL = vi.fn(() => 'blob:certificate');
    URL.revokeObjectURL = vi.fn();
  });

  afterEach(() => vi.restoreAllMocks());

  it('waits for the fonts, draws at the certificate size and saves a png named after the team', async () => {
    const order: string[] = [];
    stubDocumentFonts({
      load: vi.fn(async () => {
        order.push('fonts');
        return [];
      }),
      check: vi.fn(() => true),
    });
    const ctx = stubCanvas(new Blob(['png'], { type: 'image/png' }));
    ctx.fillRect.mockImplementation(() => order.push('draw'));

    await downloadCertificate(CONTENT);

    expect(order[0]).toBe('fonts');
    expect(order).toContain('draw');
    expect(downloads).toEqual(['My-Team-level-1.png']);
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:certificate');
    expect(click).toHaveBeenCalledTimes(1);
  });

  it('draws nothing and saves nothing when a font is not available', async () => {
    stubDocumentFonts({ load: vi.fn(async () => []), check: vi.fn(() => false) });
    const ctx = stubCanvas(new Blob(['png']));

    await expect(downloadCertificate(CONTENT)).rejects.toThrow();

    expect(ctx.fillRect).not.toHaveBeenCalled();
    expect(click).not.toHaveBeenCalled();
  });

  it('fails when the browser can not encode the image', async () => {
    stubDocumentFonts({ load: vi.fn(async () => []), check: vi.fn(() => true) });
    stubCanvas(null);

    await expect(downloadCertificate(CONTENT)).rejects.toThrow();

    expect(click).not.toHaveBeenCalled();
  });
});
