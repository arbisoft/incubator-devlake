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

import { useState } from 'react';

// Counts the pipeline runs that ended while this project was open; `track` is called once the axes are read.
export const useFinishedRuns = (project: string) => {
  const [run, setRun] = useState({ project, refreshing: false, count: 0 });
  const track = (settled: boolean, refreshing: boolean) => {
    if (!settled || (run.project === project && run.refreshing === refreshing)) return;
    const ended = run.project === project && run.refreshing && !refreshing;
    setRun({ project, refreshing, count: run.count + (ended ? 1 : 0) });
  };
  return { count: run.count, track };
};
