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
import { useState } from 'react';

import { HEALTH_SETTING_KIND, type Axis, type HealthAxisSetting } from '@/api/insights';

import { formatFixed } from '../utils/format';
import { axisWeightPatch, validateWeight } from '../utils/scoring';

import { EditFooter } from './edit-footer';
import { FieldRow } from './field-row';
import { SCORING_LIMITS, WEIGHT_DECIMALS } from './scoring-constants';
import { useScoringEdit } from './scoring-context';
import { SCORING_COPY } from './scoring-copy';
import { Controls, NumberBox, Note, PopoverBody } from './styled';

const A = SCORING_COPY.axisWeight;
const { weightMin, weightMax, weightStep } = SCORING_LIMITS;

type WeightFormProps = { setting: HealthAxisSetting; label: string; onDone: () => void };

const WeightForm = ({ setting, label, onDone }: WeightFormProps) => {
  const [value, setValue] = useState<number | null>(setting.weight);
  const problem = validateWeight(value);
  const request = axisWeightPatch(setting, value);
  return (
    <PopoverBody>
      <FieldRow
        label={A.field}
        control={
          <NumberBox>
            <InputNumber
              aria-label={A.field}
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
        reset={{ kind: HEALTH_SETTING_KIND.AXIS_WEIGHT, settingKey: setting.key, name: A.name(label) }}
        problem={problem}
      />
      <EditFooter request={request} valid={problem === undefined} onDone={onDone} />
    </PopoverBody>
  );
};

export const AxisWeightEdit = ({ axis, label }: { axis: Axis; label: string }) => {
  const { canEdit, settings } = useScoringEdit();
  const [open, setOpen] = useState(false);
  const setting = settings?.axes.find((item) => item.key === axis);
  if (!canEdit || !setting) return null;
  return (
    <Controls>
      <Note>{`w ${formatFixed(setting.weight, WEIGHT_DECIMALS)}`}</Note>
      <Popover
        open={open}
        trigger={[]}
        placement="bottomLeft"
        content={<WeightForm setting={setting} label={label} onDone={() => setOpen(false)} />}
      >
        <Button type="link" size="small" aria-label={A.editLabel(label)} onClick={() => setOpen((current) => !current)}>
          {SCORING_COPY.edit}
        </Button>
      </Popover>
    </Controls>
  );
};
