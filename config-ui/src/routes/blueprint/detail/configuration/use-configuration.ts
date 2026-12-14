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

import { useCallback, useMemo, useState } from 'react';
import { createSearchParams, useNavigate } from 'react-router-dom';

import API from '@/api';
import { ACCESS_ERROR_CODE } from '@/api/access';
import { PATHS } from '@/config/paths';
import { OWNER_COPY, PROJECT_PARAM, selectAllConnections } from '@/features/connections';
import { useAccessPermissions, useAppSelector } from '@/hooks';
import type { IBlueprint } from '@/types';
import { toUserMessage } from '@/ui/utils';
import { operator } from '@/utils';

import { COPY as DETAIL_COPY } from '../constants';
import { useBlueprintActions } from '../hooks';

import { ADD_CONNECTION_STEP, CONFIG_MODAL, NEW_CONNECTION_VALUE } from './constants';
import type { AddConnectionState, ConfigModal, ConfigurationProps } from './types';
import {
  buildConnectionOptions,
  isEmptyPlanText,
  stringifyPlan,
  toConnectionCards,
  toPlanPayload,
  toScopeConnection,
} from './utils';

const CLOSED: AddConnectionState = { step: ADD_CONNECTION_STEP.CLOSED };

const useAddConnection = (disabled: string[], projectName: string) => {
  const navigate = useNavigate();
  const connections = useAppSelector(selectAllConnections);
  const { isAdmin } = useAccessPermissions();
  const [state, setState] = useState<AddConnectionState>(CLOSED);

  const options = useMemo(
    () => buildConnectionOptions(connections, disabled, projectName, isAdmin),
    [connections, disabled, projectName, isAdmin],
  );
  const connection = useMemo(
    () => connections.find(({ unique }) => unique === state.selected),
    [connections, state.selected],
  );

  const select = useCallback(
    (value: string) => {
      if (value === NEW_CONNECTION_VALUE) {
        const search = projectName ? `?${createSearchParams({ [PROJECT_PARAM]: projectName })}` : '';
        navigate(`${PATHS.CONNECTIONS()}${search}`);
      } else setState({ step: ADD_CONNECTION_STEP.SELECT, selected: value });
    },
    [navigate, projectName],
  );

  return {
    step: state.step,
    selected: state.selected,
    options,
    connection,
    start: () => setState({ step: ADD_CONNECTION_STEP.SELECT }),
    select,
    next: () => setState((current) => ({ ...current, step: ADD_CONNECTION_STEP.SCOPES })),
    close: () => setState((current) => ({ ...current, step: ADD_CONNECTION_STEP.CLOSED })),
  };
};

export const useBlueprintConfiguration = ({
  blueprint,
  onRefresh,
  onShowStatus,
}: Omit<ConfigurationProps, 'connectionPath'>) => {
  const [modal, setModal] = useState<ConfigModal>();
  const [saving, setSaving] = useState(false);
  const [planEdit, setPlanEdit] = useState<{ base: string; text: string }>();
  const { operating: running, trigger } = useBlueprintActions({ blueprint, onRefresh });

  const cards = useMemo(() => toConnectionCards(blueprint.connections), [blueprint.connections]);
  const connectionKeys = useMemo(() => cards.map(({ key }) => key), [cards]);
  const addConnection = useAddConnection(connectionKeys, blueprint.projectName);

  const savedPlan = useMemo(() => stringifyPlan(blueprint.plan), [blueprint.plan]);
  const rawPlan = planEdit?.base === savedPlan ? planEdit.text : savedPlan;
  const parsedPlan = useMemo(() => toPlanPayload(rawPlan), [rawPlan]);
  const invalidPlan = parsedPlan === undefined;
  const showPlanError = invalidPlan && !isEmptyPlanText(rawPlan);

  const update = async (payload: Partial<IBlueprint>) => {
    const [success] = await operator(() => API.blueprint.update(blueprint.id, { ...blueprint, ...payload }), {
      setOperating: setSaving,
      formatMessage: () => DETAIL_COPY.messages.updated,
      formatReason: (error) =>
        toUserMessage(
          error,
          { [ACCESS_ERROR_CODE.CONNECTION_NOT_IN_PROJECT]: OWNER_COPY.notInProject },
          DETAIL_COPY.errors.update,
        ),
    });
    if (success) {
      onRefresh();
      setModal(undefined);
    }
    return success;
  };

  const collect = async () => {
    if (await trigger()) onShowStatus();
  };

  const addScopes = async (scopeIds: ID[]) => {
    if (!addConnection.connection) return;
    const connection = toScopeConnection(addConnection.connection, scopeIds);
    if (await update({ connections: [...blueprint.connections, connection] })) addConnection.close();
  };

  return {
    cards,
    saving,
    running,
    modal,
    openModal: setModal,
    closeModal: () => setModal(undefined),
    rawPlan,
    invalidPlan,
    showPlanError,
    setRawPlan: (text: string) => setPlanEdit({ base: savedPlan, text }),
    saveName: (name: string) => update({ name }),
    savePolicy: (policy: Partial<IBlueprint>) => update(policy),
    savePlan: async () => {
      if (invalidPlan || !parsedPlan) return false;
      return update({ plan: parsedPlan });
    },
    collect,
    addConnection: { ...addConnection, submit: addScopes },
    isNameOpen: modal === CONFIG_MODAL.NAME,
    isPolicyOpen: modal === CONFIG_MODAL.POLICY,
  };
};
