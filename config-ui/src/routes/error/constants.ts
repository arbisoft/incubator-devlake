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

export const COPY = {
  title: 'Error',
  unknown: 'Unknown Error',
  requestFailed: (status: number) => `The request failed with HTTP status ${status}.`,
  description:
    'Please try again, if the problem persists include the above error message when filing a bug report on GitHub. You can also message us on Slack to engage with community members for solutions to common issues.',
  continue: 'Continue',
  unauthorized: {
    title: 'Unauthorized',
    description: 'You do not have access to this project. Ask an administrator to add you to it.',
    back: 'Back to projects',
  },
  github: 'Visit GitHub',
};
