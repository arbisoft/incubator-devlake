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

import { DeleteOutlined, DisconnectOutlined, EyeOutlined, FormOutlined } from '@ant-design/icons';
import type { TableColumnsType } from 'antd';

import type { IWebhook } from '@/types';
import { CellButton, ICON_BUTTON_TONE, IconButton } from '@/ui';

import { COLUMN_KEY, COPY, WEBHOOK_DIALOG } from './constants';
import type { WebhookDialogKind } from './types';

type ColumnOptions = {
  onOpen: (dialog: WebhookDialogKind, webhook: IWebhook) => void;
  canEdit: boolean;
  canRemove: boolean;
  /** When set, each row offers to detach the webhook from the project, which leaves the webhook itself alone. */
  onDetach?: (webhook: IWebhook) => void;
  detachDisabled?: boolean;
};

export const getColumns = ({
  onOpen,
  canEdit,
  canRemove,
  onDetach,
  detachDisabled,
}: ColumnOptions): TableColumnsType<IWebhook> => [
  { key: COLUMN_KEY.ID, title: COPY.columns.id, dataIndex: 'id' },
  {
    key: COLUMN_KEY.NAME,
    title: COPY.columns.name,
    dataIndex: 'name',
    render: (name: string, webhook) => (
      <CellButton onClick={() => onOpen(WEBHOOK_DIALOG.VIEW, webhook)}>{name}</CellButton>
    ),
  },
  {
    key: COLUMN_KEY.ACTIONS,
    align: 'right',
    render: (_, webhook) => {
      const { name, shared } = webhook;
      return (
        <>
          <IconButton
            icon={<EyeOutlined />}
            label={COPY.actions.view(name)}
            onClick={() => onOpen(WEBHOOK_DIALOG.VIEW, webhook)}
          />
          {canEdit && !shared && (
            <IconButton
              icon={<FormOutlined />}
              label={COPY.actions.edit(name)}
              onClick={() => onOpen(WEBHOOK_DIALOG.EDIT, webhook)}
            />
          )}
          {onDetach && (
            <IconButton
              icon={<DisconnectOutlined />}
              label={COPY.actions.detach(name)}
              disabled={detachDisabled}
              onClick={() => onDetach(webhook)}
            />
          )}
          {canRemove && (
            <IconButton
              icon={<DeleteOutlined />}
              label={COPY.actions.remove(name)}
              tone={ICON_BUTTON_TONE.DANGER}
              onClick={() => onOpen(WEBHOOK_DIALOG.DELETE, webhook)}
            />
          )}
        </>
      );
    },
  },
];
