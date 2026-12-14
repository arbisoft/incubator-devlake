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

import { Alert, Button } from 'antd';
import dayjs from 'dayjs';

import { SHORT_DATE_TIME_FORMAT, formatDateTime } from '@/ui';

import { AS_OF_DISPLAY_FORMAT, COPY } from '../constants';

import { Banners } from './banner-styled';

type ContextBannersProps = {
  asOf: string | undefined;
  onClearAsOf: () => void;
  refreshingSince: string | undefined;
  failedAxes: number;
  onRetry: () => void;
};

export const ContextBanners = ({ asOf, onClearAsOf, refreshingSince, failedAxes, onRetry }: ContextBannersProps) => {
  if (!asOf && !refreshingSince && failedAxes === 0) return null;
  return (
    <Banners>
      {asOf && (
        <Alert
          showIcon
          type="info"
          title={COPY.banners.asOf(dayjs(asOf).format(AS_OF_DISPLAY_FORMAT))}
          action={
            <Button size="small" onClick={onClearAsOf}>
              {COPY.banners.backToToday}
            </Button>
          }
        />
      )}
      {refreshingSince && (
        <Alert
          showIcon
          type="info"
          title={COPY.banners.refreshing(formatDateTime(refreshingSince, SHORT_DATE_TIME_FORMAT))}
        />
      )}
      {failedAxes > 0 && (
        <Alert
          showIcon
          type="warning"
          title={COPY.banners.axesFailed(failedAxes)}
          action={
            <Button size="small" onClick={onRetry}>
              {COPY.banners.retry}
            </Button>
          }
        />
      )}
    </Banners>
  );
};
