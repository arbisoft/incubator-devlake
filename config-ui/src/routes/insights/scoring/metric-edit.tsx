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

import { Button, InputNumber, Switch } from 'antd';
import { useState } from 'react';

import { HEALTH_SETTING_KIND, type HealthMetricSetting, type HealthSettingKind } from '@/api/insights';

import { formatFixed } from '../utils/format';
import {
  buildMetricPatch,
  buildPatch,
  draftOf,
  hasKeys,
  validateMetricDraft,
  type MetricDraft,
} from '../utils/scoring';

import { EditFooter } from './edit-footer';
import { FieldRow } from './field-row';
import { ANCHOR_LEVELS, DEFAULT_SEPARATOR, SCORING_LIMITS, WEIGHT_DECIMALS } from './scoring-constants';
import { useScoringEdit } from './scoring-context';
import { SCORING_COPY } from './scoring-copy';
import { Form, NumberBox, Note } from './styled';

const METRIC_COPY = SCORING_COPY.metric;
const { weightMin, weightMax, weightStep, minNMin } = SCORING_LIMITS;

type MetricFormProps = { setting: HealthMetricSetting; onDone: () => void };

const MetricForm = ({ setting, onDone }: MetricFormProps) => {
  const [edits, setEdits] = useState<Partial<MetricDraft>>({});
  const draft = { ...draftOf(setting), ...edits };
  const change = (next: Partial<MetricDraft>) => setEdits((current) => ({ ...current, ...next }));
  const forget = (field: keyof MetricDraft) => setEdits(({ [field]: _dropped, ...rest }) => rest);
  const descriptive = setting.direction === 0;
  const problems = validateMetricDraft(draft, setting.direction);
  const patch = buildMetricPatch(setting, draft);
  const request = patch && buildPatch({ metrics: { [setting.key]: patch } });
  const reset = (kind: HealthSettingKind, what: keyof typeof METRIC_COPY.kinds) => ({
    kind,
    settingKey: setting.key,
    name: METRIC_COPY.name(METRIC_COPY.kinds[what], setting.label),
    onDone: () => forget(what),
  });
  const { defaults, overridden } = setting;

  return (
    <Form>
      <FieldRow
        label={METRIC_COPY.enabled}
        control={
          <Switch
            checked={draft.enabled}
            aria-label={METRIC_COPY.enabled}
            onChange={(enabled) => change({ enabled })}
          />
        }
        defaultText={defaults.enabled ? SCORING_COPY.on : SCORING_COPY.off}
        overridden={overridden.enabled}
        reset={reset(HEALTH_SETTING_KIND.METRIC_ENABLED, 'enabled')}
      />
      {descriptive ? (
        <Note>{METRIC_COPY.descriptive}</Note>
      ) : (
        <>
          <FieldRow
            label={METRIC_COPY.weight}
            control={
              <NumberBox>
                <InputNumber
                  aria-label={METRIC_COPY.weight}
                  min={weightMin}
                  max={weightMax}
                  step={weightStep}
                  value={draft.weight}
                  onChange={(weight) => change({ weight })}
                />
              </NumberBox>
            }
            defaultText={formatFixed(defaults.weight, WEIGHT_DECIMALS)}
            overridden={overridden.weight}
            reset={reset(HEALTH_SETTING_KIND.METRIC_WEIGHT, 'weight')}
            problem={problems.weight}
          />
          <FieldRow
            label={METRIC_COPY.anchors}
            control={ANCHOR_LEVELS.map((level, index) => (
              <NumberBox key={level}>
                <InputNumber
                  aria-label={METRIC_COPY.anchorLabels[level]}
                  value={draft.anchors[index]}
                  onChange={(value) =>
                    change({ anchors: draft.anchors.map((item, at) => (at === index ? value : item)) })
                  }
                />
              </NumberBox>
            ))}
            defaultText={defaults.anchors.join(DEFAULT_SEPARATOR)}
            overridden={overridden.anchors}
            reset={reset(HEALTH_SETTING_KIND.METRIC_ANCHORS, 'anchors')}
            problem={problems.anchors}
          />
        </>
      )}
      <FieldRow
        label={METRIC_COPY.minN}
        control={
          <NumberBox>
            <InputNumber
              aria-label={METRIC_COPY.minN}
              min={minNMin}
              precision={0}
              value={draft.minN}
              onChange={(minN) => change({ minN })}
            />
          </NumberBox>
        }
        defaultText={String(defaults.minN)}
        overridden={overridden.minN}
        reset={reset(HEALTH_SETTING_KIND.METRIC_MIN_N, 'minN')}
        problem={problems.minN}
      />
      <EditFooter request={request} valid={!hasKeys(problems)} onDone={onDone} />
    </Form>
  );
};

type MetricEditProps = { setting: HealthMetricSetting | undefined; editLabel?: string };

export const MetricEdit = ({ setting, editLabel }: MetricEditProps) => {
  const { canEdit } = useScoringEdit();
  const [editing, setEditing] = useState(false);
  if (!canEdit || !setting) return null;
  return editing ? (
    <MetricForm setting={setting} onDone={() => setEditing(false)} />
  ) : (
    <div>
      <Button size="small" aria-label={editLabel} onClick={() => setEditing(true)}>
        {SCORING_COPY.edit}
      </Button>
    </div>
  );
};
