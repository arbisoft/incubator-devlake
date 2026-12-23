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

export const INSIGHTS_CARD_COPY = {
  title: 'Insights',
  timezone: {
    label: 'Team timezone',
    description: "Used for after-hours commits and for where an earlier end date's day ends.",
    placeholder: 'Choose a timezone',
  },
  environments: {
    label: 'Production environments',
    description:
      'Deployments count as production when one of these names starts a word in their environment, so prod matches production and hks-prod but not preprod.',
    placeholder: 'Type a name and press Enter',
  },
  usingDefaults: 'Using the defaults.',
  lastChanged: (by: string, when: string) => `Last changed by ${by}, ${when}.`,
  save: 'Save',
  discard: 'Discard',
  saved: 'Insights settings saved.',
  saveFailed: "Couldn't save the insights settings.",
  forbidden: "You can't change this project's insights settings.",
  invalid: 'The server rejected these settings. Check the timezone and the production environments.',
  loadFailed: "Couldn't load the insights settings.",
  problems: {
    timezoneRequired: 'Choose a timezone.',
    timezoneLocal: 'Choose an IANA zone name, not Local.',
    timezoneUnknown: 'This is not a known IANA zone.',
    environmentCount: (max: number) => `Enter 1 to ${max} production environments.`,
    environmentLength: (max: number) => `Each environment must be 1 to ${max} characters.`,
    environmentControl: 'Environments must not contain control characters.',
  },
} as const;
