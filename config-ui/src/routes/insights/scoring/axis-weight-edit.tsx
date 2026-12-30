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

import { Button, InputNumber, Popover } from 'antd';
import { useEffect, useRef, useState, type ElementRef, type KeyboardEvent } from 'react';

import { HEALTH_SETTING_KIND, type Axis, type HealthAxisSetting } from '@/api/insights';

import { formatFixed } from '../utils/format';
import { axisWeightPatch, validateWeight } from '../utils/scoring';

import { EditFooter } from './edit-footer';
import { FieldRow } from './field-row';
import { SCORING_LIMITS, WEIGHT_DECIMALS } from './scoring-constants';
import { useScoringEdit } from './scoring-context';
import { SCORING_COPY } from './scoring-copy';
import { Controls, NumberBox, Note, PopoverBody } from './styled';

const AXIS_WEIGHT_COPY = SCORING_COPY.axisWeight;
const ESCAPE_KEY = 'Escape';
const { weightMin, weightMax, weightStep } = SCORING_LIMITS;

type WeightFormProps = { setting: HealthAxisSetting; label: string; onDone: () => void };

const WeightForm = ({ setting, label, onDone }: WeightFormProps) => {
  const [value, setValue] = useState<number | null>(setting.weight);
  const input = useRef<ElementRef<typeof InputNumber>>(null);
  useEffect(() => input.current?.focus(), []);
  const problem = validateWeight(value);
  const request = axisWeightPatch(setting, value);
  // Escape closes the popover only, not the drawer behind it.
  const closeOnEscape = (event: KeyboardEvent<HTMLElement>) => {
    if (event.key !== ESCAPE_KEY) return;
    event.stopPropagation();
    onDone();
  };
  return (
    <PopoverBody onKeyDown={closeOnEscape}>
      <FieldRow
        label={AXIS_WEIGHT_COPY.field}
        control={
          <NumberBox>
            <InputNumber
              ref={input}
              aria-label={AXIS_WEIGHT_COPY.field}
              min={weightMin}
              max={weightMax}
              step={weightStep}
              value={value}
              onChange={setValue}
            />
          </NumberBox>
        }
        defaultText={formatFixed(setting.defaultWeight, WEIGHT_DECIMALS)}
        overridden={setting.overridden}
        reset={{
          kind: HEALTH_SETTING_KIND.AXIS_WEIGHT,
          settingKey: setting.key,
          name: AXIS_WEIGHT_COPY.name(label),
          onDone,
        }}
        problem={problem}
      />
      <EditFooter request={request} valid={problem === undefined} onDone={onDone} />
    </PopoverBody>
  );
};

export const AxisWeightEdit = ({ axis, label }: { axis: Axis; label: string }) => {
  const { canEdit, settings } = useScoringEdit();
  const [open, setOpen] = useState(false);
  // The popover keeps its content while closed, so each opening remounts the form.
  const [opening, setOpening] = useState(0);
  const trigger = useRef<HTMLButtonElement>(null);
  const setting = settings?.axes.find((item) => item.key === axis);
  if (!canEdit || !setting) return null;
  // Closing from inside the popover hands focus back to its Edit button.
  const close = () => {
    setOpen(false);
    trigger.current?.focus();
  };
  return (
    <Controls>
      <Note>{AXIS_WEIGHT_COPY.caption(formatFixed(setting.weight, WEIGHT_DECIMALS))}</Note>
      <Popover
        open={open}
        trigger="click"
        onOpenChange={(next) => {
          setOpen(next);
          if (next) setOpening((count) => count + 1);
        }}
        getPopupContainer={(trigger) => trigger.parentElement ?? document.body}
        placement="bottomLeft"
        content={<WeightForm key={opening} setting={setting} label={label} onDone={close} />}
      >
        <Button ref={trigger} type="link" size="small" aria-label={AXIS_WEIGHT_COPY.editLabel(label)}>
          {SCORING_COPY.edit}
        </Button>
      </Popover>
    </Controls>
  );
};
