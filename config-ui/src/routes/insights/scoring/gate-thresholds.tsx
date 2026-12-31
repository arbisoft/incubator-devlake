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

import { Button, InputNumber } from 'antd';
import { useState } from 'react';

import { HEALTH_SETTING_KIND, type HealthGateThreshold } from '@/api/insights';

import { Heading, Section } from '../drawers/styled';
import { gatePatch, hasKeys, validateGate } from '../utils/scoring';

import { EditFooter } from './edit-footer';
import { FieldRow } from './field-row';
import { useScoringEdit } from './scoring-context';
import { SCORING_COPY } from './scoring-copy';
import { SettingsNotice } from './settings-notice';
import { Form, NumberBox, Note } from './styled';

const GATES_COPY = SCORING_COPY.gates;
const gateLabel = (key: string) => GATES_COPY.labels[key] ?? key;
const GATE_SEPARATOR = ' · ';

type GateFormProps = { gates: HealthGateThreshold[]; onDone: () => void };

const GateForm = ({ gates, onDone }: GateFormProps) => {
  const [edits, setEdits] = useState<Record<string, number | null>>({});
  const drafts = { ...Object.fromEntries(gates.map((gate) => [gate.key, gate.value])), ...edits };
  const forget = (key: string) => setEdits(({ [key]: _dropped, ...rest }) => rest);
  const problems = Object.fromEntries(
    gates.flatMap((gate) => {
      const problem = validateGate(drafts[gate.key], gate);
      return problem ? [[gate.key, problem]] : [];
    }),
  );
  const request = gatePatch(gates, drafts);
  return (
    <Form>
      {gates.map((gate) => (
        <FieldRow
          key={gate.key}
          label={`${gateLabel(gate.key)} (${GATES_COPY.range(gate.min, gate.max)})`}
          control={
            <NumberBox>
              <InputNumber
                aria-label={GATES_COPY.name(gateLabel(gate.key))}
                min={gate.min}
                max={gate.max}
                value={drafts[gate.key]}
                onChange={(value) => setEdits((current) => ({ ...current, [gate.key]: value }))}
              />
            </NumberBox>
          }
          defaultText={String(gate.default)}
          overridden={gate.overridden}
          reset={{
            kind: HEALTH_SETTING_KIND.GATE_THRESHOLD,
            settingKey: gate.key,
            name: GATES_COPY.name(gateLabel(gate.key)),
            onDone: () => forget(gate.key),
          }}
          problem={problems[gate.key]}
        />
      ))}
      <EditFooter request={request} valid={!hasKeys(problems)} onDone={onDone} />
    </Form>
  );
};

export const GateThresholds = () => {
  const { canEdit, settings } = useScoringEdit();
  const [editing, setEditing] = useState(false);
  if (!canEdit) return null;
  if (!settings || settings.gateThresholds.length === 0) return <SettingsNotice />;
  return (
    <Section>
      <Heading>{GATES_COPY.title}</Heading>
      <SettingsNotice />
      <Note>{GATES_COPY.hint}</Note>
      {!editing && (
        <Note>
          {settings.gateThresholds.map((gate) => `${gateLabel(gate.key)} ${gate.value}`).join(GATE_SEPARATOR)}
        </Note>
      )}
      {editing ? (
        <GateForm gates={settings.gateThresholds} onDone={() => setEditing(false)} />
      ) : (
        <div>
          <Button size="small" onClick={() => setEditing(true)}>
            {SCORING_COPY.edit}
          </Button>
        </div>
      )}
    </Section>
  );
};
