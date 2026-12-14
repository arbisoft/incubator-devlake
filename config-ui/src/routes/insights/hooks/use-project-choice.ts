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

import { useCallback } from 'react';
import { useSearchParams } from 'react-router-dom';

import { LAST_PROJECT_KEY, PARAM } from '../constants';
import { chooseProject } from '../utils/project';

const readStored = (): string | null => {
  try {
    return window.localStorage.getItem(LAST_PROJECT_KEY);
  } catch {
    return null;
  }
};

const writeStored = (project: string) => {
  try {
    window.localStorage.setItem(LAST_PROJECT_KEY, project);
  } catch {
    // storage may be blocked; the choice then lasts for the session only
  }
};

export const useProjectChoice = (names: string[]) => {
  const [params, setParams] = useSearchParams();
  const project = chooseProject({ names, fromUrl: params.get(PARAM.PROJECT), stored: readStored() });

  const setProject = useCallback(
    (next: string) => {
      writeStored(next);
      setParams(
        (current) => {
          const updated = new URLSearchParams(current);
          updated.set(PARAM.PROJECT, next);
          return updated;
        },
        { replace: true },
      );
    },
    [setParams],
  );

  return { project, setProject };
};
