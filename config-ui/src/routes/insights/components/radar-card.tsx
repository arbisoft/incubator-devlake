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
import { Segmented } from 'antd';
import { useMemo, useState } from 'react';
import { useTheme } from 'styled-components';

import type { Axis } from '@/api/insights';
import { IconButton, SectionCard } from '@/ui';
import { EChart } from '@/ui/echart';

import { AXIS_STATUS, COPY, OVERLAY_VALUE } from '../constants';
import { useElementSize } from '../hooks/use-element-size';
import type { AxisStates, OverlayValue } from '../types';
import { countByStatus } from '../utils/axes';
import { toRadarAxes } from '../utils/radar-axes';

import { radarMode, RADAR_MODE } from './radar-geometry';
import { axisFromClick, buildRadarOption, radarDescription } from './radar-option';
import { RadarKeyboardList, RadarLegend, RadarTable } from './radar-parts';
import { CenterCaption, ChartFrame, PartialCaption, Scale, SideColumn, TableSlot, WideBody } from './radar-styled';

type RadarCardProps = {
  states: AxisStates;
  overlay: boolean;
  onOverlayChange: (overlay: boolean) => void;
  dormant: boolean;
  stacked: boolean;
  onOpenAxis: (axis: Axis) => void;
};

const OVERLAY_OPTIONS = [
  { label: COPY.radar.overlayOn, value: OVERLAY_VALUE.ON },
  { label: COPY.radar.overlayOff, value: OVERLAY_VALUE.OFF },
];

export const RadarCard = ({ states, overlay, onOverlayChange, dormant, stacked, onOpenAxis }: RadarCardProps) => {
  const theme = useTheme();
  const [tableView, setTableView] = useState(false);
  const [frameRef, size] = useElementSize();
  const { width } = size;
  const axes = useMemo(() => toRadarAxes(states), [states]);
  const { radar, radarCompact } = theme.layout.insightsChartHeight;
  const chartHeight = stacked ? radarCompact : Math.max(size.height, radar);
  const compact = width > 0 && width < theme.layout.insightsRadarCompactBreakpoint;
  const wide = radarMode(compact, !stacked) === RADAR_MODE.WIDE;
  const option = useMemo(
    () =>
      buildRadarOption({
        axes,
        overlay,
        compact,
        wide,
        dormant,
        size: { width, height: chartHeight },
        chart: theme.chart,
        colors: theme.colors,
        fontFamily: theme.typography.fontFamily,
      }),
    [axes, overlay, compact, wide, dormant, width, chartHeight, theme],
  );
  const events = useMemo(
    () => ({
      click: (params: unknown) => {
        const axis = axisFromClick(params, axes);
        if (axis) onOpenAxis(axis);
      },
    }),
    [axes, onOpenAxis],
  );
  const pending = countByStatus(states, AXIS_STATUS.PENDING);
  const loaded = countByStatus(states, AXIS_STATUS.READY);
  const partial = pending > 0 && loaded > 0 && <PartialCaption>{COPY.radar.partial(loaded)}</PartialCaption>;
  const chartFrame = (
    <ChartFrame ref={frameRef} $stacked={stacked}>
      <EChart option={option} height={chartHeight} ariaLabel={radarDescription(axes)} onEvents={events} />
      {pending === axes.length && <CenterCaption>{COPY.radar.scoring}</CenterCaption>}
    </ChartFrame>
  );
  const table = <RadarTable axes={axes} />;

  return (
    <SectionCard
      title={COPY.radar.title}
      description={COPY.radar.description}
      fill
      singleLineHead={!stacked}
      actions={
        <>
          <Segmented
            size="small"
            aria-label={COPY.radar.overlayLabel}
            options={OVERLAY_OPTIONS}
            value={overlay ? OVERLAY_VALUE.ON : OVERLAY_VALUE.OFF}
            onChange={(value: OverlayValue) => onOverlayChange(value === OVERLAY_VALUE.ON)}
          />
          <IconButton
            icon={<TableOutlined />}
            label={tableView ? COPY.radar.viewAsChart : COPY.radar.viewAsTable}
            onClick={() => setTableView((current) => !current)}
          />
        </>
      }
    >
      {stacked ? (
        <>
          {tableView ? table : chartFrame}
          <RadarKeyboardList axes={axes} onOpenAxis={onOpenAxis} />
          <RadarLegend overlay={overlay} />
          <Scale>{COPY.radar.scale}</Scale>
          {partial}
        </>
      ) : (
        <WideBody>
          {tableView ? <TableSlot>{table}</TableSlot> : chartFrame}
          <RadarKeyboardList axes={axes} onOpenAxis={onOpenAxis} />
          <SideColumn>
            <RadarLegend overlay={overlay} vertical />
            <Scale>{COPY.radar.scale}</Scale>
            {partial}
          </SideColumn>
        </WideBody>
      )}
    </SectionCard>
  );
};
