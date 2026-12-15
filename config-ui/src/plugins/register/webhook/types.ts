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

import type { ReactNode } from 'react';

import type { IWebhook } from '@/types';

import type { COMMAND_KEY, WEBHOOK_DIALOG } from './constants';

export type WebhookItemType = {
  id: ID;
  name: string;
};

export type WebhookCommands = Record<(typeof COMMAND_KEY)[keyof typeof COMMAND_KEY], string>;

export type CreateDialogProps = {
  open: boolean;
  /** The project that owns the new webhook. Left out, the dialog asks for one. */
  projectName?: string;
  onCancel: () => void;
  onSubmitAfter?: (id: ID) => void;
};

export type WebhookDialogProps = {
  open: boolean;
  webhook: IWebhook;
  onCancel: () => void;
  afterClose: () => void;
};

export type DetachDialogProps = WebhookDialogProps & {
  operating: boolean;
  /** Resolves to whether the webhook was detached. The dialog stays open when it was not. */
  onConfirm: (webhook: IWebhook) => Promise<boolean>;
};

export type DeleteDialogProps = WebhookDialogProps & {
  onSubmitAfter?: (id: ID) => void;
};

export type WebhookDialogKind = (typeof WEBHOOK_DIALOG)[keyof typeof WEBHOOK_DIALOG];

export type WebhookRowDialog = {
  dialog: WebhookDialogKind;
  render: (props: WebhookDialogProps) => ReactNode;
};

export type WebHookConnectionProps = {
  filterIds?: ID[];
  /** The project whose list this is. A webhook created here belongs to it. */
  projectName?: string;
  extraActions?: ReactNode;
  addDisabledReason?: string;
  onCreateAfter?: (id: ID) => void;
  onDeleteAfter?: (id: ID) => void;
  /** Offers each row a Detach action, for a project's list. It is shown only to someone who can edit. */
  onDetach?: (webhook: IWebhook) => Promise<boolean>;
  /** True while the project is being updated, so that Detach can't be asked for again. */
  detaching?: boolean;
};
