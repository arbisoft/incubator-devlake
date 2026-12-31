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

import { Button, Skeleton } from 'antd';

import { EMPTY_STATE_SIZE, EmptyState } from '@/ui';

import { AXIS_STATUS } from '../../constants';
import { TRUST_COPY } from '../../trust-copy';
import type { TrustState } from '../../types';
import { Heading, Section, Stack } from '../styled';

import { ChecksPart } from './checks-table';
import { AttributionPart, LivenessPart, ProtectionPart } from './liveness-parts';

type LivenessTabProps = { trust: TrustState; onRetry: () => void };

export const LivenessTab = ({ trust, onRetry }: LivenessTabProps) => {
  if (trust.status === AXIS_STATUS.PENDING) return <Skeleton active />;
  if (trust.status === AXIS_STATUS.FAILED) {
    return (
      <EmptyState
        size={EMPTY_STATE_SIZE.SECTION}
        title={TRUST_COPY.failed.title}
        action={<Button onClick={onRetry}>{TRUST_COPY.failed.retry}</Button>}
      />
    );
  }
  const { liveness, checks, attribution, protection } = trust.data;
  return (
    <Stack>
      <LivenessPart liveness={liveness} />
      <Section>
        <Heading>{TRUST_COPY.integrationHeading}</Heading>
        <ChecksPart checks={checks} />
      </Section>
      <Section>
        <Heading>{TRUST_COPY.attribution.heading}</Heading>
        <AttributionPart attribution={attribution} />
      </Section>
      <Section>
        <Heading>{TRUST_COPY.protection.heading}</Heading>
        <ProtectionPart protection={protection} />
      </Section>
    </Stack>
  );
};
