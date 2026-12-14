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

import { useEffect, useRef, useState } from 'react';
import { useTheme } from 'styled-components';

import { buildChartTheme } from '@/theme/chart-theme';

import { CHART_THEME_PREFIX, REDUCED_MOTION_QUERY } from './constants';
import { echarts } from './registry';
import { Host } from './styled';
import type { EChartProps } from './types';

type Instance = ReturnType<typeof echarts.init>;

export const EChart = ({ option, height, ariaLabel, onEvents, onReady }: EChartProps) => {
  const theme = useTheme();
  const hostRef = useRef<HTMLDivElement>(null);
  const [chart, setChart] = useState<Instance | null>(null);

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return undefined;
    const themeName = `${CHART_THEME_PREFIX}${theme.mode}`;
    echarts.registerTheme(themeName, buildChartTheme(theme));
    const instance = echarts.init(host, themeName);
    const observer = new ResizeObserver(() => instance.resize());
    observer.observe(host);
    setChart(instance);
    return () => {
      observer.disconnect();
      instance.dispose();
    };
  }, [theme]);

  useEffect(() => {
    if (chart) onReady?.(chart);
  }, [chart, onReady]);

  useEffect(() => {
    if (!chart) return;
    const reduced = window.matchMedia(REDUCED_MOTION_QUERY).matches;
    chart.setOption(reduced ? { ...option, animation: false } : option, { notMerge: true });
  }, [chart, option]);

  useEffect(() => {
    if (!chart || !onEvents) return undefined;
    const bound = Object.entries(onEvents).flatMap(([name, handler]) => (handler ? [[name, handler] as const] : []));
    bound.forEach(([name, handler]) => chart.on(name, handler));
    return () => bound.forEach(([name, handler]) => chart.off(name, handler));
  }, [chart, onEvents]);

  return <Host ref={hostRef} $height={height} role="img" aria-label={ariaLabel} />;
};
