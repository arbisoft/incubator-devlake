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

import API from '@/api';
import type { ProjectUserRole } from '@/api/project';
import { normalizeEmail } from '@/routes/settings/utils';

import { ADD_USER_LOOKUP_DELAY_MS } from '../constants';

type RoleLookup = { email: string; role?: ProjectUserRole; failed: boolean };

// Looks up the role of the person a valid email names, a moment after the person stops typing.
// The result belongs to the email it was looked up for, so a stale answer is never shown for another email.
export const useUserRole = (projectName: string, email: string, enabled: boolean) => {
  const [lookup, setLookup] = useState<RoleLookup>();
  const target = normalizeEmail(email);

  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    const timer = setTimeout(() => {
      API.project
        .userRole(projectName, target, controller.signal)
        .then((role) => setLookup({ email: target, role, failed: false }))
        .catch(() => {
          if (!controller.signal.aborted) setLookup({ email: target, failed: true });
        });
    }, ADD_USER_LOOKUP_DELAY_MS);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [projectName, target, enabled]);

  const current = enabled && lookup?.email === target ? lookup : undefined;
  return { role: current?.role, failed: current?.failed ?? false, pending: enabled && current === undefined };
};
