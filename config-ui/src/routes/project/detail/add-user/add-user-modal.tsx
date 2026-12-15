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

import { Alert, Input, message } from 'antd';

import API from '@/api';
import { ACCESS_ERROR_CODE } from '@/api/access/constants';
import { hasInvalidEmail, isValidEmail } from '@/routes/settings/utils';
import { FormField, FormModal, toUserMessage, useModalForm } from '@/ui';

import { COPY } from '../constants';

import { useUserRole } from './use-user-role';
import { getRoleNotice } from './utils';

type AddUserModalProps = {
  open: boolean;
  projectName: string;
  onClose: () => void;
  onAdded: () => void;
};

export const AddUserModal = ({ open, projectName, onClose, onAdded }: AddUserModalProps) => {
  const { values, setField, submit, modalProps } = useModalForm(
    { email: '', name: '' },
    { onClose, required: ['email'], disabledReason: COPY.addUser.disabledReason },
  );
  const validEmail = isValidEmail(values.email);
  const invalidEmail = hasInvalidEmail(values.email);
  const { role, failed, pending } = useUserRole(projectName, values.email, open && validEmail);
  const notice = getRoleNotice(role);
  const blocked = role?.blocked === true;

  const handleSubmit = () =>
    submit(() => API.project.addUser(projectName, { email: values.email.trim(), name: values.name.trim() }), {
      formatMessage: () => COPY.addUser.added,
      formatReason: (error) =>
        toUserMessage(error, { [ACCESS_ERROR_CODE.USER_BLOCKED]: COPY.addUser.blocked }, COPY.addUser.failed),
      onSuccess: ({ inviteQueued }) => {
        if (!inviteQueued) message.warning(COPY.addUser.addedNoEmail);
        onAdded();
      },
    });

  return (
    <FormModal
      open={open}
      title={COPY.addUser.title}
      submitLabel={COPY.addUser.submit}
      onSubmit={handleSubmit}
      {...modalProps}
      submitDisabled={modalProps.submitDisabled || !validEmail || blocked || pending}
      disabledReason={blocked ? COPY.addUser.blocked : modalProps.disabledReason}
    >
      <FormField
        label={COPY.addUser.email.label}
        required
        description={invalidEmail ? COPY.addUser.email.invalid : undefined}
      >
        {(control) => (
          <Input
            {...control}
            size="large"
            status={invalidEmail ? 'error' : undefined}
            type="email"
            placeholder={COPY.addUser.email.placeholder}
            value={values.email}
            onChange={(event) => setField('email', event.target.value)}
          />
        )}
      </FormField>
      <FormField label={COPY.addUser.name.label}>
        {(control) => (
          <Input
            {...control}
            size="large"
            placeholder={COPY.addUser.name.placeholder}
            value={values.name}
            onChange={(event) => setField('name', event.target.value)}
          />
        )}
      </FormField>
      {notice && <Alert type={notice.kind} showIcon title={notice.text} />}
      {failed && <Alert type="warning" showIcon title={COPY.addUser.lookupFailed} />}
    </FormModal>
  );
};
