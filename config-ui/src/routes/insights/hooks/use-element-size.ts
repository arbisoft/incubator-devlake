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

import { useCallback, useState } from 'react';

type ElementSize = { width: number; height: number };

const EMPTY_SIZE: ElementSize = { width: 0, height: 0 };

// Width and height of an element, kept current by a ResizeObserver; zero until the element mounts.
export const useElementSize = () => {
  const [size, setSize] = useState<ElementSize>(EMPTY_SIZE);
  const ref = useCallback((node: HTMLElement | null) => {
    if (!node) return undefined;
    const read = ({ width, height }: DOMRectReadOnly) =>
      setSize((current) => (current.width === width && current.height === height ? current : { width, height }));
    read(node.getBoundingClientRect());
    const observer = new ResizeObserver(([entry]) => read(entry.contentRect));
    observer.observe(node);
    return () => observer.disconnect();
  }, []);
  return [ref, size] as const;
};
