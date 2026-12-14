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

import { useAccessPermissions } from '@/hooks';
import { ListPage, PageHeader } from '@/ui';

import { COPY as CONFIGURATION_COPY } from '../../detail/configuration/constants';
import { COPY } from '../constants';
import { FollowUpModals } from '../follow-up-modals';
import { useConnectionActions } from '../hooks';
import type { ConnectionDetailViewProps } from '../types';
import { getBreadcrumbs, getDetailRoutes } from '../utils';

/** A connection the person can't read: nothing about it is requested, and they can only detach it. */
export const ManagedConnectionView = ({
  blueprint,
  connectionName,
  plugin,
  connectionId,
  pname,
  onChanged,
}: ConnectionDetailViewProps) => {
  const { canWrite } = useAccessPermissions();
  const ref = { plugin, connectionId };
  const scope = { pname, blueprintId: blueprint.id };
  const routes = getDetailRoutes(scope, ref);
  const actions = useConnectionActions({ blueprint, pname, ref, connectionName, routes, onChanged });
  // the last crumb names the connection, since there is no data scope to edit here
  const breadcrumbs = [...getBreadcrumbs(scope, routes).slice(0, -1), { label: connectionName }];

  return (
    <ListPage>
      <PageHeader
        title={connectionName}
        breadcrumbs={breadcrumbs}
        description={canWrite ? COPY.managed.description : CONFIGURATION_COPY.connections.managed}
        actions={
          canWrite && (
            <Button danger icon={<DeleteOutlined />} onClick={actions.requestRemove}>
              {COPY.remove.action}
            </Button>
          )
        }
      />
      <FollowUpModals actions={actions} />
    </ListPage>
  );
};
