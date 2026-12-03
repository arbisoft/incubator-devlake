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

import type { FONT_STYLE, TEXT_ALIGN } from './constants';

export type CertificateContent = {
  productName: string;
  publicUrl: string;
  projectName: string;
  level: number;
};

export type FontSpec = {
  style: (typeof FONT_STYLE)[keyof typeof FONT_STYLE];
  weight: number;
  size: number;
};

// Measures the width in pixels that text takes in a CSS font shorthand.
export type MeasureText = (text: string, font: string) => number;

// One line of the certificate, ready to draw.
export type TextLine = {
  text: string;
  font: string;
  color: string;
  align: (typeof TEXT_ALIGN)[keyof typeof TEXT_ALIGN];
  x: number;
  y: number;
};

// The drawing calls the certificate needs, which CanvasRenderingContext2D satisfies.
export type CertificateContext = Pick<
  CanvasRenderingContext2D,
  'font' | 'fillStyle' | 'textAlign' | 'textBaseline' | 'fillText' | 'fillRect' | 'measureText'
>;
