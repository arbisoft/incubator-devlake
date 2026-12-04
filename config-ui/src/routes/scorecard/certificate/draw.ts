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

import { CERTIFICATE_SIZE, COLORS, LAYOUT, TEXT_BASELINE } from './constants';
import { buildCertificate } from './layout';
import type { CertificateContent, CertificateContext } from './types';

// drawCertificate paints the certificate on ctx at CERTIFICATE_SIZE. The fonts must already be loaded, or the
// text is measured and drawn in a fallback font.
export const drawCertificate = (ctx: CertificateContext, content: CertificateContent) => {
  const { width, height } = CERTIFICATE_SIZE;
  const { borderWidth } = LAYOUT;
  ctx.fillStyle = COLORS.border;
  ctx.fillRect(0, 0, width, height);
  ctx.fillStyle = COLORS.background;
  ctx.fillRect(borderWidth, borderWidth, width - 2 * borderWidth, height - 2 * borderWidth);

  const lines = buildCertificate(content, (text, font) => {
    ctx.font = font;
    return ctx.measureText(text).width;
  });
  ctx.textBaseline = TEXT_BASELINE;
  for (const { text, font, color, align, x, y } of lines) {
    ctx.font = font;
    ctx.fillStyle = color;
    ctx.textAlign = align;
    ctx.fillText(text, x, y);
  }
};
