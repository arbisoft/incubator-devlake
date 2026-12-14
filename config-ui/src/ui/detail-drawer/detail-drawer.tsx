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

import { useEffect, useState } from 'react';
import { useTheme } from 'styled-components';

import { Panel, StatusRow } from './styled';
import type { DetailDrawerProps } from './types';

const VIEWPORT_CAP_VW = 96;

const cappedWidth = (px: number) => `min(${px}px, ${VIEWPORT_CAP_VW}vw)`;

export const DetailDrawer = ({ open, title, status, onClose, footer, extra, size, children }: DetailDrawerProps) => {
  const { layout } = useTheme();
  const [wasOpen, setWasOpen] = useState(open);
  const [opener, setOpener] = useState<HTMLElement | null>(null);

  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) setOpener(document.activeElement instanceof HTMLElement ? document.activeElement : null);
  }

  useEffect(() => {
    if (!open) opener?.focus();
  }, [open, opener]);

  return (
    <Panel
      open={open}
      size={cappedWidth(size ?? layout.drawerWidth)}
      extra={extra}
      closable={{ placement: 'end' }}
      title={title}
      footer={footer}
      destroyOnHidden
      onClose={onClose}
    >
      {status && <StatusRow>{status}</StatusRow>}
      {children}
    </Panel>
  );
};
