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

import { PlusOutlined } from '@ant-design/icons';
import { Button, Tooltip } from 'antd';
import { Fragment, useMemo, useState } from 'react';

import { selectWebhooks } from '@/features/connections';
import { useAccessPermissions, useAppSelector } from '@/hooks';
import type { IWebhook } from '@/types';
import { DataTable, EMPTY_STATE_SIZE } from '@/ui';

import { getColumns } from './columns';
import { CreateDialog, DeleteDialog, DetachDialog, EditDialog, ViewDialog } from './components';
import { COPY, WEBHOOK_DIALOG } from './constants';
import { Actions, Stack } from './styled';
import type { WebHookConnectionProps, WebhookDialogKind, WebhookRowDialog } from './types';

export const WebHookConnection = ({
  filterIds,
  projectName,
  extraActions,
  addDisabledReason,
  onCreateAfter,
  onDeleteAfter,
  onDetach,
  detaching = false,
}: WebHookConnectionProps) => {
  const [kind, setKind] = useState<WebhookDialogKind>();
  const [target, setTarget] = useState<IWebhook>();

  const { canWrite, canDelete } = useAccessPermissions();
  const webhooks = useAppSelector(selectWebhooks);
  const rows = useMemo(
    () => webhooks.filter((webhook) => (filterIds ? filterIds.includes(webhook.id) : true)),
    [webhooks, filterIds],
  );
  const canDetach = canWrite && onDetach !== undefined;
  const columns = useMemo(() => {
    const open = (next: WebhookDialogKind, webhook: IWebhook) => {
      setTarget(webhook);
      setKind(next);
    };

    return getColumns({
      onOpen: open,
      canEdit: canWrite,
      canRemove: canDelete,
      onDetach: canDetach ? (webhook) => open(WEBHOOK_DIALOG.DETACH, webhook) : undefined,
      detachDisabled: detaching,
    });
  }, [canWrite, canDelete, canDetach, detaching]);

  const hide = () => setKind(undefined);
  const forget = () => setTarget(undefined);

  const rowDialogs: WebhookRowDialog[] = [
    { dialog: WEBHOOK_DIALOG.VIEW, render: (props) => <ViewDialog {...props} /> },
    { dialog: WEBHOOK_DIALOG.EDIT, render: (props) => <EditDialog {...props} /> },
    {
      dialog: WEBHOOK_DIALOG.DETACH,
      render: (props) => onDetach && <DetachDialog {...props} operating={detaching} onConfirm={onDetach} />,
    },
    { dialog: WEBHOOK_DIALOG.DELETE, render: (props) => <DeleteDialog {...props} onSubmitAfter={onDeleteAfter} /> },
  ];

  return (
    <Stack>
      <DataTable<IWebhook>
        rowKey="id"
        ariaLabel={COPY.tableLabel}
        loading={false}
        columns={columns}
        dataSource={rows}
        pagination={false}
        empty={{ ...COPY.empty, size: EMPTY_STATE_SIZE.SECTION }}
      />
      {canWrite && (
        <Actions>
          <Tooltip title={addDisabledReason}>
            <Button
              type="primary"
              icon={<PlusOutlined />}
              disabled={addDisabledReason !== undefined}
              onClick={() => setKind(WEBHOOK_DIALOG.ADD)}
            >
              {COPY.add}
            </Button>
          </Tooltip>
          {extraActions}
        </Actions>
      )}
      <CreateDialog
        open={kind === WEBHOOK_DIALOG.ADD}
        projectName={projectName}
        onCancel={hide}
        onSubmitAfter={onCreateAfter}
      />
      {target &&
        rowDialogs.map(({ dialog, render }) => (
          <Fragment key={`${dialog}-${target.id}`}>
            {render({ open: kind === dialog, webhook: target, onCancel: hide, afterClose: forget })}
          </Fragment>
        ))}
    </Stack>
  );
};
