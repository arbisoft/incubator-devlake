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

import type {
  EmailHistoryDetail,
  EmailHistoryItem,
  EmailStatus,
  EmailTemplate,
  HistoryPage,
  HistorySortKey,
  MailStatus,
} from '@/api/mail';

import type { FILTER_PARAM } from './constants';

export type {
  EmailHistoryDetail,
  EmailHistoryItem,
  EmailStatus,
  EmailTemplate,
  HistoryPage,
  HistorySortKey,
  MailStatus,
};

// The ids of the list's filters, which are also the API's query params.
export type HistoryFilters = Record<(typeof FILTER_PARAM)[keyof typeof FILTER_PARAM], string>;

export type EmailDrawerProps = {
  open: boolean;
  emailId?: number;
  onClose: () => void;
};

export type MailStatusBannerProps = {
  status?: MailStatus;
  failed: boolean;
  sending: boolean;
  onSendTest: () => void;
};
