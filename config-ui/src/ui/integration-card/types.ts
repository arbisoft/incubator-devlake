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

import type { MenuProps } from 'antd';
import type { ReactNode } from 'react';

import type { PluginIconProps } from '@/ui/plugin-icon';

export type IntegrationCardProps = {
  icon: PluginIconProps['icon'];
  logo?: PluginIconProps['logo'];
  name: string;
  category: string;
  beta?: boolean;
  deprecated?: boolean;
  connected: number;
  failed?: number;
  details?: ReactNode;
  menu?: MenuProps['items'];
  docsHref?: string;
  onManage?: () => void;
  /** Left out when the person may not add a connection, such as a viewer. The Add button then goes away. */
  onAdd?: () => void;
};
