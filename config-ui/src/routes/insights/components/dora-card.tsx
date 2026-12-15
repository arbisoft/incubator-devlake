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

import { TableOutlined } from '@ant-design/icons';
import { Button, Skeleton } from 'antd';
import type { EChartsType } from 'echarts/core';
import { useEffect, useMemo, useState } from 'react';
import { useTheme } from 'styled-components';

import {
  EMPTY_STATE_SIZE,
  EmptyState,
  IconButton,
  SectionCard,
  STATUS_BADGE_VARIANT,
  STATUS_TONE,
  StatusBadge,
} from '@/ui';
import { EChart } from '@/ui/echart';

import { DORA_PANEL } from '../chart-constants';
import { BAND_LABEL, COPY } from '../constants';
import type { DoraControls } from '../hooks/use-dora-controls';
import { useElementSize } from '../hooks/use-element-size';
import type { LandingCharts } from '../hooks/use-landing-charts';
import type { AxisStates } from '../types';
import { isBusy } from '../utils/busy';
import { doraHealthKey, findHealthMetric } from '../utils/dora-metrics';
import { bandTone } from '../utils/tones';

import { periodAtPixel } from './dora-click';
import { buildDoraOption, chartHeightFor, frameMinHeight, panelIds, panelLayout } from './dora-option';
import { DoraKeyboardList, DoraTable, FailedPanel } from './dora-parts';
import { Dormant, Footer, Frame, OverlayText, OverlayTitle } from './dora-styled';
import { DoraToolbar } from './dora-toolbar';

const C = COPY.dora.card;

type DoraCardProps = {
  states: AxisStates;
  charts: LandingCharts;
  controls: DoraControls;
  dormant: boolean;
  stacked: boolean;
  onOpenPeriod: (period: string) => void;
};

type ClickEvent = { offsetX: number; offsetY: number };

const BandChip = ({ states, controls, dormant }: Pick<DoraCardProps, 'states' | 'controls' | 'dormant'>) => {
  if (dormant)
    return <StatusBadge tone={STATUS_TONE.NEUTRAL} label={C.suppressed} variant={STATUS_BADGE_VARIANT.CHIP} />;
  const band = findHealthMetric(states, doraHealthKey(controls.metric))?.current.band;
  return band ? (
    <StatusBadge tone={bandTone(band)} label={BAND_LABEL[band]} variant={STATUS_BADGE_VARIANT.CHIP} />
  ) : null;
};

export const DoraCard = ({ states, charts, controls, dormant, stacked, onOpenPeriod }: DoraCardProps) => {
  const theme = useTheme();
  const [tableView, setTableView] = useState(false);
  const [frameRef, size] = useElementSize();
  const [chart, setChart] = useState<EChartsType | null>(null);
  const { points, families, doraError, tokensError } = charts;
  const available = useMemo(
    () => ({ dora: charts.doraLoaded, tokens: charts.tokensLoaded }),
    [charts.doraLoaded, charts.tokensLoaded],
  );
  const failed = { dora: doraError !== undefined, tokens: tokensError !== undefined };
  const loading = !(available.dora || failed.dora) || !(available.tokens || failed.tokens);
  const height = chartHeightFor(
    stacked,
    size.height || theme.layout.insightsChartHeight.dora,
    theme.layout.insightsChartHeight.dora,
    controls.defects,
  );
  const ids = panelIds(controls.defects);

  const option = useMemo(
    () =>
      buildDoraOption({
        points,
        families,
        metric: controls.metric,
        tokenMode: controls.tokenMode,
        defects: controls.defects,
        height,
        available,
        chart: theme.chart,
        colors: theme.colors,
      }),
    [points, families, controls.metric, controls.tokenMode, controls.defects, height, available, theme],
  );

  const boxes = panelLayout(height, ids);
  const spanTop = boxes[0]?.top ?? 0;
  const last = boxes[boxes.length - 1];
  const spanBottom = last ? last.top + last.height : 0;

  useEffect(() => {
    // The chart may already be disposed when the card has swapped it for a skeleton or the table.
    if (!chart || chart.isDisposed()) return undefined;
    const zr = chart.getZr();
    const handler = ({ offsetX, offsetY }: ClickEvent) => {
      const span = { top: spanTop, bottom: spanBottom };
      const index = periodAtPixel(chart, [offsetX, offsetY], span, points.length);
      if (index !== undefined) onOpenPeriod(points[index].period.key);
    };
    zr.on('click', handler);
    return () => zr.off('click', handler);
  }, [chart, spanTop, spanBottom, points, onOpenPeriod]);

  const empty = available.dora && available.tokens && !charts.hasRows;
  const busy = isBusy(doraError) || isBusy(tokensError);
  let body: React.ReactNode;
  let chartShown = false;
  if (!charts.settled) body = <Skeleton active />;
  else if (dormant) {
    body = (
      <Dormant $height={height}>
        <StatusBadge tone={STATUS_TONE.ERROR} label={C.dormantChip} variant={STATUS_BADGE_VARIANT.CHIP} />
        <OverlayTitle>{C.dormantTitle}</OverlayTitle>
        <OverlayText>{C.dormantText}</OverlayText>
      </Dormant>
    );
  } else if (loading) body = <Skeleton active />;
  else if (failed.dora && failed.tokens) {
    body = (
      <EmptyState
        size={EMPTY_STATE_SIZE.SECTION}
        title={C.failedChart}
        description={busy ? C.busy : undefined}
        action={
          <Button
            onClick={() => {
              charts.retryDora();
              charts.retryTokens();
            }}
          >
            {C.retry}
          </Button>
        }
      />
    );
  } else if (empty) body = <EmptyState size={EMPTY_STATE_SIZE.SECTION} title={C.empty} />;
  else if (tableView)
    body = <DoraTable points={points} families={families} metric={controls.metric} available={available} />;
  else {
    chartShown = true;
    body = (
      <>
        <EChart option={option} height={height} ariaLabel={C.chartLabel} onReady={setChart} />
        {boxes
          .filter(({ id }) => (id === DORA_PANEL.TOKENS ? failed.tokens : failed.dora))
          .map(({ id, top, height: boxHeight }) => (
            <FailedPanel
              key={id}
              top={top}
              height={boxHeight}
              busy={busy}
              onRetry={id === DORA_PANEL.TOKENS ? charts.retryTokens : charts.retryDora}
            />
          ))}
        <DoraKeyboardList points={points} onOpenPeriod={onOpenPeriod} />
      </>
    );
  }

  return (
    <SectionCard
      title={C.title}
      fill
      singleLineHead
      titleAdornment={<BandChip states={states} controls={controls} dormant={dormant} />}
      actions={
        <IconButton
          icon={<TableOutlined />}
          label={tableView ? C.viewAsChart : C.viewAsTable}
          onClick={() => setTableView((current) => !current)}
        />
      }
    >
      <DoraToolbar controls={controls} />
      <Frame ref={frameRef} $stacked={stacked} $minHeight={frameMinHeight(stacked, controls.defects)}>
        {body}
      </Frame>
      {(chartShown || !charts.settled) && <Footer>{charts.settled ? C.caption : C.waiting}</Footer>}
    </SectionCard>
  );
};
