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

type Point = [number, number];

// The slice of the ECharts instance the click lookup needs.
export type ClickTarget = {
  containPixel: (finder: { gridIndex: number }, value: Point) => boolean;
  convertFromPixel: (finder: { gridIndex: number }, value: Point) => number | number[] | null;
};

// The period index under a pixel: anywhere inside the plot counts, empty columns included.
export const periodAtPixel = (chart: ClickTarget, point: Point, periods: number): number | undefined => {
  if (!chart.containPixel({ gridIndex: 0 }, point)) return undefined;
  const converted = chart.convertFromPixel({ gridIndex: 0 }, point);
  const value = Array.isArray(converted) ? converted[0] : converted;
  if (value === null || value === undefined) return undefined;
  const index = Math.round(value);
  return index >= 0 && index < periods ? index : undefined;
};
