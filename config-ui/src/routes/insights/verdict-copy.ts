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

const LIST = new Intl.ListFormat('en');

export const VERDICT_COPY = {
  chipLabel: (tag: string, sentence: string) => `${tag}: ${sentence} Inspect details.`,
  steady: 'Steady',
  dormantText: 'No activity in any source this window, so the radar is suppressed.',
  unknownText: "Activity couldn't be read for this window, so the verdict is unavailable.",
  unavailableTag: 'Unavailable',
  unavailableText: (names: string[]) => `${LIST.format(names)} couldn't load, so the verdict is unavailable.`,
  healthyTag: 'Healthy',
  divergingTag: 'Diverging',
  diverging: (share: string, drops: string[]) => [
    { strong: true, text: `AI-assisted PRs ${share} pp` },
    { strong: false, text: ' while ' },
    ...drops.flatMap((drop, index) => [
      ...(index > 0 ? [{ strong: false, text: ' and ' }] : []),
      { strong: true, text: drop },
    ]),
    { strong: false, text: ': output is outrunning review and quality guardrails.' },
  ],
  healthy: (share: string) => [
    { strong: true, text: `AI-assisted PRs ${share} pp` },
    { strong: false, text: ' with Quality and Stability holding: AI gains are not costing reliability.' },
  ],
} as const;
