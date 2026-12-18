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

import { useTheme } from 'styled-components';

import { EChart } from '@/ui/echart';

import { COPY, SECTION } from './constants';
import { DemoCase, DemoSection } from './demo-section';
import { ECHART_DEMO } from './fixtures';

const AXIS_X = { type: 'category' } as const;
const AXIS_Y = { type: 'value' } as const;

export const EChartDemo = () => {
  const { chart, layout } = useTheme();
  const lineOption = {
    xAxis: { ...AXIS_X, data: ECHART_DEMO.weeks },
    yAxis: AXIS_Y,
    series: [{ type: 'line', data: ECHART_DEMO.merged, color: chart.current }],
  };
  const barOption = {
    xAxis: { ...AXIS_X, data: ECHART_DEMO.models },
    yAxis: AXIS_Y,
    series: [{ type: 'bar', data: ECHART_DEMO.tokens, color: chart.models.total }],
  };

  return (
    <DemoSection id={SECTION.ECHART} title={COPY.sections.eChart}>
      <DemoCase label={ECHART_DEMO.line.label}>
        <EChart option={lineOption} height={layout.insightsChartHeight.trend} ariaLabel={ECHART_DEMO.line.aria} />
      </DemoCase>
      <DemoCase label={ECHART_DEMO.bar.label}>
        <EChart option={barOption} height={layout.insightsChartHeight.aiVs} ariaLabel={ECHART_DEMO.bar.aria} />
      </DemoCase>
    </DemoSection>
  );
};
