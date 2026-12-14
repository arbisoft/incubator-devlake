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

import { useEffect, useRef, useState } from 'react';

import { POLL_VISIBLE_MIN_MS, REFRESH_POLL_MS } from '../trust-constants';

type Polled<T> = { key: string; value: T };

// While a response says it is refreshing, ask again every minute without clearing what is shown.
export const useRefreshingPoll = <T extends { refreshing: boolean }>(
  refreshing: boolean,
  fetch: (signal: AbortSignal) => Promise<T>,
  depsKey: string,
): T | undefined => {
  const [polled, setPolled] = useState<Polled<T>>();
  const fetchRef = useRef(fetch);

  useEffect(() => {
    fetchRef.current = fetch;
  });

  const current = polled?.key === depsKey ? polled.value : undefined;
  const active = refreshing && current?.refreshing !== false;

  useEffect(() => {
    if (!active) return undefined;
    let controller: AbortController | undefined;
    let lastPoll = Date.now();

    const poll = () => {
      if (controller) return;
      const own = new AbortController();
      controller = own;
      lastPoll = Date.now();
      fetchRef
        .current(own.signal)
        .then((value) => {
          if (!own.signal.aborted) setPolled({ key: depsKey, value });
        })
        .catch(() => undefined)
        .finally(() => {
          if (controller === own) controller = undefined;
        });
    };
    const onTick = () => {
      if (document.visibilityState === 'visible') poll();
    };
    const onVisible = () => {
      if (document.visibilityState === 'visible' && Date.now() - lastPoll >= POLL_VISIBLE_MIN_MS) poll();
    };

    const timer = window.setInterval(onTick, REFRESH_POLL_MS);
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisible);
      controller?.abort();
    };
  }, [active, depsKey]);

  return current;
};
