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

import { Button } from 'antd';

import { COPY } from '../../constants';
import type { ChartAvailability, DrawerFrame } from '../../types';
import type { PeriodPoint } from '../../utils/dora-series';
import { periodTitle } from '../../utils/period-labels';
import { FooterBar, Stack } from '../styled';

import { PeriodMix } from './period-mix';
import { PeriodPrs } from './period-prs';
import { PeriodTiles } from './period-tiles';

const P = COPY.dora.period;

type PeriodFrameInput = {
  project: string;
  points: PeriodPoint[];
  available: ChartAvailability;
  period: string;
  onOpenPeriod: (period: string) => void;
  onOpenDora: () => void;
};

export const periodFrame = ({
  project,
  points,
  available,
  period,
  onOpenPeriod,
  onOpenDora,
}: PeriodFrameInput): DrawerFrame => {
  const index = points.findIndex((point) => point.period.key === period);
  const point = points[index];
  const step = (offset: number) => () => onOpenPeriod(points[index + offset].period.key);
  return {
    title: point ? periodTitle(point.period) : '',
    eyebrow: P.eyebrow(project),
    extra: (
      <>
        <Button disabled={index <= 0} onClick={step(-1)}>
          {P.previous}
        </Button>
        <Button disabled={index < 0 || index >= points.length - 1} onClick={step(1)}>
          {P.next}
        </Button>
      </>
    ),
    footer: (
      <FooterBar>
        <Button onClick={onOpenDora}>{P.inspect}</Button>
      </FooterBar>
    ),
    body: point ? (
      <Stack key={point.period.key}>
        <PeriodTiles point={point} available={available} />
        <PeriodMix point={point} loaded={available.tokens} />
        <PeriodPrs
          project={project}
          period={point.period}
          fallbackTotal={available.dora ? point.prsMerged : undefined}
        />
      </Stack>
    ) : null,
  };
};
