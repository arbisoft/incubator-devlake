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

export const COMPOSITES_COPY = {
  pageHeader: {
    title: 'Connections',
    description: 'Create and manage data connections from data sources or webhooks to use when syncing data.',
    projectTitle: 'Edly-Claude',
    status: 'Status: Failed',
    longTitle: 'A project with an extraordinarily long name that has to wrap inside a narrow container',
    longDescription:
      'A deliberately long description that keeps going so that it has to wrap within the narrow container without breaking the actions.',
    crumbs: { settings: 'Settings', users: 'User Management' },
    action: 'Add user',
  },
  sectionCard: {
    title: 'Allowed domains',
    description: 'Anyone with an email at these domains can sign in without an invite.',
    longTitle: 'A section title that is much longer than the card can show on one line at this width',
    body: 'Section content goes here.',
    action: 'Add domain',
    adornment: 'Verified',
    adornmentCase: 'With a title adornment',
    emptyTitle: 'No domains yet',
    emptyDescription: 'Everyone must be invited individually.',
  },
  dataTable: {
    ariaLabel: 'Users',
    user: 'User',
    role: 'Role',
    status: 'Status',
    email: 'Email',
    note: 'Note',
    emptyTitle: 'No users yet',
    emptyDescription: 'Add your first user to give them access.',
    errorTitle: 'Could not load users',
    errorDescription: 'Check your connection and try again.',
    retry: 'Retry',
    active: 'Active',
    inactive: 'Inactive',
    longNote:
      'A very long note that does not fit in the cell and has to be handled by the table without breaking the layout of its neighbours.',
    selected: (count: number) => `Selected rows: ${count}`,
    sortName: 'Sort by name',
  },
  confirmModal: {
    open: 'Open',
    title: 'Delete "Arbisoft Website"?',
    description:
      'Any applications or scripts using this API key will no longer be able to access the DevLake API. You cannot undo this action.',
    confirm: 'Delete API key',
    defaultTitle: 'Apply new branding?',
    defaultDescription: 'Everyone signed in sees the new look on their next page load.',
    defaultConfirm: 'Apply branding',
    keep: 'Keep my branding',
    note: 'Shared credentials stay active for their other projects.',
    blocked: 'Revoke the connection first, then delete.',
    longTitle: 'Delete the project with an extraordinarily long name that goes past the width of the dialog?',
  },
  formField: {
    label: 'Key name',
    hint: 'Give the key a unique name so you can identify it later.',
    placeholder: 'API Key Name',
    longLabel: 'A deliberately long label that has to wrap inside a narrow field container',
    longHint:
      'A deliberately long hint that is much longer than the field so it must wrap onto several lines without overflowing.',
  },
  listPage: { title: 'Projects', search: 'Search projects', add: 'New project', row: 'edly-Github' },
  rowLink: { label: 'devlake pilot-Blueprint' },
  cellButton: { label: 'devlake pilot-Blueprint' },
  useModalForm: {
    field: 'Name',
    reset: 'Reset',
    toggleSaving: 'Toggle saving',
    state: (name: string, saving: boolean) => `Name: "${name}", saving: ${saving}`,
  },
  useLastLoaded: {
    next: 'Load next value',
    refetch: 'Start a refetch',
    switchScope: 'Switch scope',
    state: (value: string, shown: string) => `Loaded: ${value}, shown: ${shown}`,
    pending: 'pending',
  },
  usePendingKeys: {
    keys: ['alpha', 'beta'],
    run: (key: string) => `Run ${key}`,
    state: (pending: string, started: number) => `Pending: ${pending}, started: ${started}`,
    none: 'none',
  },
  useRefreshVersion: { refresh: 'Refresh', version: (count: number) => `Refresh count: ${count}` },
  overflowList: {
    more: (count: number) => `+${count} more`,
    items: ['arbisoft-app-devlake', 'corey-systems', 'hirestream-platform', 'sophia-web', 'fixalert-mobile'],
    title: 'Projects',
    inline: 'Inline chips',
    longItem: 'a-connection-with-an-extraordinarily-long-name-that-has-to-be-clipped-inside-the-cell',
  },
  listPopover: {
    title: 'Projects',
    items: ['arbisoft-app-devlake', 'corey-systems', 'hirestream-platform', 'sophia-web', 'fixalert-mobile'],
    long: 'Long list that scrolls',
    manyItems: (count: number) => `Project ${count}`,
    footer: 'Edit projects',
  },
  formModal: {
    open: 'Open',
    openSingle: 'Open without cancel',
    openTall: 'Open with a tall body',
    openAcknowledgement: 'Open acknowledgement dialog',
    acknowledgementTitle: 'Review complete',
    acknowledgementBody: 'This dialog stays open until you acknowledge the completed action.',
    acknowledgementDone: 'Acknowledge',
    tallLine: (index: number) => `Line ${index} of a body taller than the viewport`,
    title: 'Add a new webhook',
    field: 'Webhook name',
    hint: 'Give your webhook a unique name to help you identify it later.',
    submit: 'Save',
    reason: 'Enter a name to continue.',
    pending: 'Saving is in progress. Dismissal and repeated submissions are paused until it finishes.',
    longTitle: 'Add a webhook with an extraordinarily long title that has to wrap inside the dialog header',
  },
  detailDrawer: {
    open: 'Open drawer',
    title: 'Activity detail',
    longTitle: 'Pipeline 2361 with a long title that has to wrap inside the drawer header and not overflow',
    status: 'Failed',
    close: 'Close',
    copy: 'Copy JSON',
  },
  routeTabs: {
    note: 'Navigates to paths under /ui-kit.',
    path: (pathname: string) => `Path: ${pathname}`,
  },
  connectionHealth: {
    message: 'dial tcp 10.0.0.1:443: i/o timeout',
    reason: 'Unreachable',
    longMessage:
      'A long error message from the server that spans many words so that the tooltip has to wrap rather than run off the screen.',
    retests: (count: number) => `Retests started: ${count}`,
  },
  integrationCard: {
    github: 'GitHub',
    gitlab: 'GitLab',
    jira: 'Jira',
    category: { scm: 'Code & SCM', issues: 'Issue & Project Tracking' },
    longName: 'An integration with a name that is far longer than the card can show',
    managed: (name: string) => `Manage: ${name}`,
    added: (name: string) => `Add: ${name}`,
    none: 'No action yet',
    manageAction: 'Manage connections',
    addAction: 'Add connection',
    docsUrl: 'https://devlake.apache.org/docs/Overview/Introduction',
    activeCredentials: '2 active credentials',
    requiresAction: '1 connection requiring action',
  },
  progressBanner: {
    message: 'Finish connecting your first tool to start collecting data.',
    longMessage:
      'Finish connecting your first tool, then add a project and a blueprint, so that DevLake can start collecting and showing data for your teams.',
    action: 'Continue',
    dismissed: 'Dismissed',
    reset: 'Show again',
    clicked: 'Action clicked',
    title: 'Onboarding session',
    running: 'Collecting data from your first tool.',
    success: 'The data of your first tool has been collected.',
    partial: 'The data of your first tool has been partly collected.',
    failed: 'Something went wrong with the collection process.',
    details: 'Details',
    dashboard: 'Check dashboard',
    finish: 'Finish',
  },
  brandBlock: {
    note: 'Always on the dark sidebar background.',
    customTitle: 'Acme Analytics',
    versionLine: 'Version v1.0.2-arbisoft.14@3a9c1f2d8b7e4c6a',
  },
  accountBlock: {
    name: 'Jane Admin',
    secondary: 'Admin',
    longName: 'A person with an extraordinarily long display name',
    longSecondary: 'a.person.with.a.very.long.address@subdomain.example.com',
    logout: 'Log out',
    profile: 'Profile',
    chosen: (key: string) => `Chosen: ${key}`,
  },
  sidebarNav: {
    projects: 'Projects',
    connections: 'Connections',
    advanced: 'Advanced',
    blueprints: 'Blueprints',
    pipelines: 'Pipelines',
    apiKeys: 'API Keys',
    settings: 'Settings',
    users: 'Users',
    authentication: 'Authentication',
    activities: 'Recent Activities',
    resources: 'Resources',
    docs: 'Docs',
    api: 'API',
    github: 'GitHub',
    slack: 'Slack',
    dashboards: 'Dashboards',
    hidden: 'Hidden item',
    longLabel: 'A navigation label that is far too long to fit in the sidebar',
    active: (path: string) => `Active path: ${path}`,
  },
  pageFooter: { note: 'Shown at the foot of the content column.' },
  appShell: {
    content: 'Page content',
    bannerNote: 'Banner slot above the content',
    fillDescription: 'A description that is long enough to be cut off with an ellipsis when the card is narrow',
  },
};
