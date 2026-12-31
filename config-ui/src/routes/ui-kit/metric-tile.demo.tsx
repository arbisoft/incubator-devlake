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

import { useState } from 'react';

import { METRIC_TILE_LABEL_VARIANT, METRIC_TILE_TONE, METRIC_TILE_VALUE_VARIANT, MetricTile } from '@/ui';

import { COPY, SECTION } from './constants';
import { DemoCase, DemoSection } from './demo-section';
import { METRIC_LONG_VALUE, METRIC_TILE_DEMO, METRIC_TIME } from './fixtures';
import { BrandBackdrop, Framed, Narrow, TopRow } from './styled';

const { metricTile: text } = COPY;

export const MetricTileDemo = () => {
  const [clicked, setClicked] = useState(false);

  return (
    <DemoSection id={SECTION.METRIC_TILE} title={COPY.sections.metricTile}>
      <DemoCase label={COPY.cases.metricsBar}>
        <Framed>
          <TopRow>
            <MetricTile label={text.label} value={6} />
            <MetricTile label={text.failed} value={1} hint={text.hint} />
            <MetricTile {...METRIC_TIME} />
          </TopRow>
        </Framed>
      </DemoCase>
      <DemoCase label={COPY.cases.metricTones}>
        <TopRow>
          <MetricTile label={text.label} value={6} bordered />
          <MetricTile label={text.warning} value={text.warningValue} tone={METRIC_TILE_TONE.WARNING} bordered />
          <MetricTile label={text.failed} value={5} tone={METRIC_TILE_TONE.DANGER} bordered />
        </TopRow>
      </DemoCase>
      <DemoCase label={METRIC_TILE_DEMO.cases.clickable}>
        <TopRow>
          <MetricTile
            label={METRIC_TILE_DEMO.clickable}
            value={7}
            stripeTone={METRIC_TILE_TONE.DANGER}
            detail={METRIC_TILE_DEMO.detail}
            hoverHint={METRIC_TILE_DEMO.hoverHint}
            onClick={() => setClicked(true)}
          />
          <MetricTile
            label={METRIC_TILE_DEMO.striped}
            value={METRIC_TIME.value}
            stripeTone={METRIC_TILE_TONE.WARNING}
            bordered
            adornment={METRIC_TILE_DEMO.adornment}
          />
        </TopRow>
        {clicked && <span>{METRIC_TILE_DEMO.clicked}</span>}
      </DemoCase>
      <DemoCase label={METRIC_TILE_DEMO.cases.overlineFigure}>
        <TopRow>
          <MetricTile
            label={METRIC_TILE_DEMO.overline}
            value={METRIC_TILE_DEMO.figure}
            labelVariant={METRIC_TILE_LABEL_VARIANT.OVERLINE}
            valueVariant={METRIC_TILE_VALUE_VARIANT.FIGURE}
            stripeTone={METRIC_TILE_TONE.SUCCESS}
            detail={METRIC_TILE_DEMO.detail}
          />
        </TopRow>
      </DemoCase>
      <DemoCase label={METRIC_TILE_DEMO.cases.valueTone}>
        <TopRow>
          <MetricTile label={METRIC_TILE_DEMO.clickable} value={7} valueTone="danger" bordered />
        </TopRow>
      </DemoCase>
      <DemoCase label={COPY.cases.onBrand}>
        <BrandBackdrop>
          <MetricTile label={text.onBrandLabel} value={text.onBrandValue} tone={METRIC_TILE_TONE.ON_BRAND} />
        </BrandBackdrop>
      </DemoCase>
      <DemoCase label={COPY.cases.overflow}>
        <Narrow>
          <MetricTile label={text.longLabel} value={METRIC_LONG_VALUE} />
        </Narrow>
      </DemoCase>
    </DemoSection>
  );
};
