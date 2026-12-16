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

export interface ICustomHeader {
  key: string;
  value: string;
}

export interface IConnectionAPI {
  [key: string]: unknown;
  id: ID;
  name: string;
  /** The project that owns the connection, '' when none does. Only the list of connections carries it. */
  ownerProject?: string;
  /** The caller's project uses the connection but does not own it. Only the list of connections carries it. */
  shared?: boolean;
  endpoint: string;
  apiKey?: string;
  authMethod?: string;
  authMode?: string;
  token?: string;
  accessToken?: string;
  refreshToken?: string;
  adminApiKey?: string;
  username?: string;
  password?: string;
  appId?: string;
  clientId?: string;
  secretKey?: string;
  cloudId?: string;
  clientSecret?: string;
  dbUrl?: string;
  companyId?: number;
  proxy: string;
  rateLimitPerHour?: number;
  organization?: string;
  organizationId?: string;
  org?: string;
  loginUrl?: string;
  instanceUrl?: string;
  apiVersion?: string;
  workspaceSlug?: string;
  customHeaders?: ICustomHeader[];
}

export interface IConnectionTestResult {
  success: boolean;
  message: string;
  causes?: null;
  data?: null;
  tokens?: Array<{
    token: string;
    success: boolean;
    login: string;
    warning: boolean;
    message?: string;
  }>;
}

export interface IConnectionOldTestResult {
  success: boolean;
  message: string;
  login?: string;
  installations?: Array<{
    id: number;
    account: {
      login: string;
    };
  }>;
  warning?: boolean;
}

export enum IConnectionStatus {
  IDLE = 'idle',
  TESTING = 'testing',
  ONLINE = 'online',
  OFFLINE = 'offline',
}

export interface IConnection extends IConnectionAPI {
  unique: string;
  plugin: string;
  pluginName: string;
  status: IConnectionStatus;
}
