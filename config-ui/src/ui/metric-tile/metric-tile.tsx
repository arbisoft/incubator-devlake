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

import { METRIC_TILE_LABEL_VARIANT, METRIC_TILE_TONE, METRIC_TILE_VALUE_VARIANT } from './constants';
import {
  Adornment,
  Detail,
  Hint,
  HoverHint,
  Label,
  Stripe,
  Tile,
  TileButton,
  Value,
  ValueRow,
  stripeColorKey,
} from './styled';
import type { MetricTileProps } from './types';

export const MetricTile = ({
  label,
  value,
  hint,
  tone = METRIC_TILE_TONE.DEFAULT,
  bordered = false,
  onClick,
  stripeTone,
  detail,
  adornment,
  hoverHint,
  labelVariant = METRIC_TILE_LABEL_VARIANT.DEFAULT,
  valueVariant = METRIC_TILE_VALUE_VARIANT.DEFAULT,
  valueTone,
}: MetricTileProps) => {
  const clickable = onClick !== undefined;
  const part = clickable ? 'span' : undefined;
  const valueNode = (
    <Value as={part} $tone={tone} $variant={valueVariant} $valueTone={valueTone} title={String(value)}>
      {value}
    </Value>
  );
  const content = (
    <>
      {stripeTone && <Stripe aria-hidden $color={stripeColorKey(stripeTone)} />}
      {hoverHint && (
        <HoverHint as={part} $tone={tone}>
          {hoverHint}
        </HoverHint>
      )}
      <Label as={part} $tone={tone} $variant={labelVariant} $reserveHint={Boolean(hoverHint)}>
        {label}
      </Label>
      {adornment ? (
        <ValueRow as={clickable ? 'span' : undefined} $tone={tone}>
          {valueNode}
          <Adornment as={part}>{adornment}</Adornment>
        </ValueRow>
      ) : (
        valueNode
      )}
      {detail && (
        <Detail as={part} $tone={tone}>
          {detail}
        </Detail>
      )}
      {hint && (
        <Hint as={part} $tone={tone}>
          {hint}
        </Hint>
      )}
    </>
  );
  const tileProps = { $tone: tone, $bordered: bordered };

  return clickable ? (
    <TileButton type="button" onClick={onClick} {...tileProps}>
      {content}
    </TileButton>
  ) : (
    <Tile {...tileProps}>{content}</Tile>
  );
};
