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

import type {
  AiSourcePreference,
  OtelConnectionResponse,
  OtelIngestionStatus,
  OtelProject,
  OtelRebindInput,
  OtelReplayRange,
} from '@/api/otel/types';

import type { CONNECTION_STATE, LIFECYCLE_ACTION, OTEL_MODAL } from './constants';
import type { MANAGED_ENV_KEY, SETTINGS_OPTION } from './settings-option-constants';

export type ConnectionState = (typeof CONNECTION_STATE)[keyof typeof CONNECTION_STATE];
export type LifecycleAction = (typeof LIFECYCLE_ACTION)[keyof typeof LIFECYCLE_ACTION];
export type OtelModal = (typeof OTEL_MODAL)[keyof typeof OTEL_MODAL];
export type SettingsOption = (typeof SETTINGS_OPTION)[keyof typeof SETTINGS_OPTION];
export type ManagedSettings = NonNullable<OtelConnectionResponse['managedSettings']>;
export type SettingsSelection = Record<SettingsOption, boolean>;
export type StorageEstimate = { rawMb: number; monthlyMb: number };
type ManagedEnvKey = (typeof MANAGED_ENV_KEY)[keyof typeof MANAGED_ENV_KEY];
export type OptionMeta = {
  isSignal: boolean;
  defaultOn: boolean;
  storage: StorageEstimate;
  children?: readonly SettingsOption[];
  offEnv: { set: Partial<Record<ManagedEnvKey, string>>; remove?: readonly ManagedEnvKey[] };
};
export type OptionCopy = { label: string; description: string; details: readonly string[] };

/** A text in two versions: one for administrators, one for everyone else. */
export type RoleCopy = { admin: string; member: string };

export type PendingOtelAction = { action: LifecycleAction; connection: OtelConnectionResponse };
export type PendingCredentialFocus = { connectionId?: string | number; action?: LifecycleAction };

export type OtelActionCallbacks = {
  onDone: () => void;
  onCredential: (response: OtelConnectionResponse) => void;
};

export interface ProjectSelectFieldProps {
  label: string;
  description?: string;
  value: string[];
  options: { name: string }[];
  onChange: (names: string[]) => void;
}

export type OtelAttentionState = {
  connectionsNeedingAttention: number;
  restartRequired: number;
  recoveryRequired: number;
};

export type ConnectionColumnActions = {
  onManageProjects: (connection: OtelConnectionResponse) => void;
  /** True for administrators only: every row action changes the connection for all its projects. */
  canManage?: boolean;
  onRebind: (connection: OtelConnectionResponse) => void;
  onAction: (action: LifecycleAction, connection: OtelConnectionResponse) => void;
  onActionButtonRef: (connectionId: string | number, action: LifecycleAction, button: HTMLButtonElement | null) => void;
};

export type ProjectSelectProps = {
  id: string;
  'aria-describedby'?: string;
  'aria-required'?: boolean;
  value: string[];
  options: OtelProject[];
  onChange: (names: string[]) => void;
};

export type CreateModalProps = {
  open: boolean;
  presetProject?: string;
  projectOptions: OtelProject[];
  onClose: () => void;
  onCreated: (response: OtelConnectionResponse) => void;
};

export type ProjectsModalProps = {
  open: boolean;
  connection?: OtelConnectionResponse;
  projectOptions: OtelProject[];
  onClose: () => void;
  onSaved: () => void;
};

export type PendingRebind = { connection: OtelConnectionResponse; payload: OtelRebindInput };

export type RebindModalProps = {
  open: boolean;
  connection?: OtelConnectionResponse;
  onClose: () => void;
  onRebound: () => void;
};

export type ReplayModalProps = {
  open: boolean;
  onClose: () => void;
  onQueued: () => void;
};

export type ReplayDateLimits = { min: string; max: string };

export type ReplayRangeFieldProps = {
  value: OtelReplayRange;
  limits: ReplayDateLimits;
  onChange: (range: OtelReplayRange) => void;
};

export type OtelReplaysProps = { version: number };

export type SnippetSettingsProps = { managedSettings?: ManagedSettings; rotation: boolean };

export type SnippetModalProps = {
  open: boolean;
  credential?: OtelConnectionResponse;
  onClose: () => void;
  onClosed: () => void;
};

export type OtelIngestionHealthProps = {
  loading: boolean;
  failed: boolean;
  status?: OtelIngestionStatus;
  onRetry: () => void;
};

export type OtelSourcePolicyProps = {
  loading: boolean;
  failed: boolean;
  preferences?: AiSourcePreference[];
  onRetry: () => void;
};

export type SettingsOptionsProps = {
  value: SettingsSelection;
  onChange: (value: SettingsSelection) => void;
};

export type OptionHelpProps = { option: SettingsOption };
