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

import { Button, Skeleton, Tooltip } from 'antd';

import type { Axis } from '@/api/insights';
import { STATUS_BADGE_VARIANT, StatusBadge } from '@/ui';

import { COPY, VERDICT_TARGET } from '../constants';
import type { Verdict } from '../types';

import { ChipIcon } from './header-styled';

type VerdictChipProps = {
  verdict: Verdict | undefined;
  settled: boolean;
  onOpenAxis: (axis: Axis) => void;
  onOpenTrust: () => void;
};

export const VerdictChip = ({ verdict, settled, onOpenAxis, onOpenTrust }: VerdictChipProps) => {
  if (!settled) return <Skeleton.Button active size="small" />;
  if (!verdict) return null;
  const { target, tag, tone, segments } = verdict;
  const sentence = segments.map(({ text }) => text).join('');
  return (
    <Tooltip title={segments.map(({ strong, text }) => (strong ? <strong key={text}>{text}</strong> : text))}>
      <Button
        aria-label={COPY.verdict.chipLabel(tag, sentence)}
        onClick={target.type === VERDICT_TARGET.AXIS ? () => onOpenAxis(target.axis) : onOpenTrust}
      >
        <StatusBadge tone={tone} label={tag} variant={STATUS_BADGE_VARIANT.DOT} />
        <ChipIcon />
      </Button>
    </Tooltip>
  );
};
