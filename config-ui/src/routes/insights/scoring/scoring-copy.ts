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

export const SCORING_COPY = {
  scope: 'Scoring settings apply to every project.',
  edit: 'Edit',
  on: 'On',
  off: 'Off',
  save: 'Save',
  cancel: 'Cancel',
  overridden: 'Overridden',
  reset: 'Reset to default',
  defaultValue: (value: string) => `Default ${value}`,
  saved: 'Scoring settings saved.',
  resetDone: (name: string) => `${name} is back to its default.`,
  saveFailed: "Couldn't save the scoring settings.",
  resetFailed: "Couldn't reset this setting.",
  forbidden: "You can't change the scoring settings.",
  turnedOff: { title: 'Turned off', chip: 'Not counted', editLabel: (label: string) => `Edit ${label}` },
  loadFailed: {
    title: "Couldn't load the scoring settings, so weights and anchors aren't shown.",
    stale: "Couldn't reload the scoring settings, so these values may be out of date.",
    retry: 'Retry',
  },
  confirm: {
    title: (name: string) => `Reset ${name.replace(/^The /, 'the ')} to its default?`,
    description: (name: string) =>
      `${name} goes back to its default value and the scores of every project are recalculated.`,
    confirm: 'Reset',
  },
  axisWeight: {
    label: 'Axis weight',
    editLabel: (axis: string) => `Edit the weight of ${axis}`,
    name: (axis: string) => `The weight of ${axis}`,
    field: 'Weight',
    caption: (weight: string) => `w ${weight}`,
  },
  metric: {
    enabled: 'Counts toward the score',
    weight: 'Weight',
    anchors: 'Anchors',
    anchorLabels: { elite: 'Elite', high: 'High', medium: 'Medium', low: 'Low' },
    minN: 'Sample floor',
    name: (kind: string, label: string) => `The ${kind} of ${label}`,
    kinds: { weight: 'weight', enabled: 'on/off setting', anchors: 'anchors', minN: 'sample floor' },
    descriptive: 'Descriptive metrics keep their weight and anchors.',
  },
  gates: {
    title: 'Gate thresholds',
    hint: 'A metric is suppressed when its gate is not met. Changing a threshold changes which metrics are suppressed.',
    labels: {
      team_size: 'Team size',
      batch_prs_per_deploy: 'PRs per deployment',
      low_activity_commits: 'Low-activity commits',
      low_activity_prs: 'Low-activity PRs',
    } as Record<string, string>,
    name: (label: string) => `The ${label} threshold`,
    range: (min: number, max: number) => `${min} to ${max}`,
  },
  problems: {
    weight: (min: number, max: number) => `Enter a weight from ${min} to ${max}.`,
    anchors: (order: string) => `Anchors must be strictly ${order} from elite to low.`,
    increasing: 'increasing',
    decreasing: 'decreasing',
    minN: 'Enter a whole number, 0 or more.',
    gate: (min: number, max: number) => `Enter a value from ${min} to ${max}.`,
  },
} as const;
