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

import type { HealthAxis, HealthMetricSetting } from '@/api/insights';
import { STATUS_BADGE_VARIANT, STATUS_TONE, StatusBadge } from '@/ui';

import { Heading, Section, Strong } from '../drawers/styled';

import { MetricEdit } from './metric-edit';
import { useScoringEdit } from './scoring-context';
import { SCORING_COPY } from './scoring-copy';
import { Controls, List, Row } from './styled';

const TURNED_OFF_COPY = SCORING_COPY.turnedOff;

type TurnedOffMetricsProps = { axis: HealthAxis; settings: Map<string, HealthMetricSetting> };

export const TurnedOffMetrics = ({ axis, settings }: TurnedOffMetricsProps) => {
  const { canEdit } = useScoringEdit();
  // Metrics turned off in the settings; the health response leaves them out.
  const off = [...settings.values()].filter(
    ({ key, axis: owner, enabled }) => owner === axis.key && !enabled && !axis.metrics.some((item) => item.key === key),
  );
  if (!canEdit || off.length === 0) return null;
  return (
    <Section>
      <Heading>{TURNED_OFF_COPY.title}</Heading>
      <List>
        {off.map((setting) => (
          <Row as="li" key={setting.key}>
            <Controls>
              <Strong>{setting.label}</Strong>
              <StatusBadge
                tone={STATUS_TONE.NEUTRAL}
                label={TURNED_OFF_COPY.chip}
                variant={STATUS_BADGE_VARIANT.CHIP}
              />
            </Controls>
            <MetricEdit setting={setting} editLabel={TURNED_OFF_COPY.editLabel(setting.label)} />
          </Row>
        ))}
      </List>
    </Section>
  );
};
