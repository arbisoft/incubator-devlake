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

import { UserAddOutlined } from '@ant-design/icons';

import API from '@/api';
import { ACCESS_ROLE, type AccessRole } from '@/api/access';
import { operator } from '@/utils';

import { AccessFormModal, LoginNameField, TextField } from '../../components';
import { COPY } from '../../constants';
import { getCreateLocalUserError, isValidEmail, isValidLocalLoginName } from '../../utils';

import type { AddLocalUserModalProps } from './types';

const INITIAL_FORM: { loginName: string; displayName: string; email: string; role: AccessRole } = {
  loginName: '',
  displayName: '',
  email: '',
  role: ACCESS_ROLE.EDITOR,
};
const copy = COPY.modals.addLocalUser;
const addUserCopy = COPY.modals.addUser;

// An editor or a viewer gets their projects through their email, so it is required for them. An administrator may
// leave it out, but an email they give must be valid.
const isValidLocalUserEmail = (email: string, role: AccessRole) =>
  email.trim().length === 0 ? role === ACCESS_ROLE.CUSTOMER_ADMIN : isValidEmail(email);

export const AddLocalUserModal = ({ open, onClose, onCreated }: AddLocalUserModalProps) => (
  <AccessFormModal
    open={open}
    onClose={onClose}
    copy={copy}
    icon={<UserAddOutlined aria-hidden />}
    initial={INITIAL_FORM}
    required={['loginName']}
    isValid={({ loginName, email, role }) => isValidLocalLoginName(loginName) && isValidLocalUserEmail(email, role)}
    submit={async ({ loginName, displayName, email, role }, setSaving) => {
      const [success, response] = await operator(
        () =>
          API.access.createLocalUser({
            loginName: loginName.trim(),
            displayName: displayName.trim(),
            email: email.trim().toLowerCase(),
            role,
          }),
        { setOperating: setSaving, formatReason: getCreateLocalUserError },
      );
      if (success && response) onCreated(response);
      return Boolean(success && response);
    }}
  >
    {({ loginName, displayName, email, role }, setField) => (
      <>
        <LoginNameField value={loginName} onChange={(value) => setField('loginName', value)} />
        <TextField label={copy.name.label} value={displayName} onChange={(value) => setField('displayName', value)} />
        <TextField
          label={addUserCopy.email.label}
          description={copy.emailHelp}
          placeholder={addUserCopy.email.placeholder}
          value={email}
          error={email.trim().length > 0 && !isValidEmail(email) ? addUserCopy.invalidEmail : undefined}
          required={role !== ACCESS_ROLE.CUSTOMER_ADMIN}
          onChange={(value) => setField('email', value)}
        />
      </>
    )}
  </AccessFormModal>
);
