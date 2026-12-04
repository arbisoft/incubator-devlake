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

import { CERTIFICATE_SIZE, IMAGE_TYPE } from './constants';
import { drawCertificate } from './draw';
import { CERTIFICATE_FONTS, certificateFileName } from './layout';
import type { CertificateContent } from './types';

// Loads the bundled fonts, and fails when one is missing so the image is never drawn in a fallback font.
const loadFonts = async () => {
  await Promise.all(CERTIFICATE_FONTS.map((font) => document.fonts.load(font)));
  if (!CERTIFICATE_FONTS.every((font) => document.fonts.check(font))) {
    throw new Error('certificate fonts are not available');
  }
};

const renderCertificate = async (content: CertificateContent): Promise<Blob> => {
  await loadFonts();
  const canvas = document.createElement('canvas');
  canvas.width = CERTIFICATE_SIZE.width;
  canvas.height = CERTIFICATE_SIZE.height;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('canvas is not available');
  drawCertificate(ctx, content);
  return new Promise<Blob>((resolve, reject) =>
    canvas.toBlob(
      (blob) => (blob ? resolve(blob) : reject(new Error('the certificate could not be encoded'))),
      IMAGE_TYPE,
    ),
  );
};

// downloadCertificate draws the certificate in the browser and saves it as "<project>-level-<n>.png".
export const downloadCertificate = async (content: CertificateContent) => {
  const blob = await renderCertificate(content);
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = certificateFileName(content.projectName, content.level);
  link.click();
  URL.revokeObjectURL(url);
};
