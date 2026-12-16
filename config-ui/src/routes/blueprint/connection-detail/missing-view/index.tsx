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

import { DeleteOutlined } from '@ant-design/icons';
import { Button } from 'antd';

import { ListPage, PageHeader } from '@/ui';

import { COPY } from '../constants';
import { FollowUpModals } from '../follow-up-modals';
import { useConnectionPage } from '../hooks';
import type { ConnectionDetailViewProps } from '../types';

/** A connection that the server doesn't find: nothing about it is requested, and it can only be removed. */
export const MissingConnectionView = (props: ConnectionDetailViewProps) => {
  const { connectionName } = props;
  const { canWrite, breadcrumbs, requestRemove, followUpProps } = useConnectionPage(props);

  return (
    <ListPage>
      <PageHeader
        title={connectionName}
        // the last crumb names the connection, since there is no data scope to edit here
        breadcrumbs={[...breadcrumbs.slice(0, -1), { label: connectionName }]}
        description={canWrite ? COPY.missing.removable : COPY.missing.description}
        actions={
          canWrite && (
            <Button danger icon={<DeleteOutlined />} onClick={requestRemove}>
              {COPY.remove.action}
            </Button>
          )
        }
      />
      <FollowUpModals {...followUpProps} />
    </ListPage>
  );
};
